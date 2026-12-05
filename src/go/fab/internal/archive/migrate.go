package archive

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/intake"
	"github.com/sahil87/fab-kit/src/go/fab/internal/lines"
)

const legacyDir = "fab/changes/archive"

type MigrationSkip struct {
	Path   string `yaml:"path"`
	Reason string `yaml:"reason"`
}

type MigrationResult struct {
	Absent   bool            `yaml:"legacy_archive_absent,omitempty"`
	Appended int             `yaml:"appended"`
	Deleted  int             `yaml:"deleted"`
	Skipped  []MigrationSkip `yaml:"skipped"`
}

// MigrateLegacy records and stages the legacy archive before any deletions.
func MigrateLegacy(fabRoot string) (*MigrationResult, error) {
	g := gitWorkTree(filepath.Dir(fabRoot))
	root := filepath.Join(string(g), legacyDir)
	info, err := os.Lstat(root)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	absent := err != nil || !info.IsDir()
	if g.inWorkTree() {
		if err := g.checkLegacyMarkersUnmerged(); err != nil {
			return nil, err
		}
	}
	if absent {
		if _, err := os.Stat(ledgerFile(fabRoot)); os.IsNotExist(err) {
			if g.inWorkTree() {
				if err := g.checkLedgerUnmerged(); err != nil {
					return nil, err
				}
				if err := g.refuseUnfinishedMigration(fabRoot); err != nil {
					return nil, err
				}
			}
			return &MigrationResult{Absent: true}, nil
		} else if err != nil {
			return nil, err
		}
	}
	if !g.inWorkTree() {
		return nil, fmt.Errorf("cannot migrate archive: %s is not a Git work tree", g)
	}
	if err := g.checkLedgerStageable(); err != nil {
		return nil, err
	}
	unlock, err := g.lockArchive()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := errors.Join(g.checkLedgerUnmerged(), g.checkLegacyMarkersUnmerged()); err != nil {
		return nil, err
	}
	if err := g.refuseUnfinishedMigration(fabRoot); err != nil {
		return nil, err
	}

	if absent {
		return &MigrationResult{Absent: true}, g.stageExistingLedger(fabRoot)
	}
	folders, err := legacyFolders(root)
	if os.IsNotExist(err) {
		return &MigrationResult{Absent: true}, g.stageExistingLedger(fabRoot)
	}
	if err != nil {
		return nil, err
	}
	return migrateLegacyFolders(g, fabRoot, root, folders)
}

func migrateLegacyFolders(g gitWorkTree, fabRoot, root string, folders []string) (*MigrationResult, error) {
	result := &MigrationResult{}
	existing, err := ReadLedger(fabRoot)
	if err != nil {
		return nil, err
	}
	eligible, skipped := selectLegacyFolders(existing, folders)
	result.Skipped = append(result.Skipped, skipped...)
	var clean []string
	for _, path := range eligible {
		_, reasons, err := g.archiveFolderIssues(path, false)
		if err != nil {
			return nil, err
		}
		if symlinked := g.symlinkedComponent(path); symlinked != "" {
			reasons = append(reasons, symlinked+" is a symbolic link. Replace it with a real directory first")
		}
		gitlinks, err := g.gitlinks(path)
		if err != nil {
			return nil, err
		}
		if len(gitlinks) > 0 {
			reasons = append(reasons, "contains submodule entries, which migration does not remove. Remove them first: "+strings.Join(gitlinks, ", "))
		}
		if len(reasons) > 0 {
			result.Skipped = append(result.Skipped, MigrationSkip{path, strings.Join(reasons, ". ")})
		} else {
			clean = append(clean, path)
		}
	}
	records, err := legacyRecords(g, root, existing, clean)
	if err != nil {
		return nil, err
	}
	if len(clean) == 0 {
		if err := g.stageExistingLedger(fabRoot); err != nil {
			return nil, err
		}
	} else {
		appended, kept, err := g.commitMigrationToIndex(fabRoot, clean, records)
		if err != nil {
			return nil, err
		}
		result.Appended += appended
		result.Deleted += len(clean)
		result.Skipped = append(result.Skipped, kept...)
	}
	return result, g.removeLegacyMarkers(root)
}

type indexEntry struct{ mode, blob, path string }

// commitMigrationToIndex records and deletes the clean folders in one atomic
// index write — `git update-index -z --index-info` removes every folder entry
// and adds the new ledger blob together — so the staged ledger and the staged
// deletions can never disagree. The worktree then catches up: each file is
// unlinked only if it still matches the blob that was staged for deletion, so
// an edit that lands mid-run is kept on disk and reported, never lost.
func (g gitWorkTree) commitMigrationToIndex(fabRoot string, clean []string, records []Record) (int, []MigrationSkip, error) {
	data, lines, err := readLedger(fabRoot)
	if err != nil {
		return 0, nil, err
	}
	ledger, appended, err := appendedLedger(data, lines, records)
	if err != nil {
		return 0, nil, err
	}
	hash := g.command("hash-object", "-w", "--stdin")
	hash.Stdin = bytes.NewReader(ledger)
	out, err := gitOutput(hash)
	if err != nil {
		return 0, nil, err
	}
	blob := strings.TrimSpace(string(out))
	zero := strings.Repeat("0", len(blob))

	var info bytes.Buffer
	var entries []indexEntry
	for _, path := range clean {
		out, err := g.run("ls-files", "-s", "-z", "--", path)
		if err != nil {
			return 0, nil, err
		}
		for record := range strings.SplitSeq(string(out), "\x00") {
			meta, file, ok := strings.Cut(record, "\t")
			fields := strings.Fields(meta)
			if !ok || len(fields) != 3 {
				continue
			}
			entries = append(entries, indexEntry{fields[0], fields[1], file})
			fmt.Fprintf(&info, "0 %s\t%s\x00", zero, file)
		}
	}
	fmt.Fprintf(&info, "100644 %s\t%s\x00", blob, ledgerPath)
	update := g.command("update-index", "-z", "--index-info")
	update.Stdin = &info
	if _, err := gitOutput(update); err != nil {
		return 0, nil, fmt.Errorf("stage legacy archive migration: %w", err)
	}

	// The index now holds the migration; bring the worktree in line with it.
	failures := []error{writeLedger(fabRoot, ledger)}
	changed := map[string][]string{}
	var verified []string
	for _, entry := range entries {
		same, err := g.matchesBlob(entry)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !same {
			folder := folderOf(entry.path, clean)
			changed[folder] = append(changed[folder], entry.path)
			continue
		}
		verified = append(verified, entry.path)
	}
	// Unlink only after every file was verified, so a folder's own
	// .gitattributes is still present while its siblings are compared.
	for _, file := range verified {
		if err := os.Remove(filepath.Join(string(g), file)); err != nil && !os.IsNotExist(err) {
			failures = append(failures, err)
		}
	}
	var kept []MigrationSkip
	for _, path := range clean {
		if files := changed[path]; len(files) > 0 {
			kept = append(kept, MigrationSkip{path, "deletion staged, but these files changed during migration and were kept on disk: " + strings.Join(files, ", ")})
		}
		sidecars, _, _ := g.archiveFolderIssues(path, false)
		g.pruneChangeDir(path, sidecars)
	}
	return appended, kept, errors.Join(failures...)
}

// matchesBlob reports whether the worktree copy of a just-unstaged file is
// still the content that was staged, without following symlinks. Regular files
// match on raw bytes or on Git's filtered hash — the same "unmodified" test
// `git rm` applies — plus the executable bit; symlinks match on target text.
func (g gitWorkTree) matchesBlob(entry indexEntry) (bool, error) {
	disk := filepath.Join(string(g), entry.path)
	info, err := os.Lstat(disk)
	if os.IsNotExist(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	want, err := g.run("cat-file", "blob", entry.blob)
	if err != nil {
		return false, err
	}
	switch entry.mode {
	case "120000":
		if info.Mode()&os.ModeSymlink == 0 {
			return false, nil
		}
		target, err := os.Readlink(disk)
		return err == nil && target == string(want), err
	case "100644", "100755":
		if !info.Mode().IsRegular() || (info.Mode()&0o100 != 0) != (entry.mode == "100755") {
			return false, nil
		}
		have, err := os.ReadFile(disk)
		if err != nil {
			return false, err
		}
		if bytes.Equal(have, want) {
			return true, nil
		}
		sum, err := g.run("hash-object", "--", entry.path)
		return err == nil && strings.TrimSpace(string(sum)) == entry.blob, err
	default:
		return false, nil
	}
}

// gitlinks lists submodule (mode 160000) index entries under path.
func (g gitWorkTree) gitlinks(path string) ([]string, error) {
	out, err := g.run("ls-files", "-s", "-z", "--", path)
	var links []string
	for record := range strings.SplitSeq(string(out), "\x00") {
		if meta, file, ok := strings.Cut(record, "\t"); ok && strings.HasPrefix(meta, "160000 ") {
			links = append(links, file)
		}
	}
	return links, err
}

func folderOf(file string, folders []string) string {
	for _, folder := range folders {
		if strings.HasPrefix(file, folder+"/") {
			return folder
		}
	}
	return ""
}

// symlinkedComponent returns the first path component between the repository
// root and path (inclusive) that is a symbolic link, or "".
func (g gitWorkTree) symlinkedComponent(path string) string {
	current := string(g)
	for _, part := range strings.Split(path, "/") {
		current = filepath.Join(current, part)
		if info, err := os.Lstat(current); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return strings.TrimPrefix(current, string(g)+string(os.PathSeparator))
		}
	}
	return ""
}

// refuseUnfinishedMigration refuses, changing nothing, when an earlier
// migration's atomic index write landed but its worktree update did not: a
// staged record is missing from, or differs in the working ledger, or a
// recorded legacy path still holds untracked files on disk. Finishing that
// cleanup automatically would mean deleting files the tool can no longer
// verify, so it reports what to reconcile instead. The staged ledger is the
// copy paired with the staged deletions, so the steps never discard it.
func (g gitWorkTree) refuseUnfinishedMigration(fabRoot string) error {
	if tracked, err := g.tracked(ledgerPath); err != nil || !tracked {
		return err
	}
	staged, err := g.run("show", ":"+ledgerPath)
	if err != nil {
		return err
	}
	stagedRecords, err := parseLedger(staged, ":"+ledgerPath)
	if err != nil {
		return fmt.Errorf("%w: the staged %s is malformed (%v). It is paired with staged folder deletions: inspect it with git show :%s, fix the malformed line in the working copy while keeping every staged record and any working-only rows, git add it, then retry", ErrArchiveGuard, ledgerPath, err, ledgerPath)
	}
	working, err := ReadLedger(fabRoot)
	if err != nil {
		return err
	}
	var steps []string
	for _, record := range stagedRecords {
		if !slices.ContainsFunc(working, func(w Record) bool { return reflect.DeepEqual(w, record) }) {
			steps = append(steps, "make the working "+ledgerPath+" contain every staged record unchanged (compare with git diff -- "+ledgerPath+"); keep any extra working rows you want")
			break
		}
	}
	for _, record := range stagedRecords {
		if !validLegacyPath(record.Path, record.Name) {
			continue
		}
		leftover, err := g.untrackedUnder(record.Path)
		if err != nil {
			return err
		}
		if len(leftover) > 0 {
			steps = append(steps, "check, then delete the untracked leftovers of "+record.Path+": "+strings.Join(leftover, ", "))
		}
	}
	if len(steps) == 0 {
		return nil
	}
	return fmt.Errorf("%w: an earlier migration staged its changes but did not finish updating the working tree. Finish it by hand, then rerun:\n  %s", ErrArchiveGuard, strings.Join(steps, "\n  "))
}

// validLegacyPath accepts the paths legacyFolders can discover — one or three
// clean components under fab/changes/archive/, ending in the record name.
func validLegacyPath(path, name string) bool {
	rest, ok := strings.CutPrefix(path, legacyDir+"/")
	if !ok || path != filepath.ToSlash(filepath.Clean(path)) || filepath.Base(path) != name {
		return false
	}
	depth := len(strings.Split(rest, "/"))
	return (depth == 1 || depth == 3) && !slices.Contains(strings.Split(rest, "/"), "..")
}

func (g gitWorkTree) untrackedUnder(path string) ([]string, error) {
	out, err := g.run("ls-files", "-z", "--others", "--", path)
	var files []string
	for file := range strings.SplitSeq(string(out), "\x00") {
		if file != "" {
			files = append(files, file)
		}
	}
	return files, err
}

func (g gitWorkTree) checkLegacyMarkersUnmerged() error {
	return errors.Join(g.checkUnmerged(legacyDir+"/index.md"), g.checkUnmerged(legacyDir+"/.gitkeep"))
}

func (g gitWorkTree) stageExistingLedger(fabRoot string) error {
	if _, err := os.Stat(ledgerFile(fabRoot)); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return g.stageLedger(fabRoot)
}

func legacyFolders(root string) ([]string, error) {
	var folders []string
	err := filepath.WalkDir(root, func(dir string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() || dir == root {
			return err
		}
		path := filepath.ToSlash(strings.TrimPrefix(dir, root+string(os.PathSeparator)))
		depth := strings.Count(path, "/") + 1
		if depth == 1 || depth == 3 {
			info, err := os.Stat(filepath.Join(dir, ".status.yaml"))
			if err == nil && !info.IsDir() {
				folders = append(folders, legacyDir+"/"+path)
				return filepath.SkipDir
			}
			if err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		if depth >= 3 {
			return filepath.SkipDir
		}
		return nil
	})
	slices.SortFunc(folders, func(a, b string) int {
		if byName := strings.Compare(filepath.Base(a), filepath.Base(b)); byName != 0 {
			return byName
		}
		return strings.Compare(a, b)
	})
	return folders, err
}

// selectLegacyFolders excludes every copy of a name found at multiple paths.
// Check all candidates before recording or deleting any of them.
func selectLegacyFolders(existing []Record, folders []string) ([]string, []MigrationSkip) {
	paths := make(map[string]string, len(existing)+len(folders))
	remember := func(name, path string) {
		if previous, found := paths[name]; found && previous != path {
			paths[name] = ""
			return
		}
		paths[name] = path
	}
	for _, record := range existing {
		remember(record.Name, record.Path)
	}
	for _, path := range folders {
		remember(filepath.Base(path), path)
	}
	var eligible []string
	var skipped []MigrationSkip
	for _, path := range folders {
		name := filepath.Base(path)
		if paths[name] == path {
			eligible = append(eligible, path)
		} else {
			skipped = append(skipped, MigrationSkip{path, fmt.Sprintf("name collision: %s is associated with more than one path", name)})
		}
	}
	return eligible, skipped
}

func legacyRecords(g gitWorkTree, root string, existing []Record, folders []string) ([]Record, error) {
	names := make(map[string]bool, len(existing))
	for _, record := range existing {
		names[record.Name] = true
	}
	titles, err := readLegacyTitles(root)
	if err != nil {
		return nil, err
	}
	var records []Record
	for _, path := range folders {
		name := filepath.Base(path)
		if names[name] {
			continue
		}
		title := titles[name]
		if title == "" {
			title = intake.DescriptionFromDir(filepath.Join(string(g), path), name)
		}
		record, err := makeRecord(g, path, title)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
		names[name] = true
	}
	return records, nil
}

func readLegacyTitles(root string) (map[string]string, error) {
	body, err := lines.ReadFileLines(filepath.Join(root, "index.md"))
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read legacy archive index: %w", err)
	}
	titles := make(map[string]string)
	for _, line := range body {
		if suffix, ok := strings.CutPrefix(line, "- **"); ok {
			if name, title, ok := strings.Cut(suffix, "** — "); ok {
				titles[name] = strings.TrimSpace(title)
			}
		}
	}
	return titles, nil
}

func (g gitWorkTree) removeLegacyMarkers(root string) error {
	pruneLegacyBuckets(root)
	remaining, err := hasLegacyChange(root)
	if err != nil || remaining {
		return err
	}

	markers := []string{"index.md", ".gitkeep"}
	var untracked []string
	var failures []error
	for _, name := range markers {
		path := legacyDir + "/" + name
		tracked, hidden, err := g.archiveIndexState(path)
		switch {
		case err != nil:
			failures = append(failures, err)
		case len(hidden) > 0:
			failures = append(failures, errors.New(hiddenPathsMessage(hidden)))
		case tracked:
			_, err := g.run("rm", "-q", "--", path)
			failures = append(failures, err)
		default:
			untracked = append(untracked, name)
		}
	}

	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return errors.Join(failures...)
	}
	if err != nil {
		return errors.Join(append(failures, err)...)
	}
	for _, entry := range entries {
		if entry.IsDir() || !slices.Contains(untracked, entry.Name()) {
			return errors.Join(failures...)
		}
	}
	for _, entry := range entries {
		failures = append(failures, os.Remove(filepath.Join(root, entry.Name())))
	}
	removeEmptyDirs(root)
	return errors.Join(failures...)
}

// The title index stays while any directory beneath the legacy root still
// holds a status file, including folders outside the standard bucket layout.
func hasLegacyChange(root string) (bool, error) {
	found := false
	err := filepath.WalkDir(root, func(dir string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() || dir == root {
			return err
		}
		info, err := os.Stat(filepath.Join(dir, ".status.yaml"))
		if err == nil && !info.IsDir() {
			found = true
			return filepath.SkipAll
		}
		if os.IsNotExist(err) {
			return nil
		}
		return err
	})
	if os.IsNotExist(err) {
		return found, nil
	}
	return found, err
}

func pruneLegacyBuckets(root string) {
	years, _ := os.ReadDir(root)
	for _, year := range years {
		if !year.IsDir() || len(year.Name()) != 4 || strings.Trim(year.Name(), "0123456789") != "" {
			continue
		}
		yearDir := filepath.Join(root, year.Name())
		months, _ := os.ReadDir(yearDir)
		for _, month := range months {
			if month.IsDir() && len(month.Name()) == 2 && strings.Trim(month.Name(), "0123456789") == "" {
				_ = os.Remove(filepath.Join(yearDir, month.Name()))
			}
		}
		_ = os.Remove(yearDir)
	}
}

func FormatMigrationReport(r *MigrationResult) string {
	if r.Absent {
		return "Skipping legacy archive migration: no legacy archive directory."
	}
	var out strings.Builder
	for _, skip := range r.Skipped {
		fmt.Fprintf(&out, "Skipped %s: %s\n", skip.Path, skip.Reason)
	}
	fmt.Fprintf(&out, "Legacy archive migration: %d record(s) appended, %d folder(s) deleted, %d skipped. Changes are staged.", r.Appended, r.Deleted, len(r.Skipped))
	return out.String()
}
