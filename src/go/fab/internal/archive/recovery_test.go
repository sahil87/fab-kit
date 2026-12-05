package archive

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveAndMigrationRefuseHiddenIndexEntries(t *testing.T) {
	for _, flag := range []string{"--assume-unchanged", "--skip-worktree"} {
		for _, operation := range []string{"archive", "migrate"} {
			t.Run(operation+"/"+strings.TrimPrefix(flag, "--"), func(t *testing.T) {
				g := initTestGit(t)
				fabRoot := filepath.Join(string(g), "fab")
				path := changePath(testName)
				if operation == "migrate" {
					path = legacyDir + "/2026/12/" + testName
				}
				addTestChange(t, g, path, "")
				runTestGit(t, g, "add", "fab")
				runTestGit(t, g, "commit", "-qm", "change")
				plan := path + "/plan.md"
				runTestGit(t, g, "update-index", flag, "--", plan)
				writeTestFile(t, filepath.Join(string(g), plan), "hidden edit\n")

				var reason string
				if operation == "archive" {
					result, err := ArchiveWithBacklog(fabRoot, testName, "")
					if result != nil || !errors.Is(err, ErrArchiveGuard) {
						t.Fatalf("archive: %+v, %v", result, err)
					}
					reason = err.Error()
					requireMissing(t, ledgerFile(fabRoot))
				} else {
					result, err := MigrateLegacy(fabRoot)
					if err != nil || result.Deleted != 0 || len(result.Skipped) != 1 {
						t.Fatalf("migration: %+v, %v", result, err)
					}
					reason = result.Skipped[0].Reason
				}
				if !strings.Contains(reason, plan) || !strings.Contains(reason, strings.TrimPrefix(flag, "--")) {
					t.Errorf("refusal did not name the hidden path and flag: %s", reason)
				}
				if got, err := os.ReadFile(filepath.Join(string(g), plan)); err != nil || string(got) != "hidden edit\n" {
					t.Fatalf("hidden edit lost: %q, %v", got, err)
				}
				if staged := runTestGit(t, g, "diff", "--cached", "--name-only", "--", path); staged != "" {
					t.Fatalf("folder changed in the index: %s", staged)
				}
			})
		}
	}
}

func TestArchiveRefusesStatusFileMissingFromHEAD(t *testing.T) {
	for _, stage := range []bool{false, true} {
		name := "untracked"
		if stage {
			name = "staged new"
		}
		t.Run(name, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			path := changePath(testName)
			writeTestFile(t, filepath.Join(string(g), path, "plan.md"), "plan\n")
			runTestGit(t, g, "add", "fab")
			runTestGit(t, g, "commit", "-qm", "commit plan without status")
			status := path + "/.status.yaml"
			writeTestFile(t, filepath.Join(string(g), status), testStatus)
			if stage {
				runTestGit(t, g, "add", status)
			}
			before := runTestGit(t, g, "status", "--porcelain", "-uall")
			result, err := ArchiveWithBacklog(fabRoot, testName, "")
			if result != nil || !errors.Is(err, ErrArchiveGuard) || !strings.Contains(err.Error(), status) {
				t.Fatalf("archive: %+v, %v", result, err)
			}
			if after := runTestGit(t, g, "status", "--porcelain", "-uall"); after != before {
				t.Fatalf("archive changed the new status file: before %q, after %q", before, after)
			}
			requireMissing(t, ledgerFile(fabRoot))
		})
	}
}

func TestArchiveRetryPreservesDispatchAndPointer(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, changePath(testName), "")
	backlog := filepath.Join(fabRoot, "backlog.md")
	writeTestFile(t, backlog, "- [ ] [ab12] Retry backlog mark\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "change")
	// A directory at the backlog path causes the initial mark to fail.
	if err := os.Remove(backlog); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(backlog, 0o755); err != nil {
		t.Fatal(err)
	}
	if result, err := ArchiveWithBacklog(fabRoot, testName, ""); err == nil || result == nil || result.Delete != "deleted" {
		t.Fatalf("expected an archive with a failed backlog mark: %+v, %v", result, err)
	}
	if err := os.Remove(backlog); err != nil {
		t.Fatal(err)
	}
	addTestChange(t, g, changePath("261205-ab12-reused-id"), "")
	dispatch := filepath.Join(string(g), ".fab-dispatch", "ab12", "review-result.yaml")
	writeTestFile(t, dispatch, "live dispatch result\n")
	pointer := filepath.Join(string(g), ".fab-status.yaml")
	// A dangling pointer to the old change is also outside the retry's scope.
	target := changePath(testName) + "/.status.yaml"
	if err := os.Symlink(target, pointer); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, backlog, "- [ ] [ab12] Retry backlog mark\n")

	if _, err := ArchiveWithBacklog(fabRoot, testName, ""); !errors.Is(err, ErrAlreadyArchived) {
		t.Fatalf("archive retry: %v", err)
	}
	if got, err := os.ReadFile(dispatch); err != nil || string(got) != "live dispatch result\n" {
		t.Fatalf("live dispatch state changed: %q, %v", got, err)
	}
	if got, err := os.Readlink(pointer); err != nil || got != target {
		t.Fatalf("pointer changed: %q, %v", got, err)
	}
	if got, err := os.ReadFile(backlog); err != nil || string(got) != "- [x] [ab12] Retry backlog mark\n" {
		t.Fatalf("backlog mark was not retried: %q, %v", got, err)
	}

	if staged := runTestGit(t, g, "show", ":fab/backlog.md"); staged != "- [x] [ab12] Retry backlog mark" {
		t.Errorf("backlog retry did not stage the mark: %q", staged)
	}
}

func TestArchiveRefusesIgnoredLedgerBeforeMutation(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, changePath(testName), "")
	writeTestFile(t, filepath.Join(string(g), ".gitignore"), "/"+ledgerPath+"\n")
	runTestGit(t, g, "add", ".")
	runTestGit(t, g, "commit", "-qm", "change with ignored ledger")
	result, err := ArchiveWithBacklog(fabRoot, testName, "")
	if result != nil || err == nil || !strings.Contains(err.Error(), ledgerPath+" is ignored by Git") {
		t.Fatalf("archive: %+v, %v", result, err)
	}
	if status := runTestGit(t, g, "status", "--porcelain"); status != "" {
		t.Errorf("archive changed Git state: %s", status)
	}
	requireMissing(t, ledgerFile(fabRoot))
	requireMissing(t, filepath.Join(string(g), ".git", "fab-archive.lock"))
}

func TestArchiveRetryPropagatesLedgerStagingError(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, changePath(testName), "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "change")
	if _, err := ArchiveWithBacklog(fabRoot, testName, ""); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, g, "rm", "--cached", "--", ledgerPath)
	writeTestFile(t, filepath.Join(string(g), ".git", "index.lock"), "")
	if _, err := ArchiveWithBacklog(fabRoot, testName, ""); err == nil || errors.Is(err, ErrAlreadyArchived) || !strings.Contains(err.Error(), "stage archive ledger") {
		t.Fatalf("archive retry lost staging error: %v", err)
	}
	if err := os.Remove(filepath.Join(string(g), ".git", "index.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := ArchiveWithBacklog(fabRoot, testName, ""); !errors.Is(err, ErrAlreadyArchived) {
		t.Fatalf("archive retry after releasing index: %v", err)
	}
	if staged := runTestGit(t, g, "diff", "--cached", "--name-only", "--", ledgerPath); staged != ledgerPath {
		t.Fatalf("ledger not staged on retry: %s", staged)
	}
}

func TestRestoreRefusesLegacyFolderWhoseDeletionWasSkipped(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	writeTestFile(t, filepath.Join(string(g), path, "plan.md"), "local edit\n")
	if result, err := MigrateLegacy(fabRoot); err != nil || result.Deleted != 0 || len(result.Skipped) != 1 {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	requireMissing(t, ledgerFile(fabRoot))
	// Simulate an older ledger that recorded this skipped folder.
	if _, err := AppendRecord(fabRoot, Record{ID: "ab12", Name: testName, Path: path}); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, g, "add", ledgerPath)
	stagedLedger := runTestGit(t, g, "show", ":"+ledgerPath)
	result, err := Restore(fabRoot, testName, true)
	if result != nil || err == nil || !strings.Contains(err.Error(), "deletion is not staged") || !strings.Contains(err.Error(), path) {
		t.Fatalf("restore: %+v, %v", result, err)
	}
	if got := runTestGit(t, g, "show", ":"+ledgerPath); got != stagedLedger {
		t.Errorf("restore changed the staged ledger: %q", got)
	}
	if got, err := os.ReadFile(ledgerFile(fabRoot)); err != nil || string(got) != stagedLedger+"\n" {
		t.Errorf("restore changed the working ledger: %q, %v", got, err)
	}
	requireMissing(t, filepath.Join(string(g), changePath(testName)))
	requireMissing(t, filepath.Join(string(g), ".fab-status.yaml"))
}

func TestArchiveAndMigrationRefuseInvalidLedger(t *testing.T) {
	for _, operation := range []string{"archive", "migration without archive tree", "migration with archive tree"} {
		for _, problem := range []string{"unmerged", "malformed"} {
			t.Run(operation+"/"+problem, func(t *testing.T) {
				g := initTestGit(t)
				fabRoot := filepath.Join(string(g), "fab")
				path := changePath(testName)
				switch operation {
				case "archive":
					addTestChange(t, g, path, "")
				case "migration with archive tree":
					path = legacyDir + "/" + testName
					addTestChange(t, g, path, "")
				}
				writeTestFile(t, ledgerFile(fabRoot), "")
				if _, err := AppendRecord(fabRoot, Record{ID: "cd34", Name: "261204-cd34-earlier", Path: changePath("261204-cd34-earlier")}); err != nil {
					t.Fatal(err)
				}
				runTestGit(t, g, "add", "fab")
				runTestGit(t, g, "commit", "-qm", "fixture")

				want := "line 1"
				if problem == "unmerged" {
					// Leave valid JSON in the worktree, but three stage entries
					// in the index. Parsing alone must not resolve the conflict.
					makeIndexConflict(t, g, ledgerPath)
					want = "unmerged index entries"
				} else {
					writeTestFile(t, ledgerFile(fabRoot), "{malformed\n")
				}
				before := runTestGit(t, g, "ls-files", "--stage", "--", "fab")
				payload, err := os.ReadFile(ledgerFile(fabRoot))
				if err != nil {
					t.Fatal(err)
				}

				if operation == "archive" {
					_, err = ArchiveWithBacklog(fabRoot, testName, "")
				} else {
					_, err = MigrateLegacy(fabRoot)
				}
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("expected %q, got %v", want, err)
				}
				if after := runTestGit(t, g, "ls-files", "--stage", "--", "fab"); after != before {
					t.Fatalf("operation changed the index:\nbefore:\n%s\nafter:\n%s", before, after)
				}
				if got, err := os.ReadFile(ledgerFile(fabRoot)); err != nil || string(got) != string(payload) {
					t.Fatalf("operation changed the ledger: %q, %v", got, err)
				}
				if operation != "migration without archive tree" {
					if _, err := os.Stat(filepath.Join(string(g), path, "plan.md")); err != nil {
						t.Fatalf("change folder altered: %v", err)
					}
				}
			})
		}
	}
}

func TestRestoreResumesAfterLedgerStagingFailure(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := changePath(testName)
	addTestChange(t, g, path, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "change")
	if _, err := ArchiveWithBacklog(fabRoot, testName, ""); err != nil {
		t.Fatal(err)
	}

	runTestGit(t, g, "rm", "--cached", "--", ledgerPath)
	exclude := filepath.Join(string(g), ".git", "info", "exclude")
	writeTestFile(t, exclude, "/"+ledgerPath+"\n")
	result, err := Restore(fabRoot, testName, true)
	if err == nil || !strings.Contains(err.Error(), "ignored by Git") || result == nil || result.Ledger != "failed" {
		t.Fatalf("first restore: %+v, %v", result, err)
	}
	if diff := runTestGit(t, g, "diff", "HEAD", "--", path); diff != "" {
		t.Fatalf("folder does not match HEAD after first restore: %s", diff)
	}
	if records, err := ReadLedger(fabRoot); err != nil || len(records) != 1 {
		t.Fatalf("record did not survive staging failure: %+v, %v", records, err)
	}
	pointer := filepath.Join(string(g), ".fab-status.yaml")
	requireMissing(t, pointer)

	writeTestFile(t, exclude, "")
	plan := filepath.Join(string(g), path, "plan.md")
	writeTestFile(t, plan, "local edit\n")
	if result, err := Restore(fabRoot, testName, true); err == nil || result != nil {
		t.Fatalf("restore accepted a dirty destination: %+v, %v", result, err)
	}
	if records, err := ReadLedger(fabRoot); err != nil || len(records) != 1 {
		t.Fatalf("dirty destination lost the ledger record: %+v, %v", records, err)
	}
	writeTestFile(t, plan, "plan\n")
	result, err = Restore(fabRoot, testName, true)
	if err != nil || result.Ledger != "removed" || result.Pointer != "switched" {
		t.Fatalf("restore retry: %+v, %v", result, err)
	}
	if staged := runTestGit(t, g, "show", ":"+ledgerPath); staged != "" {
		t.Errorf("staged ledger still contains the record: %q", staged)
	}
	if target, err := os.Readlink(pointer); err != nil || target != path+"/.status.yaml" {
		t.Errorf("pointer = %q, %v", target, err)
	}
}

func TestArchiveAndMigrationRefuseUnrecoverableSources(t *testing.T) {
	for _, operation := range []string{"archive", "migration"} {
		for _, ignored := range []string{".status.yaml", "local-notes.txt"} {
			t.Run(operation+"/"+ignored, func(t *testing.T) {
				g := initTestGit(t)
				fabRoot := filepath.Join(string(g), "fab")
				path := changePath(testName)
				if operation == "migration" {
					path = legacyDir + "/2026/12/" + testName
				}
				addTestChange(t, g, path, "")
				writeTestFile(t, filepath.Join(string(g), ".gitignore"), "/"+path+"/"+ignored+"\n")
				runTestGit(t, g, "add", ".")
				runTestGit(t, g, "commit", "-qm", "change")
				file := filepath.Join(string(g), path, ignored)
				if ignored != ".status.yaml" {
					writeTestFile(t, file, "local data\n")
				}
				before, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}

				var reason string
				if operation == "archive" {
					result, err := ArchiveWithBacklog(fabRoot, testName, "")
					if result != nil || !errors.Is(err, ErrArchiveGuard) {
						t.Fatalf("archive: %+v, %v", result, err)
					}
					reason = err.Error()
				} else {
					result, err := MigrateLegacy(fabRoot)
					if err != nil || result.Appended != 0 || result.Deleted != 0 || len(result.Skipped) != 1 {
						t.Fatalf("migration: %+v, %v", result, err)
					}
					reason = result.Skipped[0].Reason
				}
				if !strings.Contains(reason, "ignored files") || !strings.Contains(reason, path+"/"+ignored) {
					t.Errorf("ignored path not identified: %s", reason)
				}
				if ignored == ".status.yaml" && !strings.Contains(reason, "not tracked in HEAD") {
					t.Errorf("missing status not identified: %s", reason)
				}
				if got, err := os.ReadFile(file); err != nil || string(got) != string(before) {
					t.Errorf("local data changed: %q, %v", got, err)
				}
				if staged := runTestGit(t, g, "diff", "--cached", "--name-only"); staged != "" {
					t.Errorf("staged changes after refusal: %q", staged)
				}
				requireMissing(t, ledgerFile(fabRoot))
			})
		}
	}
}

func TestRestoreRefusesSourceMissingStatus(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/" + testName
	writeTestFile(t, filepath.Join(string(g), path, "plan.md"), "committed plan\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change without status")
	if _, err := AppendRecord(fabRoot, Record{ID: "ab12", Name: testName, Path: path}); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, g, "rm", "-r", "--", path)
	runTestGit(t, g, "add", ledgerPath)
	before := runTestGit(t, g, "show", ":"+ledgerPath)

	result, err := Restore(fabRoot, testName, true)
	if result != nil || err == nil || !strings.Contains(err.Error(), path+"/.status.yaml is absent from HEAD") {
		t.Fatalf("restore: %+v, %v", result, err)
	}
	requireMissing(t, filepath.Join(string(g), changePath(testName)))
	requireMissing(t, filepath.Join(string(g), ".fab-status.yaml"))
	if after := runTestGit(t, g, "show", ":"+ledgerPath); after != before {
		t.Errorf("staged ledger changed: %q", after)
	}
	if after, err := os.ReadFile(ledgerFile(fabRoot)); err != nil || string(after) != before+"\n" {
		t.Errorf("working ledger changed: %q, %v", after, err)
	}
}

func TestArchiveReportsAllOffendingPathsTogether(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := changePath(testName)
	dir := filepath.Join(string(g), path)
	addTestChange(t, g, path, "")
	writeTestFile(t, filepath.Join(dir, "hidden.md"), "original\n")
	writeTestFile(t, filepath.Join(string(g), ".gitignore"), "*.scratch\n")
	runTestGit(t, g, "add", ".")
	runTestGit(t, g, "commit", "-qm", "change")
	runTestGit(t, g, "update-index", "--assume-unchanged", "--", path+"/hidden.md")
	for _, file := range []string{"plan.md", "hidden.md", "regular.txt", "note.scratch"} {
		writeTestFile(t, filepath.Join(dir, file), file+" local contents\n")
	}
	result, err := ArchiveWithBacklog(fabRoot, testName, "")
	if result != nil || !errors.Is(err, ErrArchiveGuard) {
		t.Fatalf("archive should refuse: %+v, %v", result, err)
	}
	for _, want := range []string{
		"modified, staged, or deleted paths (commit or discard first): " + path + "/plan.md",
		"untracked paths (commit or discard first): " + path + "/regular.txt",
		"ignored files out of the change folder first: " + path + "/note.scratch",
		"skip-worktree flags on these paths first: " + path + "/hidden.md",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing guard category %q in %s", want, err)
		}
	}
	for _, file := range []string{"plan.md", "hidden.md", "regular.txt", "note.scratch"} {
		if got, err := os.ReadFile(filepath.Join(dir, file)); err != nil || string(got) != file+" local contents\n" {
			t.Errorf("%s changed: %q, %v", file, got, err)
		}
	}
	requireMissing(t, ledgerFile(fabRoot))
}

func TestArchiveRefusesUnmergedBacklogOnFirstRunAndRetry(t *testing.T) {
	for _, retry := range []bool{false, true} {
		name := "first run"
		if retry {
			name = "retry"
		}
		t.Run(name, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			path := changePath(testName)
			addTestChange(t, g, path, "")
			backlog := filepath.Join(string(g), backlogGitPath)
			writeTestFile(t, backlog, "- [ ] [ab12] Pending mark\n")
			runTestGit(t, g, "add", "fab")
			runTestGit(t, g, "commit", "-qm", "change")
			if retry {
				if _, err := Archive(fabRoot, testName, ""); err != nil {
					t.Fatal(err)
				}
				// A retry must detect the conflict before restaging the ledger.
				runTestGit(t, g, "rm", "--cached", "--", ledgerPath)
			}
			makeIndexConflict(t, g, backlogGitPath)
			const contents = "<<<<<<< ours\nA\n=======\nB\n>>>>>>> theirs\n- [ ] [ab12] Pending mark\n"
			writeTestFile(t, backlog, contents)
			before := runTestGit(t, g, "ls-files", "--stage", "--", "fab")

			result, err := ArchiveWithBacklog(fabRoot, testName, "")
			if result != nil || err == nil || errors.Is(err, ErrAlreadyArchived) || !strings.Contains(err.Error(), backlogGitPath+" has unmerged index entries") {
				t.Fatalf("archive should refuse: %+v, %v", result, err)
			}
			if after := runTestGit(t, g, "ls-files", "--stage", "--", "fab"); after != before {
				t.Errorf("index changed:\n%s\n%s", before, after)
			}
			if got, err := os.ReadFile(backlog); err != nil || string(got) != contents {
				t.Errorf("backlog conflict changed: %q, %v", got, err)
			}
			if !retry {
				requireMissing(t, ledgerFile(fabRoot))
			}
		})
	}
}

func TestArchiveRetryStagesPreviouslyWrittenBacklogMark(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, changePath(testName), "")
	backlog := filepath.Join(string(g), backlogGitPath)
	writeTestFile(t, backlog, "Header in HEAD\n- [ ] [ab12] Pending mark\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "change")
	const staged = "Already staged header edit\n- [ ] [ab12] Pending mark"
	const marked = "Already staged header edit\n- [x] [ab12] Pending mark"
	writeTestFile(t, backlog, staged+"\n")
	runTestGit(t, g, "add", backlogGitPath)
	rejectGitOperation(t, "add", backlogGitPath)

	result, err := ArchiveWithBacklog(fabRoot, testName, "")
	if err == nil || !strings.Contains(err.Error(), "stage backlog update") || result == nil || result.Delete != "deleted" {
		t.Fatalf("archive staging failure: %+v, %v", result, err)
	}
	if got := runTestGit(t, g, "show", ":"+backlogGitPath); got != staged {
		t.Errorf("index changed after failed add: %q", got)
	}
	if got, err := os.ReadFile(backlog); err != nil || string(got) != marked+"\n" {
		t.Fatalf("worktree mark was not written: %q, %v", got, err)
	}

	t.Setenv("FAB_TEST_GIT_PATH", "")
	if _, err := ArchiveWithBacklog(fabRoot, testName, ""); !errors.Is(err, ErrAlreadyArchived) {
		t.Fatalf("archive retry: %v", err)
	}
	if got := runTestGit(t, g, "show", ":"+backlogGitPath); got != marked {
		t.Fatalf("retry did not stage the mark over the index version: %q", got)
	}
}
