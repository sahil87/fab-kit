package archive

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/lockfile"
)

type gitWorkTree string

func (g gitWorkTree) command(args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"--literal-pathspecs"}, args...)...)
	cmd.Dir = string(g)
	return cmd
}

func gitOutput(cmd *exec.Cmd) ([]byte, error) {
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return nil, fmt.Errorf("git %s: %s", cmd.Args[2], strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("git %s: %w", cmd.Args[2], err)
	}
	return out, nil
}

func (g gitWorkTree) run(args ...string) ([]byte, error) {
	return gitOutput(g.command(args...))
}

func (g gitWorkTree) inWorkTree() bool {
	out, err := g.run("rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// lockArchive serializes ledger and index mutations within this worktree.
func (g gitWorkTree) lockArchive() (func(), error) {
	out, err := g.run("rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	return lockfile.Lock(filepath.Join(strings.TrimSuffix(string(out), "\n"), "fab-archive"))
}

func (g gitWorkTree) tracked(path string) (bool, error) {
	out, err := g.run("ls-files", "-z", "--", path)
	return len(out) > 0, err
}

// archiveIndexState detects entries Git may omit from status and diff output.
func (g gitWorkTree) archiveIndexState(path string) (tracked bool, hidden []string, err error) {
	out, err := g.run("ls-files", "-v", "-z", "--", path)
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		if len(entry) > 2 && (entry[0] == 'S' || (entry[0] >= 'a' && entry[0] <= 'z')) {
			hidden = append(hidden, string(entry[2:]))
		}
	}
	return len(out) > 0, hidden, err
}

func hiddenPathsMessage(paths []string) string {
	return "clear Git's assume-unchanged or skip-worktree flags on these paths first: " + strings.Join(paths, ", ")
}

type gitStatus struct {
	index, worktree byte
	path            string
}

func (s gitStatus) modifiedOnly() bool {
	return (s.index == 'M' && (s.worktree == ' ' || s.worktree == 'M')) || (s.index == ' ' && s.worktree == 'M')
}

func (g gitWorkTree) statusEntries(path string) ([]gitStatus, error) {
	out, err := g.run("--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored", "--no-renames", "--ignore-submodules=none", "--", path)
	var entries []gitStatus
	for field := range bytes.SplitSeq(out, []byte{0}) {
		if len(field) > 3 {
			entries = append(entries, gitStatus{field[0], field[1], string(field[3:])})
		}
	}
	return entries, err
}

func (g gitWorkTree) ignored(path string) (bool, error) {
	// check-ignore accepts literal paths and rejects pathspec magic.
	cmd := exec.Command("git", "check-ignore", "-q", "--", path)
	cmd.Dir = string(g)
	if out, err := cmd.CombinedOutput(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, fmt.Errorf("git check-ignore %s: %w %s", path, err, strings.TrimSpace(string(out)))
	}
	return true, nil
}

func (g gitWorkTree) remove(path string, force bool) error {
	args := []string{"rm", "-r", "-q"}
	if force {
		args = append(args, "-f")
	}
	_, err := g.run(append(args, "--", path)...)
	return err
}

func (g gitWorkTree) stage(path string) error {
	_, err := g.run("add", "--", path)
	return err
}

func (g gitWorkTree) checkLedgerStageable() error {
	unmergedErr := g.checkLedgerUnmerged()
	ignored, ignoreErr := g.ignored(ledgerPath)
	if ignored {
		ignoreErr = fmt.Errorf("cannot stage archive ledger: %s is ignored by Git. Update the ignore rules and retry", ledgerPath)
	}
	_, hidden, indexErr := g.archiveIndexState(ledgerPath)
	if len(hidden) > 0 {
		indexErr = errors.New(hiddenPathsMessage(hidden))
	}
	return errors.Join(unmergedErr, ignoreErr, indexErr)
}

func (g gitWorkTree) checkLedgerUnmerged() error {
	return g.checkUnmerged(ledgerPath)
}

func (g gitWorkTree) checkUnmerged(path string) error {
	out, err := g.run("ls-files", "-u", "-z", "--", path)
	if err != nil {
		return err
	}
	if len(out) > 0 {
		return fmt.Errorf("%w: %s has unmerged index entries. Resolve the Git conflict before retrying", ErrArchiveGuard, path)
	}
	return nil
}

func (g gitWorkTree) stageLedger(fabRoot string) error {
	if err := g.checkLedgerStageable(); err != nil {
		return err
	}
	if _, err := ReadLedger(fabRoot); err != nil {
		return err
	}
	if err := g.stage(ledgerPath); err != nil {
		return fmt.Errorf("stage archive ledger: %w", err)
	}
	return nil
}

// modeChanged reports an unstaged file-mode change between the index and the
// worktree. git diff --raw honors core.filemode, so a disabled filemode never
// reports one.
func (g gitWorkTree) modeChanged(path string) (bool, error) {
	out, err := g.run("diff", "--raw", "--", path)
	if err != nil {
		return false, err
	}
	fields := strings.Fields(string(out))
	return len(fields) >= 2 && fields[1] != "000000" && strings.TrimPrefix(fields[0], ":") != fields[1], nil
}

func (g gitWorkTree) headContains(path string) bool {
	_, err := g.run("cat-file", "-e", "HEAD:"+path)
	return err == nil
}

func (g gitWorkTree) hasStatus(source, path string) bool {
	out, err := g.run("cat-file", "-t", source+":"+path+"/.status.yaml")
	return err == nil && string(out) == "blob\n"
}

func (g gitWorkTree) restoreSource(path, target string) (string, error) {
	// Prefer HEAD for a staged deletion, even after an earlier archive cycle.
	if g.headContains(path) {
		if !g.hasStatus("HEAD", path) {
			return "", fmt.Errorf("cannot restore %s: %s/.status.yaml is absent from HEAD", path, path)
		}
		tracked, err := g.tracked(path)
		if err != nil {
			return "", err
		}
		if tracked && (path != target || !g.matchesTree("HEAD", path, target)) {
			return "", fmt.Errorf("cannot restore %s: its deletion is not staged and the path is still in HEAD", path)
		}
		return "HEAD", nil
	}
	out, err := g.run("log", "-1", "--format=%H", "--diff-filter=D", "--", path+"/.status.yaml")
	if err != nil {
		return "", err
	}
	if sha := strings.TrimSpace(string(out)); sha != "" {
		source := sha + "^"
		if !g.hasStatus(source, path) {
			return "", fmt.Errorf("cannot restore %s: %s/.status.yaml is absent from %s", path, path, source)
		}
		return source, nil
	}
	return "", fmt.Errorf("cannot restore %s: no deleting commit found and .status.yaml is absent from HEAD", path)
}

func (g gitWorkTree) restorePath(source, path string) error {
	_, err := g.run("restore", "--source="+source, "--staged", "--worktree", "--", path)
	return err
}

// restoreLegacy checks out the historical subtree through a private index.
// This preserves modes and symlinks and includes files marked export-ignore.
func (g gitWorkTree) restoreLegacy(source, oldPath, newPath string) error {
	dest := filepath.Join(string(g), newPath)
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".fab-restore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	tree := filepath.Join(tmp, "files")
	index := "GIT_INDEX_FILE=" + filepath.Join(tmp, "index")
	read := g.command("-c", "core.sparseCheckout=false", "read-tree", source+":"+oldPath)
	read.Env = append(read.Environ(), index)
	if _, err := gitOutput(read); err != nil {
		return err
	}
	checkout := g.command("checkout-index", "--all", "--prefix="+tree+string(os.PathSeparator))
	checkout.Env = append(checkout.Environ(), index)
	if _, err := gitOutput(checkout); err != nil {
		return err
	}
	if err := os.Rename(tree, dest); err != nil {
		return err
	}
	if _, err := g.run("add", "-f", "--", newPath); err != nil {
		return errors.Join(err, os.Rename(dest, tree))
	}
	return nil
}

func (g gitWorkTree) matchesTree(source, oldPath, newPath string) bool {
	_, hidden, err := g.archiveIndexState(newPath)
	if err != nil || len(hidden) > 0 {
		return false
	}
	expected, err := g.run("rev-parse", source+":"+oldPath)
	if err != nil {
		return false
	}
	staged, err := g.run("write-tree", "--prefix="+newPath+"/")
	if err != nil || !bytes.Equal(expected, staged) {
		return false
	}
	if _, err := g.run("diff", "--quiet", "--", newPath); err != nil {
		return false
	}
	entries, err := g.statusEntries(newPath)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if (entry.index == '?' || entry.index == '!') && !(entry.index == '!' && g.isFabSidecar(newPath, entry.path)) {
			return false
		}
	}
	return true
}
