package archive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateLegacySkipsEveryCopyInNameCollision(t *testing.T) {
	cases := []struct {
		name   string
		before string
		copies []string
	}{
		{"two new copies", "", []string{legacyDir + "/" + testName, legacyDir + "/2026/12/" + testName}},
		{"recorded copy and another copy", legacyDir + "/" + testName, []string{legacyDir + "/" + testName, legacyDir + "/2026/12/" + testName}},
		{"recorded path missing", legacyDir + "/" + testName, []string{legacyDir + "/2026/12/" + testName}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			for _, path := range tc.copies {
				addTestChange(t, g, path, "")
			}
			var ledgerBefore string
			if tc.before != "" {
				_, err := AppendRecord(fabRoot, Record{ID: "ab12", Name: testName, Path: tc.before})
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(ledgerFile(fabRoot))
				if err != nil {
					t.Fatal(err)
				}
				ledgerBefore = string(data)
			}
			runTestGit(t, g, "add", "fab")
			runTestGit(t, g, "commit", "-qm", "legacy archive copies")

			result, err := MigrateLegacy(fabRoot)
			if err != nil || result.Appended != 0 || result.Deleted != 0 || len(result.Skipped) != len(tc.copies) {
				t.Fatalf("migration: %+v, %v", result, err)
			}
			for _, skip := range result.Skipped {
				if !strings.Contains(skip.Reason, "name collision") {
					t.Errorf("missing collision reason: %+v", skip)
				}
			}
			for _, path := range tc.copies {
				if _, err := os.Stat(filepath.Join(string(g), path, ".status.yaml")); err != nil {
					t.Errorf("copy removed: %v", err)
				}
			}
			if ledgerBefore == "" {
				requireMissing(t, ledgerFile(fabRoot))
			} else if got, err := os.ReadFile(ledgerFile(fabRoot)); err != nil || string(got) != ledgerBefore {
				t.Errorf("ledger changed: %q, %v", got, err)
			}
			if staged := runTestGit(t, g, "diff", "--cached", "--name-only"); staged != "" {
				t.Errorf("migration staged collision changes: %s", staged)
			}
		})
	}
}

func TestMigrateLegacyKeepsFoldersWhenLedgerStagingFails(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/" + testName
	addTestChange(t, g, path, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	writeTestFile(t, filepath.Join(string(g), ".git", "index.lock"), "")

	if _, err := MigrateLegacy(fabRoot); err == nil || !strings.Contains(err.Error(), "stage legacy archive migration") {
		t.Fatalf("expected ledger staging failure; got %v", err)
	}
	if _, err := os.Stat(filepath.Join(string(g), path, "plan.md")); err != nil {
		t.Fatalf("legacy change removed before ledger staging: %v", err)
	}
	if staged := runTestGit(t, g, "diff", "--cached", "--name-only", "--", path); staged != "" {
		t.Fatalf("migration staged deletes before ledger: %s", staged)
	}
	requireMissing(t, ledgerFile(fabRoot))
	if err := os.Remove(filepath.Join(string(g), ".git", "index.lock")); err != nil {
		t.Fatal(err)
	}
	if result, err := MigrateLegacy(fabRoot); err != nil || result.Appended != 1 || result.Deleted != 1 {
		t.Fatalf("migration retry: %+v, %v", result, err)
	}
}

func TestMigrateLegacyStagesLedgerEvenWithNoArchiveTree(t *testing.T) {
	for _, tracked := range []bool{false, true} {
		name := "unstaged"
		if tracked {
			name = "modified"
		}
		t.Run(name, func(t *testing.T) {
			g := initTestGit(t)
			fabRoot := filepath.Join(string(g), "fab")
			writeTestFile(t, filepath.Join(string(g), "README.md"), "project\n")
			writeTestFile(t, filepath.Join(fabRoot, "changes", ".gitkeep"), "")
			runTestGit(t, g, "add", ".")
			runTestGit(t, g, "commit", "-qm", "init")
			if tracked {
				if _, err := AppendRecord(fabRoot, Record{ID: "cd34", Name: "261204-cd34-earlier", Path: legacyDir + "/261204-cd34-earlier"}); err != nil {
					t.Fatal(err)
				}
				runTestGit(t, g, "add", ledgerPath)
				runTestGit(t, g, "commit", "-qm", "existing ledger")
			}
			if _, err := AppendRecord(fabRoot, Record{ID: "ab12", Name: testName, Path: legacyDir + "/" + testName}); err != nil {
				t.Fatal(err)
			}
			if result, err := MigrateLegacy(fabRoot); err != nil || !result.Absent {
				t.Fatalf("migration retry: %+v, %v", result, err)
			}
			if ledger := runTestGit(t, g, "show", ":"+ledgerPath); !strings.Contains(ledger, testName) {
				t.Errorf("ledger was not staged: %q", ledger)
			}
		})
	}
}

func TestMigrateLegacyPrunesEmptyBucketsBeforeMarkers(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	root := filepath.Join(string(g), legacyDir)
	addTestChange(t, g, legacyDir+"/2026/12/"+testName, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change")
	writeTestFile(t, filepath.Join(root, "index.md"), "# Legacy archive\n")
	writeTestFile(t, filepath.Join(root, ".gitkeep"), "")
	if err := os.MkdirAll(filepath.Join(root, "2025", "07"), 0o755); err != nil {
		t.Fatal(err)
	}
	if result, err := MigrateLegacy(fabRoot); err != nil || result.Deleted != 1 {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	requireMissing(t, root)
}

func TestMigrateLegacyKeepsCuratedTitlesUntilCollisionIsResolved(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	flat := legacyDir + "/" + testName
	nested := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, flat, "Intake title")
	addTestChange(t, g, nested, "Intake title")
	const curated = "Curated archive index title"
	index := legacyDir + "/index.md"
	keep := legacyDir + "/.gitkeep"
	writeTestFile(t, filepath.Join(string(g), index), "- **"+testName+"** — "+curated+"\n")
	writeTestFile(t, filepath.Join(string(g), keep), "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy collision")

	if result, err := MigrateLegacy(fabRoot); err != nil || result.Appended != 0 || result.Deleted != 0 || len(result.Skipped) != 2 {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	if staged := runTestGit(t, g, "diff", "--cached", "--name-only", "--", index, keep); staged != "" {
		t.Errorf("migration staged marker changes while copies remain: %q", staged)
	}
	if got, err := os.ReadFile(filepath.Join(string(g), index)); err != nil || !strings.Contains(string(got), curated) {
		t.Fatalf("migration discarded the curated title: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(string(g), keep)); err != nil {
		t.Fatalf("migration discarded the archive marker: %v", err)
	}

	if err := os.Rename(filepath.Join(string(g), flat), filepath.Join(string(g), "copy-set-aside")); err != nil {
		t.Fatal(err)
	}
	if result, err := MigrateLegacy(fabRoot); err != nil || result.Appended != 1 || result.Deleted != 1 || len(result.Skipped) != 0 {
		t.Fatalf("migration retry: %+v, %v", result, err)
	}
	records, err := ReadLedger(fabRoot)
	if err != nil || len(records) != 1 || records[0].Title != curated || records[0].Path != nested {
		t.Fatalf("retry did not use the curated title: %+v, %v", records, err)
	}
	requireMissing(t, filepath.Join(string(g), legacyDir))
}

func TestMigrateLegacyRemovesTrackedMarkersWithUnrelatedDirectory(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	path := legacyDir + "/2026/12/" + testName
	addTestChange(t, g, path, "")
	index, marker := legacyDir+"/index.md", legacyDir+"/.gitkeep"
	attachment := legacyDir + "/attachments/readme.txt"
	writeTestFile(t, filepath.Join(string(g), index), "# Legacy archive\n")
	writeTestFile(t, filepath.Join(string(g), marker), "")
	writeTestFile(t, filepath.Join(string(g), attachment), "unrelated content\n")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy change and attachment")

	result, err := MigrateLegacy(fabRoot)
	if err != nil || result.Appended != 1 || result.Deleted != 1 || len(result.Skipped) != 0 {
		t.Fatalf("migration: %+v, %v", result, err)
	}
	for _, path := range []string{index, marker} {
		requireMissing(t, filepath.Join(string(g), path))
		if got := runTestGit(t, g, "diff", "--cached", "--name-status", "--", path); got != "D\t"+path {
			t.Errorf("marker deletion was not staged: %q", got)
		}
	}
	if got, err := os.ReadFile(filepath.Join(string(g), attachment)); err != nil || string(got) != "unrelated content\n" {
		t.Fatalf("attachment changed: %q, %v", got, err)
	}
	if got := runTestGit(t, g, "diff", "HEAD", "--", attachment); got != "" {
		t.Errorf("attachment diff: %s", got)
	}
}

func TestMigrateLegacyIndexWriteIsAllOrNothing(t *testing.T) {
	g := initTestGit(t)
	fabRoot := filepath.Join(string(g), "fab")
	first := legacyDir + "/" + testName
	second := legacyDir + "/2026/12/261205-bb22-second-change"
	addTestChange(t, g, first, "")
	addTestChange(t, g, second, "")
	runTestGit(t, g, "add", "fab")
	runTestGit(t, g, "commit", "-qm", "legacy changes")
	before := runTestGit(t, g, "ls-files", "--stage")
	rejectGitOperation(t, "update-index", "--index-info")

	if _, err := MigrateLegacy(fabRoot); err == nil || !strings.Contains(err.Error(), "stage legacy archive migration") {
		t.Fatalf("expected the index write to fail: %v", err)
	}
	if after := runTestGit(t, g, "ls-files", "--stage"); after != before {
		t.Fatalf("index changed after a failed atomic write:\n%s\n%s", before, after)
	}
	requireMissing(t, ledgerFile(fabRoot))
	for _, path := range []string{first, second} {
		if _, err := os.Stat(filepath.Join(string(g), path, ".status.yaml")); err != nil {
			t.Errorf("folder altered: %v", err)
		}
	}
}
