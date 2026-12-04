package archive

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initTestGit(t *testing.T) gitWorkTree {
	t.Helper()
	g := gitWorkTree(t.TempDir())
	runTestGit(t, g, "init", "-q")
	runTestGit(t, g, "config", "user.name", "Fab Test")
	runTestGit(t, g, "config", "user.email", "fab@example.invalid")
	runTestGit(t, g, "config", "commit.gpgsign", "false")
	return g
}

func runTestGit(t *testing.T, g gitWorkTree, args ...string) string {
	t.Helper()
	out, err := g.run(args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(out), "\n")
}

func TestGitWorkTreePathsAndRestoreSource(t *testing.T) {
	g := initTestGit(t)
	const dir = "fab/changes/261204-ab12-foo"
	const status = dir + "/.status.yaml"
	const notes = dir + "/old notes.md"
	writeTestFile(t, filepath.Join(string(g), status), "summary: original\n")
	writeTestFile(t, filepath.Join(string(g), notes), "notes\n")
	writeTestFile(t, filepath.Join(string(g), ".gitignore"), "*.scratch\n")
	runTestGit(t, g, "add", ".")
	runTestGit(t, g, "commit", "-qm", "add change")
	writeTestFile(t, filepath.Join(string(g), notes), "modified\n")
	writeTestFile(t, filepath.Join(string(g), dir, "ignored.scratch"), "local\n")
	tracked, others, err := g.dirtyPaths(dir)
	if err != nil || !reflect.DeepEqual(tracked, []string{notes}) || !reflect.DeepEqual(others, []string{dir + "/ignored.scratch"}) {
		t.Fatalf("dirty paths: %v, %v, %v", tracked, others, err)
	}
	runTestGit(t, g, "rm", "-rf", "--", dir)
	if src, err := g.restoreSource(dir); err != nil || src != "HEAD" {
		t.Fatalf("staged source: %q, %v", src, err)
	}
	runTestGit(t, g, "commit", "-qm", "delete change")
	src, err := g.restoreSource(dir)
	if err != nil || src != runTestGit(t, g, "rev-parse", "HEAD")+"^" {
		t.Fatalf("committed source: %q, %v", src, err)
	}
	if err := g.restorePath(src, dir); err != nil {
		t.Fatal(err)
	}
	if tracked, err := g.tracked(dir); err != nil || !tracked {
		t.Fatalf("restored dir is not staged: %t, %v", tracked, err)
	}
}
