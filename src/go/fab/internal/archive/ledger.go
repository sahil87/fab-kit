package archive

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/atomicfile"
)

const ledgerPath = "fab/changes/archive.jsonl"

type Record struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	PRs     []string `json:"prs"`
	Path    string   `json:"path"`
}

type ledgerLine struct {
	raw    []byte
	record Record
}

func ledgerFile(fabRoot string) string {
	return filepath.Join(fabRoot, "changes", "archive.jsonl")
}

// ReadLedger returns records in file order. A missing ledger is empty.
func ReadLedger(fabRoot string) ([]Record, error) {
	_, lines, err := readLedger(fabRoot)
	return recordsOf(lines), err
}

// parseLedger validates ledger bytes from any source (e.g. the staged blob).
func parseLedger(data []byte, source string) ([]Record, error) {
	lines, err := parseLedgerLines(data, source)
	return recordsOf(lines), err
}

func recordsOf(lines []ledgerLine) []Record {
	var records []Record
	for _, line := range lines {
		if line.record.Name != "" {
			records = append(records, line.record)
		}
	}
	return records
}

func readLedger(fabRoot string) ([]byte, []ledgerLine, error) {
	file := ledgerFile(fabRoot)
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read archive ledger: %w", err)
	}
	lines, err := parseLedgerLines(data, file)
	return data, lines, err
}

func parseLedgerLines(data []byte, file string) ([]ledgerLine, error) {
	var lines []ledgerLine
	for i, raw := range bytes.SplitAfter(data, []byte("\n")) {
		line := ledgerLine{raw: raw}
		if len(bytes.TrimSpace(raw)) != 0 {
			if err := json.Unmarshal(raw, &line.record); err != nil {
				return nil, fmt.Errorf("%s line %d: %w", file, i+1, err)
			}
			if !validRecordName(line.record.Name) {
				return nil, fmt.Errorf("%s line %d: invalid record name %q", file, i+1, line.record.Name)
			}
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// FindRecords gives exact IDs and full names precedence over partial names.
func FindRecords(records []Record, query string) []Record {
	query = strings.ToLower(query)
	var ids, names, partials []Record
	for _, r := range records {
		name := strings.ToLower(r.Name)
		switch {
		case len(query) == 4 && strings.EqualFold(r.ID, query):
			ids = append(ids, r)
		case name == query:
			names = append(names, r)
		case query != "" && strings.Contains(name, query):
			partials = append(partials, r)
		}
	}
	if len(ids) != 0 {
		return ids
	}
	if len(names) != 0 {
		return names
	}
	return partials
}

// AppendRecord adds a new record unless its name is already present.
func AppendRecord(fabRoot string, record Record) (bool, error) {
	count, err := appendRecords(fabRoot, []Record{record})
	return count != 0, err
}

func appendRecords(fabRoot string, records []Record) (int, error) {
	data, lines, err := readLedger(fabRoot)
	if err != nil {
		return 0, err
	}
	data, count, err := appendedLedger(data, lines, records)
	if err != nil || count == 0 {
		return 0, err
	}
	if err := writeLedger(fabRoot, data); err != nil {
		return 0, err
	}
	return count, nil
}

// appendedLedger returns data with each new record appended once, without
// re-encoding existing lines.
func appendedLedger(data []byte, lines []ledgerLine, records []Record) ([]byte, int, error) {
	data = slices.Clone(data)
	names := make(map[string]bool, len(lines))
	for _, line := range lines {
		names[line.record.Name] = true
	}

	count := 0
	for _, record := range records {
		if !validRecordName(record.Name) {
			return nil, 0, fmt.Errorf("invalid archive record name %q", record.Name)
		}
		if names[record.Name] {
			continue
		}
		if record.PRs == nil {
			record.PRs = []string{}
		}
		encoded, err := encodeRecord(record)
		if err != nil {
			return nil, 0, err
		}
		if len(data) != 0 && data[len(data)-1] != '\n' {
			data = append(data, '\n')
		}
		data = append(data, encoded...)
		names[record.Name] = true
		count++
	}
	return data, count, nil
}

// encodeRecord renders one compact, newline-terminated ledger line. HTML
// escaping is off so titles keep a literal <, > and & instead of <,
// > and &; people read the ledger as well as fab.
func encodeRecord(record Record) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(record); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RemoveRecord removes the named record without re-encoding any other line.
func RemoveRecord(fabRoot, name string) (bool, error) {
	data, lines, err := readLedger(fabRoot)
	if err != nil {
		return false, err
	}
	kept := make([]byte, 0, len(data))
	for _, line := range lines {
		if line.record.Name != name || name == "" {
			kept = append(kept, line.raw...)
		}
	}
	if len(kept) == len(data) {
		return false, nil
	}
	return true, writeLedger(fabRoot, kept)
}

func writeLedger(fabRoot string, data []byte) error {
	if err := atomicfile.WriteFile(ledgerFile(fabRoot), data, 0o644); err != nil {
		return fmt.Errorf("write archive ledger: %w", err)
	}
	return nil
}

func validRecordName(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, "/\\")
}
