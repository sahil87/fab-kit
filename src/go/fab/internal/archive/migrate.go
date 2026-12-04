package archive

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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

// MigrateLegacy records the legacy archive before staging any deletions.
func MigrateLegacy(fabRoot string) (*MigrationResult, error) {
	g := gitWorkTree(filepath.Dir(fabRoot))
	root := filepath.Join(string(g), legacyDir)
	info, err := os.Lstat(root)
	if os.IsNotExist(err) || (err == nil && !info.IsDir()) {
		return &MigrationResult{Absent: true}, nil
	}
	if err != nil {
		return nil, err
	}
	if !g.inWorkTree() {
		return nil, fmt.Errorf("cannot migrate archive: %s is not a Git work tree", g)
	}
	unlock, err := g.lockArchive()
	if err != nil {
		return nil, err
	}
	defer unlock()

	folders, err := legacyFolders(root)
	if os.IsNotExist(err) {
		return &MigrationResult{Absent: true}, nil
	}
	if err != nil {
		return nil, err
	}
	count, err := recordLegacyFolders(g, fabRoot, root, folders)
	if err != nil {
		return nil, err
	}

	result := &MigrationResult{Appended: count}
	var failures []error
	for _, path := range folders {
		skipped, err := g.removeLegacyFolder(path)
		switch {
		case err != nil:
			failures = append(failures, err)
			result.Skipped = append(result.Skipped, MigrationSkip{path, err.Error()})
		case skipped != "":
			result.Skipped = append(result.Skipped, MigrationSkip{path, skipped})
		default:
			result.Deleted++
		}
	}
	failures = append(failures, g.removeLegacyMarkers(root))
	if _, err := os.Stat(ledgerFile(fabRoot)); err == nil {
		failures = append(failures, g.stage(ledgerPath))
	} else if !os.IsNotExist(err) {
		failures = append(failures, err)
	}
	return result, errors.Join(failures...)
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

func recordLegacyFolders(g gitWorkTree, fabRoot, root string, folders []string) (int, error) {
	existing, err := ReadLedger(fabRoot)
	if err != nil {
		return 0, err
	}
	names := make(map[string]bool, len(existing))
	for _, record := range existing {
		names[record.Name] = true
	}
	titles, err := readLegacyTitles(root)
	if err != nil {
		return 0, err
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
			return 0, err
		}
		records = append(records, record)
		names[name] = true
	}
	return appendRecords(fabRoot, records)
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

func (g gitWorkTree) removeLegacyFolder(path string) (string, error) {
	tracked, err := g.tracked(path)
	if err != nil {
		return "", err
	}
	if !tracked {
		return "no tracked files", nil
	}
	changed, err := g.statusPaths(path, "all")
	if err != nil {
		return "", err
	}
	if len(changed) > 0 {
		return "local changes: " + strings.Join(changed, ", "), nil
	}
	if err := g.remove(path, false); err != nil {
		return "", err
	}
	g.pruneChangeDir(path, []string{path + "/.status.yaml.lock", path + "/.fab-dispatch-history.lock"})
	return "", nil
}

func (g gitWorkTree) removeLegacyMarkers(root string) error {
	markers := []string{"index.md", ".gitkeep"}
	var untracked []string
	var failures []error
	for _, name := range markers {
		path := legacyDir + "/" + name
		tracked, err := g.tracked(path)
		switch {
		case err != nil:
			failures = append(failures, err)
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
