package archive

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testName = "261204-ab12-first-change"
const testStatus = "progress:\n  hydrate: done\nsummary: Original summary\nprs: [https://example.invalid/pull/12]\n"

func addTestChange(t *testing.T, g gitWorkTree, path, title string) {
	t.Helper()
	dir := filepath.Join(string(g), path)
	writeTestFile(t, filepath.Join(dir, ".status.yaml"), testStatus)
	writeTestFile(t, filepath.Join(dir, "plan.md"), "plan\n")
	if title != "" {
		writeTestFile(t, filepath.Join(dir, "intake.md"), "# Intake: "+title+"\n")
	}
}

func requireMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s should be absent, got %v", path, err)
	}
}

func TestArchiveRefusesLocalChanges(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		alter      func(*testing.T, gitWorkTree, string)
	}{
		{"untracked file", "scratch.md", func(t *testing.T, g gitWorkTree, dir string) {
			writeTestFile(t, filepath.Join(dir, "scratch.md"), "local\n")
		}},
		{"modified file", "plan.md", func(t *testing.T, g gitWorkTree, dir string) {
			writeTestFile(t, filepath.Join(dir, "plan.md"), "local\n")
		}},
		{"staged file", "plan.md", func(t *testing.T, g gitWorkTree, dir string) {
			writeTestFile(t, filepath.Join(dir, "plan.md"), "local\n")
			runTestGit(t, g, "add", changePath(testName)+"/plan.md")
		}},
		{"deleted file", "plan.md", func(t *testing.T, g gitWorkTree, dir string) {
			if err := os.Remove(filepath.Join(dir, "plan.md")); err != nil {
				t.Fatal(err)
			}
		}},
		{"untracked folder", "has no tracked files", func(t *testing.T, g gitWorkTree, dir string) {
			runTestGit(t, g, "rm", "-r", "--cached", "--", changePath(testName))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			dir := filepath.Join(string(g), changePath(testName))
			pointer := filepath.Join(string(g), ".fab-status.yaml")
			dispatch := filepath.Join(string(g), ".fab-dispatch", "ab12", "apply.yaml")
			backlog := filepath.Join(fabRoot, "backlog.md")
			addTestChange(t, g, changePath(testName), "First")
			writeTestFile(t, backlog, "- [ ] [ab12] First\n")
			runTestGit(t, g, "add", "fab")
			runTestGit(t, g, "commit", "-qm", "change")
			writeTestFile(t, dispatch, "state\n")
			if err := os.Symlink(changePath(testName)+"/.status.yaml", pointer); err != nil {
				t.Fatal(err)
			}
			tc.alter(t, g, dir)
			before := runTestGit(t, g, "status", "--porcelain", "-uall")
			result, err := ArchiveWithBacklog(fabRoot, "ab12", "")
			if result != nil || !errors.Is(err, ErrArchiveGuard) || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "discard") {
				t.Fatalf("guard: %+v, %v", result, err)
			}
			requireMissing(t, ledgerFile(fabRoot))
			requireMissing(t, filepath.Join(string(g), ".git", "fab-archive.lock"))
			if _, err := os.ReadFile(dispatch); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Readlink(pointer); err != nil {
				t.Fatal(err)
			}
			if after := runTestGit(t, g, "status", "--porcelain", "-uall"); after != before {
				t.Fatalf("guard changed repository:\n%s\n%s", before, after)
			}
		})
	}
}

func TestArchiveRefusesOutsideGit(t *testing.T) {
	g := gitWorkTree(t.TempDir())
	addTestChange(t, g, changePath(testName), "")
	fabRoot := filepath.Join(string(g), "fab")
	if _, err := ArchiveWithBacklog(fabRoot, "ab12", ""); !errors.Is(err, ErrArchiveGuard) || !strings.Contains(err.Error(), "not a Git work tree") {
		t.Fatalf("guard: %v", err)
	}
	requireMissing(t, ledgerFile(fabRoot))
}

func TestArchiveStagesDeletionAndLedger(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := changePath(testName)
	dir := filepath.Join(string(g), path)
	pointer := filepath.Join(string(g), ".fab-status.yaml")
	addTestChange(t, g, path, "First title")
	writeTestFile(t, filepath.Join(fabRoot, "backlog.md"), "- [ ] [ab12] First\n")
	writeTestFile(t, filepath.Join(string(g), ".gitignore"), ".status.yaml.lock\n.fab-*\n")
	runTestGit(t, g, "add", ".")
	runTestGit(t, g, "commit", "-qm", "change")
	head := runTestGit(t, g, "rev-parse", "HEAD")
	if err := os.Symlink(path+"/.status.yaml", pointer); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, ".status.yaml"), strings.Replace(testStatus, "Original summary", "Staged summary", 1))
	runTestGit(t, g, "add", path+"/.status.yaml")
	writeTestFile(t, filepath.Join(dir, ".status.yaml"), strings.Replace(testStatus, "Original summary", "New summary", 1))
	writeTestFile(t, filepath.Join(dir, ".status.yaml.lock"), "")
	writeTestFile(t, filepath.Join(dir, ".fab-dispatch-history.lock"), "")
	writeTestFile(t, filepath.Join(string(g), ".fab-dispatch", "ab12", "apply.yaml"), "temporary\n")
	if err := os.MkdirAll(filepath.Join(dir, "empty", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := ArchiveWithBacklog(fabRoot, "ab12", "")
	if err != nil || result.Delete != "deleted" || result.Ledger != "appended" || result.Backlog != "marked" || result.Pointer != "cleared" {
		t.Fatalf("archive: %+v, %v", result, err)
	}
	for _, path := range []string{dir, pointer, filepath.Join(string(g), ".fab-dispatch", "ab12"), filepath.Join(fabRoot, "changes", "archive")} {
		requireMissing(t, path)
	}
	staged := runTestGit(t, g, "diff", "--cached", "--name-status")
	for _, want := range []string{"M\tfab/backlog.md", "A\t" + ledgerPath, "D\t" + path + "/plan.md"} {
		if !strings.Contains(staged, want) {
			t.Errorf("missing %s in staged changes:\n%s", want, staged)
		}
	}
	want := `{"id":"ab12","name":"261204-ab12-first-change","title":"First title","summary":"New summary","prs":["https://example.invalid/pull/12"],"path":"fab/changes/261204-ab12-first-change"}`
	if got := runTestGit(t, g, "show", ":"+ledgerPath); got != want {
		t.Errorf("ledger = %s, want %s", got, want)
	}
	if got := runTestGit(t, g, "rev-parse", "HEAD"); got != head {
		t.Fatalf("archive committed: %s, want %s", got, head)
	}
	if got, err := List(fabRoot); err != nil || !reflect.DeepEqual(got, []string{testName}) {
		t.Fatalf("list: %v, %v", got, err)
	}
	writeTestFile(t, filepath.Join(fabRoot, "backlog.md"), "- [ ] [ab12] First\n")
	if result, err := ArchiveWithBacklog(fabRoot, "ab12", ""); result != nil || !errors.Is(err, ErrAlreadyArchived) || err.Error() != "already archived: "+testName {
		t.Fatalf("re-archive: %+v, %v", result, err)
	}
	if got := runTestGit(t, g, "show", ":fab/backlog.md"); got != "- [x] [ab12] First" {
		t.Fatalf("backlog retry: %q", got)
	}
}

func TestArchivePartialFailureStillStagesDeletion(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, changePath(testName), "")
	runTestGit(t, g, "add", ".")
	runTestGit(t, g, "commit", "-qm", "change")
	if err := os.Mkdir(filepath.Join(fabRoot, "backlog.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := ArchiveWithBacklog(fabRoot, "ab12", "Custom description")
	if err == nil || result == nil || result.Delete != "deleted" || result.Ledger != "appended" {
		t.Fatalf("expected partial result: %+v, %v", result, err)
	}
	report := FormatArchiveReport(result, false)
	if strings.Contains(report, "Archive complete.") || !strings.Contains(report, "Deleted:") {
		t.Fatalf("partial report: %s", report)
	}
	if ledger := runTestGit(t, g, "show", ":"+ledgerPath); !strings.Contains(ledger, "Custom description") {
		t.Fatalf("ledger: %s", ledger)
	}
}

func TestRestoreFromGit(t *testing.T) {
	for _, tc := range []struct {
		label  string
		path   string
		commit bool
	}{
		{"staged", changePath(testName), false},
		{"committed", changePath(testName), true},
		{"legacy", legacyDir + "/2026/12/" + testName, true},
		{"legacy staged", legacyDir + "/" + testName, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			addTestChange(t, g, tc.path, "")
			writeTestFile(t, filepath.Join(string(g), ".gitattributes"), "*.md export-ignore\n")
			if err := os.Symlink("plan.md", filepath.Join(string(g), tc.path, "plan-link")); err != nil {
				t.Fatal(err)
			}
			runTestGit(t, g, "add", ".")
			runTestGit(t, g, "commit", "-qm", "original")
			if tc.path == changePath(testName) {
				if _, err := Archive(fabRoot, "ab12", ""); err != nil {
					t.Fatal(err)
				}
			} else if result, err := MigrateLegacy(fabRoot); err != nil || result.Deleted != 1 {
				t.Fatalf("migrate: %+v, %v", result, err)
			}
			if tc.commit {
				runTestGit(t, g, "commit", "-qm", "archive")
			}

			result, err := Restore(fabRoot, "AB12", true)
			if err != nil || result.Restore != "restored" || result.Ledger != "removed" || result.Pointer != "switched" {
				t.Fatalf("restore: %+v, %v", result, err)
			}
			path := changePath(testName)
			if got := runTestGit(t, g, "show", ":"+path+"/plan.md"); got != "plan" {
				t.Fatalf("restored plan: %s", got)
			}
			if link, err := os.Readlink(filepath.Join(string(g), path, "plan-link")); err != nil || link != "plan.md" {
				t.Fatalf("restored link: %q, %v", link, err)
			}
			if pointer, err := os.Readlink(filepath.Join(string(g), ".fab-status.yaml")); err != nil || pointer != path+"/.status.yaml" {
				t.Fatalf("active pointer: %q, %v", pointer, err)
			}
			if !tc.commit && tc.path == path {
				if got := runTestGit(t, g, "diff", "--cached", "--name-only", "--", path); got != "" {
					t.Fatalf("undo left staged changes to the folder: %s", got)
				}
			}
			if ledger := runTestGit(t, g, "show", ":"+ledgerPath); ledger != "" {
				t.Fatalf("record not removed: %q", ledger)
			}
			requireMissing(t, filepath.Join(string(g), ".fab-dispatch", "ab12"))
			retry, err := Restore(fabRoot, "ab12", false)
			if err != nil || retry.Restore != "already_in_changes" {
				t.Fatalf("restore retry: %+v, %v", retry, err)
			}
		})
	}
}

func TestArchiveAmbiguityAndMissingRestoreSource(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	writeTestFile(t, filepath.Join(string(g), "README.md"), "project\n")
	runTestGit(t, g, "add", ".")
	runTestGit(t, g, "commit", "-qm", "begin")
	if err := os.MkdirAll(filepath.Join(fabRoot, "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, record := range []Record{{Name: testName, ID: "ab12", Path: changePath(testName)}, {Name: "261204-cd34-other-change", ID: "cd34", Path: changePath("261204-cd34-other-change")}} {
		if _, err := AppendRecord(fabRoot, record); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Archive(fabRoot, "change", ""); err == nil || !strings.Contains(err.Error(), "Multiple archives match") {
		t.Fatalf("archive ambiguity: %v", err)
	}
	for query, want := range map[string]string{"change": "Multiple archives match", "missing": "No archive matches", "ab12": "no deleting commit found"} {
		if _, err := Restore(fabRoot, query, false); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("restore %s: %v (want %s)", query, err, want)
		}
	}
}

func TestMigrateLegacyStagesCleanFoldersAndSkipsLocalChanges(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	flat := legacyDir + "/261204-bb22-flat-change"
	nested := legacyDir + "/2026/10/261005-aa11-nested-change"
	third := legacyDir + "/2026/11/261105-cc33-third-change"
	untracked := legacyDir + "/261204-dd44-untracked-change"
	dirty := legacyDir + "/261204-ee55-dirty-change"
	addTestChange(t, g, flat, "Flat title")
	addTestChange(t, g, nested, "Ignored title")
	addTestChange(t, g, third, "")
	addTestChange(t, g, dirty, "")
	writeTestFile(t, filepath.Join(string(g), legacyDir, "index.md"), "- **261005-aa11-nested-change** — Index title — with dash\n")
	writeTestFile(t, filepath.Join(string(g), legacyDir, ".gitkeep"), "")
	runTestGit(t, g, "add", ".")
	runTestGit(t, g, "commit", "-qm", "legacy")
	head := runTestGit(t, g, "rev-parse", "HEAD")
	addTestChange(t, g, untracked, "")
	writeTestFile(t, filepath.Join(string(g), dirty, "plan.md"), "local edits\n")
	result, err := MigrateLegacy(fabRoot)
	if err != nil || result.Appended != 3 || result.Deleted != 3 || len(result.Skipped) != 2 {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	for _, path := range []string{flat, nested, third} {
		requireMissing(t, filepath.Join(string(g), path))
	}
	for _, path := range []string{untracked, dirty, legacyDir + "/index.md", legacyDir + "/.gitkeep"} {
		if _, err := os.Stat(filepath.Join(string(g), path)); err != nil {
			t.Fatal(err)
		}
	}
	records, err := ReadLedger(fabRoot)
	if err != nil || len(records) != 3 {
		t.Fatalf("read ledger: %v, %v", records, err)
	}
	for i, expected := range []struct{ path, title string }{{nested, "Index title — with dash"}, {third, "third change"}, {flat, "Flat title"}} {
		if r := records[i]; r.Path != expected.path || r.Title != expected.title || r.Summary != "Original summary" {
			t.Errorf("record %d: %+v, want %+v", i, r, expected)
		}
	}
	before := runTestGit(t, g, "status", "--porcelain", "-uall")
	result, err = MigrateLegacy(fabRoot)
	if err != nil || result.Appended != 0 || result.Deleted != 0 || len(result.Skipped) != 2 {
		t.Fatalf("migration retry: %+v, %v", result, err)
	}
	if got := runTestGit(t, g, "status", "--porcelain", "-uall"); got != before {
		t.Fatalf("retry changed the repository:\n%s\n%s", before, got)
	}
	if got := runTestGit(t, g, "rev-parse", "HEAD"); got != head {
		t.Fatalf("migration committed: %s", got)
	}

	// Once the skipped changes are committed, the next run records and
	// deletes them and the legacy markers can be removed.
	runTestGit(t, g, "add", "--", untracked, dirty)
	runTestGit(t, g, "commit", "-qm", "record remaining legacy changes")
	result, err = MigrateLegacy(fabRoot)
	if err != nil || result.Appended != 2 || result.Deleted != 2 || len(result.Skipped) != 0 {
		t.Fatalf("migration after resolving skips: %+v, %v", result, err)
	}
	requireMissing(t, filepath.Join(string(g), legacyDir))
}
