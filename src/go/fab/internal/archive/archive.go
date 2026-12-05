package archive

import (
	"bytes"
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

const (
	backlogGitPath      = "fab/backlog.md"
	BacklogDoneUnstaged = "done (not staged — fab/backlog.md has other changes)"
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
	// Check before creating the archive lock, then repeat under the lock so
	// concurrent archive commands see current paths and records.
	if _, _, err := g.archiveTarget(fabRoot, query); err != nil && !errors.Is(err, resolve.ErrNotFound) {
		return nil, err
	}
	unlock, err := g.lockArchive()
	if err != nil {
		return nil, err
	}
	defer unlock()

	name, sidecars, err := g.archiveTarget(fabRoot, query)
	if errors.Is(err, resolve.ErrNotFound) {
		return handleArchived(g, fabRoot, query, markBacklog, err)
	}
	if err != nil {
		return nil, err
	}
	path := changePath(name)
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

func (g gitWorkTree) archiveTarget(fabRoot, query string) (string, []string, error) {
	name, resolveErr := resolve.ToFolder(fabRoot, query)
	var sidecars, reasons []string
	var folderErr error
	if resolveErr == nil {
		sidecars, reasons, folderErr = g.archiveFolderIssues(changePath(name), true)
	}
	ledgerErr := g.checkLedgerStageable()
	backlogErr := g.checkUnmerged(backlogGitPath)
	if err := errors.Join(folderErr, ledgerErr, backlogErr); err != nil {
		if len(reasons) > 0 {
			err = errors.Join(fmt.Errorf("%w: %s", ErrArchiveGuard, strings.Join(reasons, ". ")), err)
		}
		return "", nil, err
	}
	if len(reasons) > 0 {
		return "", nil, fmt.Errorf("%w: %s", ErrArchiveGuard, strings.Join(reasons, ". "))
	}
	return name, sidecars, resolveErr
}

func handleArchived(g gitWorkTree, fabRoot, query string, markBacklog bool, activeErr error) (*ArchiveResult, error) {
	records, err := ReadLedger(fabRoot)
	if err != nil {
		return nil, err
	}
	matches := FindRecords(records, query)
	switch len(matches) {
	case 0:
		return nil, activeErr
	case 1:
		name := matches[0].Name
		if err := g.stageLedger(fabRoot); err != nil {
			return nil, err
		}
		if markBacklog {
			if err := g.checkUnmerged(backlogGitPath); err != nil {
				return nil, err
			}
			id := resolve.ExtractID(name)
			if status, err := backlog.MarkDone(backlog.Path(fabRoot), id); err == nil {
				outcome, err := g.stageBacklogMark(fabRoot, id, status)
				if err != nil {
					return nil, err
				}
				if outcome == BacklogDoneUnstaged {
					return &ArchiveResult{Name: name, Backlog: outcome}, &alreadyArchivedError{name}
				}
			}
		}
		return nil, &alreadyArchivedError{name}
	default:
		return nil, ambiguousArchive(query, matches)
	}
}

func finishArchive(g gitWorkTree, fabRoot string, result *ArchiveResult, markBacklog bool) error {
	name := result.Name
	id := resolve.ExtractID(name)
	var markErr error
	if markBacklog {
		markErr = g.checkUnmerged(backlogGitPath)
		if markErr == nil {
			result.Backlog, markErr = backlog.MarkDone(backlog.Path(fabRoot), id)
		}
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
	ledgerErr := g.stageLedger(fabRoot)
	if ledgerErr != nil {
		result.Ledger = "failed"
	}

	var backlogErr error
	if markBacklog && markErr == nil {
		result.Backlog, backlogErr = g.stageBacklogMark(fabRoot, id, result.Backlog)
		if backlogErr != nil {
			result.Backlog = "failed"
		}
	}
	return errors.Join(markErr, pointerErr, ledgerErr, backlogErr)
}

func (g gitWorkTree) stageBacklogMark(fabRoot, id, status string) (string, error) {
	if status == "not_found" {
		return status, nil
	}
	if err := g.checkUnmerged(backlogGitPath); err != nil {
		return status, err
	}
	tracked, hidden, err := g.archiveIndexState(backlogGitPath)
	if err != nil || !tracked {
		return status, err
	}
	staged, err := g.run("show", ":"+backlogGitPath)
	if err != nil {
		return status, err
	}
	expected, _ := backlog.MarkDoneContent(staged, id)
	actual, err := os.ReadFile(backlog.Path(fabRoot))
	if os.IsNotExist(err) {
		return BacklogDoneUnstaged, nil
	}
	if err != nil {
		return status, err
	}
	if !bytes.Equal(actual, expected) {
		return BacklogDoneUnstaged, nil
	}
	if changed, err := g.modeChanged(backlogGitPath); err != nil {
		return status, err
	} else if changed {
		return BacklogDoneUnstaged, nil
	}
	if len(hidden) > 0 {
		return status, fmt.Errorf("stage backlog update: %s", hiddenPathsMessage(hidden))
	}
	if err := g.stage(backlogGitPath); err != nil {
		return status, fmt.Errorf("stage backlog update: %w", err)
	}
	return status, nil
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

func (g gitWorkTree) archiveFolderIssues(path string, allowStatusChanges bool) (sidecars, reasons []string, err error) {
	tracked, hidden, indexErr := g.archiveIndexState(path)
	status, statusErr := g.statusEntries(path)
	committedStatus := g.hasStatus("HEAD", path)
	if err := errors.Join(indexErr, statusErr); err != nil {
		return nil, nil, err
	}

	var changed, untracked, ignored []string
	for _, entry := range status {
		switch entry.index {
		case '!':
			if g.isFabSidecar(path, entry.path) {
				sidecars = append(sidecars, entry.path)
			} else {
				ignored = append(ignored, entry.path)
			}
		case '?':
			untracked = append(untracked, entry.path)
		default:
			if allowStatusChanges && committedStatus && entry.path == path+"/.status.yaml" && entry.modifiedOnly() {
				continue
			}
			changed = append(changed, entry.path)
		}
	}

	if len(changed) > 0 {
		reasons = append(reasons, "modified, staged, or deleted paths (commit or discard first): "+strings.Join(changed, ", "))
	}
	if len(untracked) > 0 {
		reasons = append(reasons, "untracked paths (commit or discard first): "+strings.Join(untracked, ", "))
	}
	if len(ignored) > 0 {
		reasons = append(reasons, "move these ignored files out of the change folder first: "+strings.Join(ignored, ", "))
	}
	if len(hidden) > 0 {
		reasons = append(reasons, hiddenPathsMessage(hidden))
	}
	if !tracked {
		reasons = append(reasons, path+" has no tracked files. Commit the change folder or discard it first")
	}
	if !committedStatus {
		reasons = append(reasons, path+"/.status.yaml is not tracked in HEAD. Commit it first")
	}
	return sidecars, reasons, nil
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
	ignored, _ := g.ignored(file)
	return ignored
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
