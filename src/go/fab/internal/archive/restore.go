package archive

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
)

type RestoreResult struct {
	Action  string
	Name    string
	Restore string
	Ledger  string
	Pointer string
}

// Restore recovers the recorded folder from Git and stages the updated ledger.
func Restore(fabRoot, query string, doSwitch bool) (*RestoreResult, error) {
	if query == "" {
		return nil, fmt.Errorf("<change> argument is required for restore")
	}
	g := gitWorkTree(filepath.Dir(fabRoot))
	if !g.inWorkTree() {
		return nil, fmt.Errorf("cannot restore: %s is not a Git work tree", g)
	}
	unlock, err := g.lockArchive()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := g.checkLedgerUnmerged(); err != nil {
		return nil, err
	}

	records, err := ReadLedger(fabRoot)
	if err != nil {
		return nil, err
	}
	matches := FindRecords(records, query)
	switch len(matches) {
	case 0:
		return alreadyRestored(g, fabRoot, query, len(records), doSwitch)
	case 1:
		return restoreRecord(g, fabRoot, matches[0], doSwitch)
	default:
		return nil, ambiguousArchive(query, matches)
	}
}

func alreadyRestored(g gitWorkTree, fabRoot, query string, count int, doSwitch bool) (*RestoreResult, error) {
	name, err := resolve.ToFolder(fabRoot, query)
	if err == nil {
		result := &RestoreResult{Action: "restore", Name: name, Restore: "already_in_changes", Ledger: "not_found", Pointer: "skipped"}
		return result, switchRestored(g, result, doSwitch)
	}
	if errors.Is(err, resolve.ErrAmbiguous) {
		return nil, err
	}
	if count == 0 {
		return nil, fmt.Errorf("No archived changes found.")
	}
	return nil, fmt.Errorf("No archive matches %q.", query)
}

func restoreRecord(g gitWorkTree, fabRoot string, record Record, doSwitch bool) (*RestoreResult, error) {
	if !fs.ValidPath(record.Path) || record.Path == "." || strings.Contains(record.Path, "\\") {
		return nil, fmt.Errorf("invalid archive path for %q: %q", record.Name, record.Path)
	}
	target := changePath(record.Name)
	source, err := g.restoreSource(record.Path, target)
	if err != nil {
		return nil, err
	}
	if err := g.recoverFolder(source, record.Path, target); err != nil {
		return nil, fmt.Errorf("restore %s: %w", record.Name, err)
	}

	result := &RestoreResult{Action: "restore", Name: record.Name, Restore: "restored", Ledger: "failed", Pointer: "skipped"}
	if err := stageLedgerRemoval(g, fabRoot, record.Name); err != nil {
		return result, err
	}
	result.Ledger = "removed"
	return result, switchRestored(g, result, doSwitch)
}

func (g gitWorkTree) recoverFolder(source, oldPath, target string) error {
	if _, err := os.Lstat(filepath.Join(string(g), target)); err == nil {
		// A previous restore can have staged the folder before ledger staging
		// failed. Resume only when the existing files match the restored tree.
		if g.matchesTree(source, oldPath, target) {
			return nil
		}
		return fmt.Errorf("%s already exists; move it aside before restoring", target)
	} else if !os.IsNotExist(err) {
		return err
	}
	tracked, err := g.tracked(target)
	if err != nil {
		return err
	}
	if tracked {
		return fmt.Errorf("%s already has staged files; commit or discard them before restoring", target)
	}
	if oldPath == target {
		return g.restorePath(source, target)
	}
	return g.restoreLegacy(source, oldPath, target)
}

func stageLedgerRemoval(g gitWorkTree, fabRoot, name string) error {
	previous, err := os.ReadFile(ledgerFile(fabRoot))
	if err != nil {
		return err
	}
	if _, err := RemoveRecord(fabRoot, name); err != nil {
		return err
	}
	if err := g.stageLedger(fabRoot); err != nil {
		return errors.Join(err, writeLedger(fabRoot, previous))
	}
	return nil
}

func switchRestored(g gitWorkTree, result *RestoreResult, doSwitch bool) error {
	if !doSwitch {
		return nil
	}
	if err := resolve.SetActivePointer(string(g), changePath(result.Name)+"/.status.yaml"); err != nil {
		result.Pointer = "failed"
		return err
	}
	result.Pointer = "switched"
	return nil
}
