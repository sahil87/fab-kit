package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// findSpec walks up from the test's working directory to docs/specs/<name>.
func findSpec(t *testing.T, name string) (string, bool) {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		candidate := filepath.Join(dir, "docs", "specs", name)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// TestStageRoleTableMatchesSpec is the drift guard between the Go stage → gig-role
// map (gigStageRoles) and the `| stage | gig role |` table that
// docs/specs/stage-models.md mirrors under "The fixed stage → gig role map".
func TestStageRoleTableMatchesSpec(t *testing.T) {
	path, ok := findSpec(t, "stage-models.md")
	if !ok {
		t.Skip("docs/specs/stage-models.md not found (not running inside the fab-kit repo)")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")

	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "#") && strings.Contains(line, "The fixed stage → gig role map") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		t.Fatal("stage-models.md has no heading 'The fixed stage → gig role map'")
	}

	got := map[string]string{}
	inTable := false
	for _, line := range lines[start:] {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			break
		}
		if !strings.HasPrefix(trimmed, "|") {
			if inTable {
				break
			}
			continue
		}
		cells := strings.Split(strings.Trim(trimmed, "|"), "|")
		if len(cells) != 2 {
			t.Fatalf("table row %q must have two columns", trimmed)
		}
		stage, role := strings.TrimSpace(cells[0]), strings.TrimSpace(cells[1])
		if !inTable {
			inTable = true
			if stage != "stage" || role != "gig role" {
				t.Fatalf("table header = %q | %q, want `stage | gig role`", stage, role)
			}
			continue
		}
		if strings.Trim(stage, "-") == "" {
			continue // separator row
		}
		got[stage] = role
	}

	if len(got) != len(gigStageRoles) {
		t.Errorf("spec table has %d rows, Go map has %d\nspec: %v\ngo:   %v", len(got), len(gigStageRoles), got, gigStageRoles)
	}
	for stage, role := range gigStageRoles {
		if got[stage] != role {
			t.Errorf("stage %q: spec says %q, Go map says %q", stage, got[stage], role)
		}
	}
}
