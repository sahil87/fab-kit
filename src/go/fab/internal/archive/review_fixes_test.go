package archive

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateLegacyRefusesUnmergedIndex(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	index := legacyDir + "/index.md"
	writeTestFile(t, filepath.Join(string(g), index), "- **"+testName+"** — Curated title\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	makeIndexConflict(t, g, index)
	const resolution = "- **" + testName + "** — Hand-written resolution\n"
	writeTestFile(t, filepath.Join(string(g), index), resolution)
	before := runTestGit(t, g, "ls-files", "--stage", "--", "fab")

	result, err := MigrateLegacy(fabRoot)
	if result != nil || !errors.Is(err, ErrArchiveGuard) || !strings.Contains(err.Error(), index) {
		t.Fatalf("migration should refuse: %+v, %v", result, err)
	}
	if after := runTestGit(t, g, "ls-files", "--stage", "--", "fab"); after != before {
		t.Errorf("index changed:\n%s\n%s", before, after)
	}
	if got, err := os.ReadFile(filepath.Join(string(g), index)); err != nil || string(got) != resolution {
		t.Errorf("working resolution changed: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(string(g), path, ".status.yaml")); err != nil {
		t.Errorf("legacy folder removed: %v", err)
	}
	requireMissing(t, ledgerFile(fabRoot))
}

func TestArchiveLeavesBacklogModeChangeUnstaged(t *testing.T) {
	g := initTestGit(t)
	runTestGit(t, g, "config", "core.filemode", "true")
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, changePath(testName), "")
	backlog := filepath.Join(string(g), backlogGitPath)
	writeTestFile(t, backlog, "- [ ] [ab12] Pending mark\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "change")
	if err := os.Chmod(backlog, 0o755); err != nil {
		t.Fatal(err)
	}
	if runTestGit(t, g, "diff", "--raw", "--", backlogGitPath) == "" {
		t.Skip("filesystem does not record the executable bit")
	}

	result, err := ArchiveWithBacklog(fabRoot, testName, "")
	if err != nil || result == nil || result.Backlog != BacklogDoneUnstaged {
		t.Fatalf("archive: %+v, %v", result, err)
	}
	if mode := strings.Fields(runTestGit(t, g, "ls-files", "--stage", "--", backlogGitPath))[0]; mode != "100644" {
		t.Errorf("unrelated mode change staged: %s", mode)
	}
	if got := runTestGit(t, g, "show", ":"+backlogGitPath); strings.Contains(got, "[x]") {
		t.Errorf("mark staged with an unrelated mode change: %q", got)
	}
}

func TestArchiveUnmergedBacklogIsGuardRefusal(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, changePath(testName), "")
	writeTestFile(t, filepath.Join(string(g), backlogGitPath), "- [ ] [ab12] Pending mark\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "change")
	makeIndexConflict(t, g, backlogGitPath)

	if _, err := ArchiveWithBacklog(fabRoot, testName, ""); !errors.Is(err, ErrArchiveGuard) {
		t.Fatalf("unmerged backlog should be a guard refusal (batch counts it as skipped): %v", err)
	}
}

func TestArchiveBacklogNoMatchStaysNotFound(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, changePath(testName), "")
	backlog := filepath.Join(string(g), backlogGitPath)
	writeTestFile(t, backlog, "- [ ] [zz99] Other item\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "change")
	writeTestFile(t, backlog, "Unrelated edit\n- [ ] [zz99] Other item\n")

	result, err := ArchiveWithBacklog(fabRoot, testName, "")
	if err != nil || result == nil || result.Backlog != "not_found" {
		t.Fatalf("archive: %+v, %v", result, err)
	}
}

func TestMigrateLegacyKeepsRecordWhenUntrackedFilesReoccupyDeletedPath(t *testing.T) {
	for _, commit := range []bool{false, true} {
		name := "deletion staged"
		if commit {
			name = "deletion committed"
		}
		t.Run(name, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			path := legacyDir + "/2026/12/" + testName
			addTestChange(t, g, path, "")
			runTestGit(t, g, "add", "fab")
			runTestGit(t, g, "commit", "-qm", "legacy change")
			if result, err := MigrateLegacy(fabRoot); err != nil || result.Deleted != 1 {
				t.Fatalf("first migration: %+v, %v", result, err)
			}
			if commit {
				runTestGit(t, g, "commit", "-qm", "migrate")
			}
			// An untracked status file reappears at the deleted legacy path.
			writeTestFile(t, filepath.Join(string(g), path, ".status.yaml"), testStatus)

			// Indistinguishable from an unfinished run: refuse, change nothing.
			if _, err := MigrateLegacy(fabRoot); !errors.Is(err, ErrArchiveGuard) || !strings.Contains(err.Error(), "untracked leftovers of "+path) {
				t.Fatalf("retry should refuse and name the leftover: %v", err)
			}
			if records, err := ReadLedger(fabRoot); err != nil || len(records) != 1 || records[0].Name != testName {
				t.Fatalf("record for a completed deletion was dropped: %+v, %v", records, err)
			}
			if staged := runTestGit(t, g, "show", ":"+ledgerPath); !strings.Contains(staged, testName) {
				t.Fatalf("staged ledger lost the record: %q", staged)
			}
		})
	}
}

func TestMigrateLegacyRefusesUnmergedMarkerWhenArchiveDirIsGone(t *testing.T) {
	for _, marker := range []string{"index.md", ".gitkeep"} {
		t.Run(marker, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			path := legacyDir + "/" + marker
			writeTestFile(t, filepath.Join(string(g), path), "marker\n")
			writeTestFile(t, filepath.Join(string(g), "fab", "changes", "archive.jsonl"), "")
			runTestGit(t, g, "add", "fab")
			runTestGit(t, g, "commit", "-qm", "legacy marker")
			makeIndexConflict(t, g, path)
			if err := os.RemoveAll(filepath.Join(string(g), legacyDir)); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(string(g), "fab", "changes", "archive.jsonl"), `{"id":"ab12","name":"`+testName+`","title":"Edited","summary":"","prs":[],"path":"fab/changes/`+testName+`"}`+"\n")
			before := runTestGit(t, g, "ls-files", "--stage", "--", "fab")

			result, err := MigrateLegacy(fabRoot)
			if result != nil || !errors.Is(err, ErrArchiveGuard) || !strings.Contains(err.Error(), path) {
				t.Fatalf("migration should refuse: %+v, %v", result, err)
			}
			if after := runTestGit(t, g, "ls-files", "--stage", "--", "fab"); after != before {
				t.Errorf("index changed:\n%s\n%s", before, after)
			}
		})
	}
}

func TestMigrateLegacyKeepsRecordWhenNewFileIsStagedUnderDeletedPath(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	if result, err := MigrateLegacy(fabRoot); err != nil || result.Deleted != 1 {
		t.Fatalf("first migration: %+v, %v", result, err)
	}
	runTestGit(t, g, "commit", "-qm", "migrate")
	writeTestFile(t, filepath.Join(string(g), path, "notes.txt"), "added later\n")
	runTestGit(t, g, "add", "--", path+"/notes.txt")

	if _, err := MigrateLegacy(fabRoot); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if records, err := ReadLedger(fabRoot); err != nil || len(records) != 1 {
		t.Fatalf("record for a completed deletion was dropped: %+v, %v", records, err)
	}
	if staged := runTestGit(t, g, "show", ":"+ledgerPath); !strings.Contains(staged, testName) {
		t.Fatalf("staged ledger lost the record: %q", staged)
	}
}

func TestMigrateLegacyKeepsRecordWhenLaterCommitAddsFileUnderDeletedPath(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	if result, err := MigrateLegacy(fabRoot); err != nil || result.Deleted != 1 {
		t.Fatalf("first migration: %+v, %v", result, err)
	}
	runTestGit(t, g, "commit", "-qm", "migrate")
	writeTestFile(t, filepath.Join(string(g), path, "notes.txt"), "added later\n")
	runTestGit(t, g, "add", "--", path+"/notes.txt")
	runTestGit(t, g, "commit", "-qm", "later file under the old path")

	if _, err := MigrateLegacy(fabRoot); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if records, err := ReadLedger(fabRoot); err != nil || len(records) != 1 {
		t.Fatalf("record for a committed deletion was dropped: %+v, %v", records, err)
	}
	if staged := runTestGit(t, g, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("retry staged changes: %q", staged)
	}
}

// interruptAfterIndexWrite reproduces a migration whose atomic index write
// landed but whose worktree update did not: the index holds the record and the
// deletions, while the worktree still has the folder and the old ledger.
func interruptAfterIndexWrite(t *testing.T, g gitWorkTree, fabRoot, path string) {
	t.Helper()
	record, err := makeRecord(g, path, "Title")
	if err != nil {
		t.Fatal(err)
	}
	ledger, _, err := appendedLedger(nil, nil, []Record{record})
	if err != nil {
		t.Fatal(err)
	}
	hash := g.command("hash-object", "-w", "--stdin")
	hash.Stdin = strings.NewReader(string(ledger))
	blob, err := gitOutput(hash)
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.TrimSpace(string(blob))
	zero := strings.Repeat("0", len(sha))
	update := g.command("update-index", "--index-info")
	update.Stdin = strings.NewReader("0 " + zero + "\t" + path + "/.status.yaml\n0 " + zero + "\t" + path + "/plan.md\n100644 " + sha + "\t" + ledgerPath + "\n")
	if _, err := gitOutput(update); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateLegacyRefusesUnfinishedEarlierMigration(t *testing.T) {
	for _, absentTree := range []bool{false, true} {
		name := "legacy tree present"
		if absentTree {
			name = "legacy tree gone"
		}
		t.Run(name, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			path := legacyDir + "/2026/12/" + testName
			addTestChange(t, g, path, "")
			runTestGit(t, g, "add", "fab")
			runTestGit(t, g, "commit", "-qm", "legacy change")
			interruptAfterIndexWrite(t, g, fabRoot, path)
			if absentTree {
				if err := os.RemoveAll(filepath.Join(string(g), legacyDir)); err != nil {
					t.Fatal(err)
				}
				writeTestFile(t, ledgerFile(fabRoot), "")
			}
			before := runTestGit(t, g, "ls-files", "--stage")
			ledgerBefore, _ := os.ReadFile(ledgerFile(fabRoot))

			_, err := MigrateLegacy(fabRoot)
			if !errors.Is(err, ErrArchiveGuard) || !strings.Contains(err.Error(), "every staged record unchanged") {
				t.Fatalf("expected a refusal with recovery steps: %v", err)
			}
			if !absentTree && !strings.Contains(err.Error(), "untracked leftovers of "+path) {
				t.Errorf("refusal did not name the leftover folder: %v", err)
			}
			if after := runTestGit(t, g, "ls-files", "--stage"); after != before {
				t.Fatalf("index changed:\n%s\n%s", before, after)
			}
			if got, _ := os.ReadFile(ledgerFile(fabRoot)); string(got) != string(ledgerBefore) {
				t.Fatalf("working ledger changed: %q", got)
			}
			if !absentTree {
				if _, err := os.Stat(filepath.Join(string(g), path, "plan.md")); err != nil {
					t.Fatalf("leftover folder altered: %v", err)
				}
			}
		})
	}
}

func TestMigrateLegacyRefusesMalformedStagedLedger(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	addTestChange(t, g, legacyDir+"/2026/12/"+testName, "")
	const valid = `{"id":"zz99","name":"261204-zz99-other","title":"","summary":"","prs":[],"path":"fab/changes/261204-zz99-other"}` + "\n"
	writeTestFile(t, ledgerFile(fabRoot), valid)
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "fixture")
	writeTestFile(t, ledgerFile(fabRoot), valid+"{malformed\n")
	runTestGit(t, g, "add", "--", ledgerPath)
	writeTestFile(t, ledgerFile(fabRoot), valid)

	if _, err := MigrateLegacy(fabRoot); !errors.Is(err, ErrArchiveGuard) || !strings.Contains(err.Error(), "staged") {
		t.Fatalf("expected refusal for a malformed staged ledger: %v", err)
	}
	if got, _ := os.ReadFile(ledgerFile(fabRoot)); string(got) != valid {
		t.Fatalf("valid working ledger overwritten: %q", got)
	}
}

func TestMigrateLegacyHandlesNewlineInFileName(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	odd := path + "/odd\nname.txt"
	writeTestFile(t, filepath.Join(string(g), odd), "attachment\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")

	result, err := MigrateLegacy(fabRoot)
	if err != nil || result.Deleted != 1 || len(result.Skipped) != 0 {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	requireMissing(t, filepath.Join(string(g), path))
	if tracked := runTestGit(t, g, "ls-files", "--", path); tracked != "" {
		t.Fatalf("files still staged: %q", tracked)
	}
}

func TestMigrateLegacySkipsSymlinkedFolder(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	real := "elsewhere/" + testName
	addTestChange(t, g, real, "")
	if err := os.MkdirAll(filepath.Join(string(g), legacyDir, "2026", "12"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := legacyDir + "/2026/12/" + testName
	if err := os.Symlink(filepath.Join(string(g), real), filepath.Join(string(g), link)); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, g, "add", "-A")
	runTestGit(t, g, "commit", "-qm", "symlinked legacy folder")

	result, err := MigrateLegacy(fabRoot)
	if err != nil || result.Deleted != 0 {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(string(g), real, "plan.md")); err != nil {
		t.Fatalf("symlink target altered: %v", err)
	}
}

func TestMigrateLegacyKeepsFileEditedDuringMigration(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	// Simulate an edit landing between the index write and the worktree update.
	hook := filepath.Join(string(g), ".git", "hooks", "post-index-change")
	writeTestFile(t, hook, "#!/bin/sh\nprintf 'edited mid-run\\n' > '"+filepath.Join(string(g), path, "plan.md")+"'\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := MigrateLegacy(fabRoot)
	if err != nil || result.Deleted != 1 || len(result.Skipped) != 1 || !strings.Contains(result.Skipped[0].Reason, "changed during migration") {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	if got, err := os.ReadFile(filepath.Join(string(g), path, "plan.md")); err != nil || string(got) != "edited mid-run\n" {
		t.Fatalf("mid-run edit lost: %q, %v", got, err)
	}
}

func TestMigrateLegacySkipsFolderWithSubmodule(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	oid := runTestGit(t, g, "rev-parse", "HEAD")
	runTestGit(t, g, "update-index", "--add", "--cacheinfo", "160000,"+oid+","+path+"/vendored")
	runTestGit(t, g, "commit", "-qm", "gitlink")
	before := runTestGit(t, g, "ls-files", "--stage")

	result, err := MigrateLegacy(fabRoot)
	if err != nil || result.Deleted != 0 || len(result.Skipped) != 1 || !strings.Contains(result.Skipped[0].Reason, "submodule") {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	if after := runTestGit(t, g, "ls-files", "--stage"); after != before {
		t.Fatalf("index changed:\n%s\n%s", before, after)
	}
}

func TestMigrateLegacyRefusesWhenWorkingRecordDiffers(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	interruptAfterIndexWrite(t, g, fabRoot, path)
	if err := os.RemoveAll(filepath.Join(string(g), path)); err != nil {
		t.Fatal(err)
	}
	// Same name, different path in the working ledger.
	staged := runTestGit(t, g, "show", ":"+ledgerPath)
	writeTestFile(t, ledgerFile(fabRoot), strings.Replace(staged, "/2026/12/", "/", 1)+"\n")
	before := runTestGit(t, g, "show", ":"+ledgerPath)

	if _, err := MigrateLegacy(fabRoot); !errors.Is(err, ErrArchiveGuard) {
		t.Fatalf("expected a refusal: %v", err)
	}
	if after := runTestGit(t, g, "show", ":"+ledgerPath); after != before {
		t.Fatalf("staged record replaced: %q", after)
	}
}
