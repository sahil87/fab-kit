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

func (g gitWorkTree) dirtyPaths(path string) (tracked, others []string, err error) {
	// Ask ls-files for all untracked paths, including ignored files. A forced
	// archive must account for local content even when git status hides it.
	untracked, err := g.run("ls-files", "--others", "-z", "--", path)
	if err != nil {
		return nil, nil, err
	}
	tracked, err = g.statusPaths(path, "no")
	return tracked, decodeGitPaths(untracked, 0), err
}

func (g gitWorkTree) statusPaths(path, untracked string) ([]string, error) {
	out, err := g.run("--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files="+untracked, "--no-renames", "--ignore-submodules=none", "--", path)
	return decodeGitPaths(out, 3), err
}

func (g gitWorkTree) ignored(path string) bool {
	// check-ignore accepts literal paths and rejects pathspec magic.
	cmd := exec.Command("git", "check-ignore", "-q", "--", path)
	cmd.Dir = string(g)
	return cmd.Run() == nil
}

func decodeGitPaths(data []byte, prefixLen int) []string {
	var paths []string
	for field := range bytes.SplitSeq(data, []byte{0}) {
		if len(field) > prefixLen {
			paths = append(paths, string(field[prefixLen:]))
		}
	}
	return paths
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

func (g gitWorkTree) restoreSource(path string) (string, error) {
	// Prefer HEAD when it still contains the path. An earlier archive/restore
	// cycle may already have a deleting commit even though this one is staged.
	if _, err := g.run("cat-file", "-e", "HEAD:"+path+"/.status.yaml"); err == nil {
		return "HEAD", nil
	}
	out, err := g.run("log", "-1", "--format=%H", "--diff-filter=D", "--", path+"/.status.yaml")
	if err != nil {
		return "", err
	}
	if sha := strings.TrimSpace(string(out)); sha != "" {
		return sha + "^", nil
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
	untracked, err := g.run("ls-files", "--others", "-z", "--", newPath)
	return err == nil && len(untracked) == 0
}
