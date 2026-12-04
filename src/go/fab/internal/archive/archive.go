package archive

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/backlog"
	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/intake"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/sahil87/fab-kit/src/go/fab/internal/statusfile"
)

var (
	ErrAlreadyArchived = errors.New("change already archived")
	ErrArchiveGuard    = errors.New("archive refused")
)

type alreadyArchivedError struct{ name string }

func (e *alreadyArchivedError) Error() string { return "already archived: " + e.name }
func (e *alreadyArchivedError) Unwrap() error { return ErrAlreadyArchived }

type ArchiveResult struct {
	Action  string
	Name    string
	Delete  string
	Ledger  string
	Pointer string
	Backlog string
}

// Archive archives a change without marking a backlog item.
func Archive(fabRoot, changeArg, description string) (*ArchiveResult, error) {
	return archiveChange(fabRoot, changeArg, description, false)
}

// ArchiveWithBacklog archives a change and marks its exact backlog ID done.
func ArchiveWithBacklog(fabRoot, changeArg, description string) (*ArchiveResult, error) {
	return archiveChange(fabRoot, changeArg, description, true)
}

func archiveChange(fabRoot, query, description string, markBacklog bool) (*ArchiveResult, error) {
	if query == "" {
		return nil, fmt.Errorf("<change> argument is required for archive")
	}
	g := gitWorkTree(filepath.Dir(fabRoot))
	if !g.inWorkTree() {
		return nil, fmt.Errorf("%w: %s is not a Git work tree. Run archive from the change's Git work tree", ErrArchiveGuard, g)
	}
	// Refuse dirty folders before creating the archive lock. Recheck under
	// the lock so concurrent archive commands see current paths and records.
	if name, err := resolve.ToFolder(fabRoot, query); err == nil {
		if _, err := g.checkArchivePath(changePath(name)); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, resolve.ErrNotFound) {
		return nil, err
	}

	unlock, err := g.lockArchive()
	if err != nil {
		return nil, err
	}
	defer unlock()

	name, err := resolve.ToFolder(fabRoot, query)
	if errors.Is(err, resolve.ErrNotFound) {
		return nil, handleArchived(g, fabRoot, query, markBacklog, err)
	}
	if err != nil {
		return nil, err
	}
	path := changePath(name)
	sidecars, err := g.checkArchivePath(path)
	if err != nil {
		return nil, err
	}
	if description == "" {
		description = intake.DescriptionFor(fabRoot, name)
	}
	record, err := makeRecord(g, path, description)
	if err != nil {
		return nil, err
	}
	result := &ArchiveResult{Action: "archive", Name: name, Delete: "skipped", Ledger: "failed", Pointer: "skipped", Backlog: "not_found"}
	appended, err := AppendRecord(fabRoot, record)
	if err != nil {
		return result, err
	}
	result.Ledger = "appended"
	if err := g.remove(path, true); err != nil {
		result.Delete = "failed"
		if appended {
			_, rollbackErr := RemoveRecord(fabRoot, name)
			err = errors.Join(err, rollbackErr)
			result.Ledger = "failed"
		}
		return result, err
	}

	result.Delete = "deleted"
	g.pruneChangeDir(path, sidecars)
	return result, finishArchive(g, fabRoot, result, markBacklog)
}

func handleArchived(g gitWorkTree, fabRoot, query string, markBacklog bool, activeErr error) error {
	records, err := ReadLedger(fabRoot)
	if err != nil {
		return err
	}
	matches := FindRecords(records, query)
	switch len(matches) {
	case 0:
		return activeErr
	case 1:
		name := matches[0].Name
		_ = finishArchive(g, fabRoot, &ArchiveResult{Name: name, Pointer: "skipped", Ledger: "appended"}, markBacklog)
		return &alreadyArchivedError{name}
	default:
		return ambiguousArchive(query, matches)
	}
}

func finishArchive(g gitWorkTree, fabRoot string, result *ArchiveResult, markBacklog bool) error {
	name := result.Name
	id := resolve.ExtractID(name)
	var markErr error
	if markBacklog {
		result.Backlog, markErr = backlog.MarkDone(backlog.Path(fabRoot), id)
		if markErr != nil {
			result.Backlog = "failed"
			markErr = fmt.Errorf("mark backlog item %q done: %w", id, markErr)
		}
	}

	var pointerErr error
	pointer := filepath.Join(string(g), ".fab-status.yaml")
	if target, err := os.Readlink(pointer); err == nil && resolve.ExtractFolderFromSymlink(target) == name {
		result.Pointer = "cleared"
		if pointerErr = os.Remove(pointer); pointerErr != nil {
			result.Pointer = "failed"
		}
	}
	if len(id) == 4 {
		_ = os.RemoveAll(dispatch.DirFor(string(g), id))
	}
	ledgerErr := g.stage(ledgerPath)
	if ledgerErr != nil {
		result.Ledger = "failed"
	}

	var backlogErr error
	if markBacklog && markErr == nil {
		const backlogPath = "fab/backlog.md"
		var tracked bool
		tracked, backlogErr = g.tracked(backlogPath)
		if backlogErr == nil && tracked {
			backlogErr = g.stage(backlogPath)
		}
		if backlogErr != nil {
			result.Backlog = "failed"
		}
	}
	return errors.Join(markErr, pointerErr, ledgerErr, backlogErr)
}

func changePath(name string) string { return "fab/changes/" + name }

func makeRecord(g gitWorkTree, path, title string) (Record, error) {
	name := filepath.Base(path)
	record := Record{ID: resolve.ExtractID(name), Name: name, Title: title, Path: path}
	statusPath := path + "/.status.yaml"
	data, err := os.ReadFile(filepath.Join(string(g), statusPath))
	if os.IsNotExist(err) {
		data, err = g.run("show", "HEAD:"+statusPath)
	}
	if err != nil {
		return Record{}, fmt.Errorf("read archive metadata for %s: %w", path, err)
	}
	status, err := statusfile.Parse(data, statusPath)
	if err != nil {
		return Record{}, err
	}
	record.Summary, record.PRs = status.Summary, status.PRs
	return record, nil
}

func (g gitWorkTree) checkArchivePath(path string) ([]string, error) {
	tracked, err := g.tracked(path)
	if err != nil {
		return nil, err
	}
	if !tracked {
		return nil, fmt.Errorf("%w: %s has no tracked files. Commit the change folder or discard it first", ErrArchiveGuard, path)
	}
	changed, untracked, err := g.dirtyPaths(path)
	if err != nil {
		return nil, err
	}
	changed = slices.DeleteFunc(changed, func(file string) bool { return file == path+"/.status.yaml" })
	var sidecars []string
	for _, file := range untracked {
		if g.isFabSidecar(path, file) {
			sidecars = append(sidecars, file)
		} else {
			changed = append(changed, file)
		}
	}
	if len(changed) > 0 {
		return nil, fmt.Errorf("%w: commit or discard these paths first: %s", ErrArchiveGuard, strings.Join(changed, ", "))
	}
	return sidecars, nil
}

// isFabSidecar recognizes only empty, ignored lock files generated by Fab.
func (g gitWorkTree) isFabSidecar(dir, file string) bool {
	if file != dir+"/.status.yaml.lock" && file != dir+"/.fab-dispatch-history.lock" {
		return false
	}
	info, err := os.Lstat(filepath.Join(string(g), file))
	if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		return false
	}
	return g.ignored(file)
}

func (g gitWorkTree) pruneChangeDir(path string, sidecars []string) {
	for _, file := range sidecars {
		if g.isFabSidecar(path, file) {
			_ = os.Remove(filepath.Join(string(g), file))
		}
	}
	removeEmptyDirs(filepath.Join(string(g), path))
}

// removeEmptyDirs removes empty descendants first and preserves any files.
func removeEmptyDirs(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() {
			dirs = append(dirs, path)
		}
		return nil
	})
	for _, path := range slices.Backward(dirs) {
		_ = os.Remove(path)
	}
}

func ambiguousArchive(query string, matches []Record) error {
	names := make([]string, 0, len(matches))
	for _, record := range matches {
		names = append(names, record.Name)
	}
	return fmt.Errorf("Multiple archives match %q: %s.", query, strings.Join(names, ", "))
}

// IsArchived reports whether query unambiguously matches a ledger record.
func IsArchived(fabRoot, query string) bool {
	records, err := ReadLedger(fabRoot)
	return err == nil && len(FindRecords(records, query)) == 1
}

// List returns archived change names in ledger order.
func List(fabRoot string) ([]string, error) {
	records, err := ReadLedger(fabRoot)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, record := range records {
		names = append(names, record.Name)
	}
	return names, nil
}
