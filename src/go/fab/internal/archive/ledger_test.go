package archive

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLedgerAppendFindRemove(t *testing.T) {
	fabRoot := filepath.Join(t.TempDir(), "fab")
	if err := os.MkdirAll(filepath.Join(fabRoot, "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if records, err := ReadLedger(fabRoot); len(records) != 0 || err != nil {
		t.Fatalf("missing ledger: %v, %v", records, err)
	}

	first := Record{ID: "ab12", Name: "261204-ab12-foo", Title: "Title", Path: "fab/changes/261204-ab12-foo"}
	for _, record := range []Record{first, {ID: "cd34", Name: "261204-cd34-foo"}, {ID: "ef56", Name: "261204-ef56-bar"}} {
		if appended, err := AppendRecord(fabRoot, record); !appended || err != nil {
			t.Fatalf("append %s: %t, %v", record.Name, appended, err)
		}
	}
	if appended, err := AppendRecord(fabRoot, first); appended || err != nil {
		t.Fatalf("append duplicate: %t, %v", appended, err)
	}
	data, err := os.ReadFile(ledgerFile(fabRoot))
	if err != nil {
		t.Fatal(err)
	}
	wantFirst := `{"id":"ab12","name":"261204-ab12-foo","title":"Title","summary":"","prs":[],"path":"fab/changes/261204-ab12-foo"}`
	lines := strings.SplitAfter(string(data), "\n")
	if len(lines) != 4 || lines[0] != wantFirst+"\n" {
		t.Fatalf("unexpected ledger: %s", data)
	}
	// Preserve whitespace, blank lines, and a large line on either side of a removal.
	last := "  " + strings.TrimSpace(lines[2]) + strings.Repeat(" ", 70_000)
	if err := os.WriteFile(ledgerFile(fabRoot), []byte(lines[0]+"\r\n"+lines[1]+last), 0o644); err != nil {
		t.Fatal(err)
	}
	records, err := ReadLedger(fabRoot)
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string][]string{"AB12": {first.Name}, "FOO": {first.Name, "261204-cd34-foo"}, "261204-EF56-bar": {"261204-ef56-bar"}} {
		var got []string
		for _, r := range FindRecords(records, query) {
			got = append(got, r.Name)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("find %q = %v, want %v", query, got, want)
		}
	}
	if removed, err := RemoveRecord(fabRoot, "261204-cd34-foo"); !removed || err != nil {
		t.Fatalf("remove: %t, %v", removed, err)
	}
	got, err := os.ReadFile(ledgerFile(fabRoot))
	if err != nil || string(got) != lines[0]+"\r\n"+last {
		t.Fatalf("removal did not preserve remaining bytes: %v", err)
	}
}

func TestMalformedLedgerReportsLine(t *testing.T) {
	fabRoot := filepath.Join(t.TempDir(), "fab")
	if err := os.MkdirAll(filepath.Join(fabRoot, "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte("\n{\"name\":\"good\"}\nthis is invalid\n")
	if err := os.WriteFile(ledgerFile(fabRoot), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLedger(fabRoot); err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("read error: %v", err)
	}
	if _, err := RemoveRecord(fabRoot, "good"); err == nil {
		t.Fatal("removal accepted a malformed ledger")
	}
	got, err := os.ReadFile(ledgerFile(fabRoot))
	if err != nil || string(got) != string(data) {
		t.Fatalf("malformed ledger was modified: %q, %v", got, err)
	}
}

func TestLedgerKeepsHTMLCharactersReadable(t *testing.T) {
	fabRoot := filepath.Join(t.TempDir(), "fab")
	if err := os.MkdirAll(filepath.Join(fabRoot, "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	record := Record{ID: "ab12", Name: "261204-ab12-first-change", Title: "Use <angle> & ampersand", Path: "fab/changes/261204-ab12-first-change"}
	if _, err := AppendRecord(fabRoot, record); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ledgerFile(fabRoot))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"id":"ab12","name":"261204-ab12-first-change","title":"Use <angle> & ampersand","summary":"","prs":[],"path":"fab/changes/261204-ab12-first-change"}` + "\n"
	if string(data) != want {
		t.Fatalf("ledger line:\n got %s\nwant %s", data, want)
	}
	records, err := ReadLedger(fabRoot)
	if err != nil || len(records) != 1 || records[0].Title != record.Title {
		t.Fatalf("round trip: %+v, %v", records, err)
	}
}
