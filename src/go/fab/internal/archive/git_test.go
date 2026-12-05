package archive

import (
	"fmt"
	"os"
	"os/exec"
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

func makeIndexConflict(t *testing.T, g gitWorkTree, path string) {
	t.Helper()
	oid := runTestGit(t, g, "rev-parse", "HEAD:"+path)
	cmd := g.command("update-index", "--index-info")
	cmd.Stdin = strings.NewReader(fmt.Sprintf("0 %[1]s\t%[3]s\n100644 %[2]s 1\t%[3]s\n100644 %[2]s 2\t%[3]s\n100644 %[2]s 3\t%[3]s\n", strings.Repeat("0", len(oid)), oid, path))
	if _, err := gitOutput(cmd); err != nil {
		t.Fatal(err)
	}
}

func rejectGitOperation(t *testing.T, command, path string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	shim := filepath.Join(binDir, "git")
	script := `#!/bin/sh
for arg do last=$arg; done
if [ "$2" = "$FAB_TEST_GIT_COMMAND" ] && [ "$last" = "$FAB_TEST_GIT_PATH" ]; then
  printf '%s\n' 'test Git operation refused' >&2
  exit 1
fi
exec "$FAB_TEST_REAL_GIT" "$@"
`
	if err := os.WriteFile(shim, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAB_TEST_REAL_GIT", git)
	t.Setenv("FAB_TEST_GIT_COMMAND", command)
	t.Setenv("FAB_TEST_GIT_PATH", path)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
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
	statusEntries, err := g.statusEntries(dir)
	if err != nil || !reflect.DeepEqual(statusEntries, []gitStatus{{' ', 'M', notes}, {'!', '!', dir + "/ignored.scratch"}}) {
		t.Fatalf("status paths: %v, %v", statusEntries, err)
	}
	runTestGit(t, g, "rm", "-rf", "--", dir)
	if src, err := g.restoreSource(dir, dir); err != nil || src != "HEAD" {
		t.Fatalf("staged source: %q, %v", src, err)
	}
	runTestGit(t, g, "commit", "-qm", "delete change")
	src, err := g.restoreSource(dir, dir)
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
