package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fab change archive with no argument must be a usage error (non-zero exit),
// not exit-0 help text (k4ge).
func TestChangeArchiveCmd_NoArgIsUsageError(t *testing.T) {
	cmd := changeArchiveCmd()
	cmd.SetArgs([]string{})
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected a usage error when no argument is given")
	}
}

func commitArchiveFixture(t *testing.T, root string) {
	t.Helper()
	gitRun(t, root, "init", "-q")
	gitRun(t, root, "add", ".")
	gitRun(t, root, "-c", "commit.gpgsign=false", "commit", "-qm", "change fixture")
}

func TestChangeArchiveRestoreAndList(t *testing.T) {
	root := t.TempDir()
	const folder = "261204-ab12-first-change"
	dir := makeArchivable(t, root, folder)
	commitArchiveFixture(t, root)
	chdirTestEnv(t, root, nil)
	mustWrite(t, filepath.Join(dir, "scratch.md"), "untracked")

	if out, stderr, code := runFabCLI(t, "change", "archive", "ab12", "--report"); code != 1 || out != "" || !strings.Contains(stderr, "scratch.md") {
		t.Fatalf("guard: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	if err := os.Remove(filepath.Join(dir, "scratch.md")); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runFabCLI(t, "change", "archive", "ab12", "--report")
	if code != 0 || stderr != "" || !strings.Contains(out, "Deleted:") || !strings.Contains(out, "Ledger:") || !strings.HasSuffix(out, "Archive complete.\n") {
		t.Fatalf("archive: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	for _, args := range [][]string{{"list", "--archive"}, {"list", "--archive", "--show-stats"}, {"archive-list"}} {
		if out, stderr, code := runFabCLI(t, append([]string{"change"}, args...)...); code != 0 || out != folder+"\n" {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, out, stderr)
		}
	}
	if out, stderr, code := runFabCLI(t, "change", "archive", "ab12"); code != 0 || out != "already archived: "+folder+"\n" {
		t.Fatalf("archive retry: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	if out, stderr, code := runFabCLI(t, "change", "restore", "AB12"); code != 0 || !strings.Contains(out, "restore: restored\nledger: removed") {
		t.Fatalf("restore: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	if out, stderr, code := runFabCLI(t, "change", "archive", "ab12"); code != 0 || !strings.Contains(out, "delete: deleted\nledger: appended") {
		t.Fatalf("archive YAML: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestChangeArchiveMigrateLegacy(t *testing.T) {
	root := t.TempDir()
	const legacy = "fab/changes/archive/2026/12/261204-ab12-legacy"
	mustWrite(t, filepath.Join(root, legacy, ".status.yaml"), "summary: Old summary\n")
	commitArchiveFixture(t, root)
	chdirTestEnv(t, root, nil)
	if out, stderr, code := runFabCLI(t, "change", "archive", "--help"); code != 0 || !strings.Contains(out, "--migrate-legacy") {
		t.Fatalf("capability probe: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	for _, args := range [][]string{{"archive"}, {"archive", "ab12", "--migrate-legacy"}, {"archive", "--description=title", "--migrate-legacy"}} {
		if out, stderr, code := runFabCLI(t, append([]string{"change"}, args...)...); code != 2 {
			t.Fatalf("usage %v: exit %d, stdout %q, stderr %q", args, code, out, stderr)
		}
	}
	out, stderr, code := runFabCLI(t, "change", "archive", "--migrate-legacy", "--report")
	if code != 0 || stderr != "" || !strings.Contains(out, "1 record(s) appended, 1 folder(s) deleted") {
		t.Fatalf("migrate: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	if out, stderr, code := runFabCLI(t, "change", "archive", "--migrate-legacy"); code != 0 || !strings.Contains(out, "Skipping legacy archive migration") {
		t.Fatalf("migrate retry: exit %d, stdout %q, stderr %q", code, out, stderr)
	}
}

func TestChangeArchiveReportsUnstagedBacklogMark(t *testing.T) {
	root := t.TempDir()
	makeArchivable(t, root, "261204-ab12-first-change")
	backlog := filepath.Join(root, "fab", "backlog.md")
	const pending = "- [ ] [ab12] Pending mark\n"
	const otherEdit = "Unrelated edit\n"
	mustWrite(t, backlog, pending)
	commitArchiveFixture(t, root)
	chdirTestEnv(t, root, nil)
	mustWrite(t, backlog, pending+otherEdit)

	const note = "done (not staged — fab/backlog.md has other changes)"
	for _, tc := range []struct{ flag, prefix string }{{"--report", "Archive:"}, {"", "already archived:"}} {
		args := []string{"change", "archive", "ab12"}
		if tc.flag != "" {
			args = append(args, tc.flag)
		}
		if out, stderr, code := runFabCLI(t, args...); code != 0 || !strings.HasPrefix(out, tc.prefix) || !strings.Contains(out, note) {
			t.Fatalf("archive with unrelated backlog edits: exit %d, stdout %q, stderr %q", code, out, stderr)
		}
	}
	if got, err := os.ReadFile(backlog); err != nil || string(got) != strings.Replace(pending, "[ ]", "[x]", 1)+otherEdit {
		t.Errorf("backlog contents: %q, %v", got, err)
	}
	cmd := exec.Command("git", "show", ":fab/backlog.md")
	cmd.Dir = root
	if got, err := cmd.CombinedOutput(); err != nil || string(got) != pending {
		t.Errorf("backlog index changed: %q, %v", got, err)
	}
}
