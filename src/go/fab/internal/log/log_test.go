package log

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// setupLogFixture creates a minimal fab/ structure with a change directory.
// Returns (fabRoot, changeFolder).
func setupLogFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	fabRoot := filepath.Join(dir, "fab")
	folder := "260310-abcd-my-change"
	changeDir := filepath.Join(fabRoot, "changes", folder)
	os.MkdirAll(changeDir, 0755)

	// Create .fab-status.yaml symlink so resolve works
	symlinkPath := filepath.Join(dir, ".fab-status.yaml")
	os.Symlink("fab/changes/"+folder+"/.status.yaml", symlinkPath)

	return fabRoot, folder
}

// readLastLine reads the last non-empty line from a file.
func readLastLine(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return lines[len(lines)-1]
}

// parseJSON parses a JSON string into a map.
func parseJSON(t *testing.T, s string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("failed to parse JSON %q: %v", s, err)
	}
	return m
}

func TestCommand(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)

	err := Command(fabRoot, "fab-continue", folder, "")
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	historyFile := filepath.Join(fabRoot, "changes", folder, ".history.jsonl")
	line := readLastLine(t, historyFile)
	m := parseJSON(t, line)

	if m["event"] != "command" {
		t.Errorf("event = %v, want command", m["event"])
	}
	if m["cmd"] != "fab-continue" {
		t.Errorf("cmd = %v, want fab-continue", m["cmd"])
	}
	if _, ok := m["ts"]; !ok {
		t.Error("missing ts field")
	}
}

func TestCommand_OptionalFieldsOmitted(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)

	err := Command(fabRoot, "fab-status", folder, "")
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	historyFile := filepath.Join(fabRoot, "changes", folder, ".history.jsonl")
	line := readLastLine(t, historyFile)
	m := parseJSON(t, line)

	if _, ok := m["args"]; ok {
		t.Error("args field should be omitted when empty")
	}
}

func TestCommand_WithArgs(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)

	err := Command(fabRoot, "fab-new", folder, "--slug test-change")
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	historyFile := filepath.Join(fabRoot, "changes", folder, ".history.jsonl")
	line := readLastLine(t, historyFile)
	m := parseJSON(t, line)

	if m["args"] != "--slug test-change" {
		t.Errorf("args = %v, want '--slug test-change'", m["args"])
	}
}

func TestTransition(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)

	err := Transition(fabRoot, folder, "apply", "finish", "", "", "fab-ff")
	if err != nil {
		t.Fatalf("Transition failed: %v", err)
	}

	historyFile := filepath.Join(fabRoot, "changes", folder, ".history.jsonl")
	line := readLastLine(t, historyFile)
	m := parseJSON(t, line)

	if m["event"] != "stage-transition" {
		t.Errorf("event = %v, want stage-transition", m["event"])
	}
	if m["stage"] != "apply" {
		t.Errorf("stage = %v, want apply", m["stage"])
	}
	if m["action"] != "finish" {
		t.Errorf("action = %v, want finish", m["action"])
	}
	if m["driver"] != "fab-ff" {
		t.Errorf("driver = %v, want fab-ff", m["driver"])
	}
	// from and reason should be omitted (empty strings)
	if _, ok := m["from"]; ok {
		t.Error("from field should be omitted when empty")
	}
	if _, ok := m["reason"]; ok {
		t.Error("reason field should be omitted when empty")
	}
}

func TestTransitionExit(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)
	history := filepath.Join(fabRoot, "changes", folder, historyName)
	at := time.Date(2026, time.December, 4, 19, 5, 55, 0, time.UTC)

	for _, tc := range []struct {
		name     string
		driver   string
		duration *int
		want     string
	}{
		{
			name:     "known duration and driver",
			driver:   "fab-fff",
			duration: new(324),
			want:     `{"action":"exit","driver":"fab-fff","duration_s":324,"event":"stage-transition","stage":"review","state":"failed","ts":"2026-12-04T19:05:55Z"}`,
		},
		{
			name:     "zero duration",
			duration: new(0),
			want:     `{"action":"exit","duration_s":0,"event":"stage-transition","stage":"review","state":"failed","ts":"2026-12-04T19:05:55Z"}`,
		},
		{
			name: "unknown duration",
			want: `{"action":"exit","event":"stage-transition","stage":"review","state":"failed","ts":"2026-12-04T19:05:55Z"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := TransitionExit(fabRoot, folder, "review", "failed", tc.driver, tc.duration, at); err != nil {
				t.Fatal(err)
			}
			if got := readLastLine(t, history); got != tc.want {
				t.Errorf("exit history = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestTask(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)
	history := filepath.Join(fabRoot, "changes", folder, historyName)

	for _, tc := range []struct{ change, id, action string }{
		{folder, "T12", "done"},
		{folder, "t003", "done"},
		{folder, "T003\n", "done"},
		{folder, "T003", "start"},
		{"zzzz", "T003", "done"},
		{"", "T003", "done"},
	} {
		if err := Task(fabRoot, tc.change, tc.id, tc.action); err == nil {
			t.Errorf("Task(%q, %q, %q) accepted invalid input", tc.change, tc.id, tc.action)
		}
	}
	if _, err := os.Stat(history); !os.IsNotExist(err) {
		t.Fatalf("history should be absent after invalid input, stat error = %v", err)
	}

	for _, id := range []string{"T003", "T1000", "T003"} {
		if err := Task(fabRoot, "abcd", id, "done"); err != nil {
			t.Fatal(err)
		}
		entry := parseJSON(t, readLastLine(t, history))
		ts, _ := entry["ts"].(string)
		if _, err := time.Parse(time.RFC3339, ts); err != nil {
			t.Errorf("invalid task timestamp %q: %v", ts, err)
		}
		if len(entry) != 4 || entry["event"] != "task" || entry["task"] != id || entry["action"] != "done" {
			t.Errorf("unexpected task history entry: %v", entry)
		}
	}
	data, err := os.ReadFile(history)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(data), "\n"); got != 3 {
		t.Errorf("history contains %d entries, want 3", got)
	}
}

func TestReview(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)

	err := Review(fabRoot, folder, "passed", "")
	if err != nil {
		t.Fatalf("Review failed: %v", err)
	}

	historyFile := filepath.Join(fabRoot, "changes", folder, ".history.jsonl")
	line := readLastLine(t, historyFile)
	m := parseJSON(t, line)

	if m["event"] != "review" {
		t.Errorf("event = %v, want review", m["event"])
	}
	if m["result"] != "passed" {
		t.Errorf("result = %v, want passed", m["result"])
	}
	if _, ok := m["rework"]; ok {
		t.Error("rework field should be omitted when empty")
	}
}

func TestConfidenceLog(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)

	err := ConfidenceLog(filepath.Join(fabRoot, "changes", folder), 4.2, "+0.3", "intake")
	if err != nil {
		t.Fatalf("ConfidenceLog failed: %v", err)
	}

	historyFile := filepath.Join(fabRoot, "changes", folder, ".history.jsonl")
	line := readLastLine(t, historyFile)
	m := parseJSON(t, line)

	if m["event"] != "confidence" {
		t.Errorf("event = %v, want confidence", m["event"])
	}
	if m["score"] != 4.2 {
		t.Errorf("score = %v, want 4.2", m["score"])
	}
	if m["delta"] != "+0.3" {
		t.Errorf("delta = %v, want +0.3", m["delta"])
	}
	if m["trigger"] != "intake" {
		t.Errorf("trigger = %v, want intake", m["trigger"])
	}
}

func TestAppendOnly(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)

	// Write two events
	Command(fabRoot, "fab-status", folder, "")
	Command(fabRoot, "fab-continue", folder, "")

	historyFile := filepath.Join(fabRoot, "changes", folder, ".history.jsonl")
	data, err := os.ReadFile(historyFile)
	if err != nil {
		t.Fatalf("failed to read history: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Errorf("expected 2 lines, got %d", len(lines))
	}

	// Verify first entry preserved
	m1 := parseJSON(t, lines[0])
	if m1["cmd"] != "fab-status" {
		t.Errorf("first entry cmd = %v, want fab-status", m1["cmd"])
	}

	m2 := parseJSON(t, lines[1])
	if m2["cmd"] != "fab-continue" {
		t.Errorf("second entry cmd = %v, want fab-continue", m2["cmd"])
	}
}

func TestTimestampFormat(t *testing.T) {
	fabRoot, folder := setupLogFixture(t)

	Command(fabRoot, "fab-status", folder, "")

	historyFile := filepath.Join(fabRoot, "changes", folder, ".history.jsonl")
	line := readLastLine(t, historyFile)
	m := parseJSON(t, line)

	ts, ok := m["ts"].(string)
	if !ok {
		t.Fatal("ts is not a string")
	}
	// RFC3339 contains a T separator and timezone offset
	if !strings.Contains(ts, "T") {
		t.Errorf("timestamp %q does not look like ISO 8601", ts)
	}
}

func TestDispatchHistoryShape(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, historyName)
	run := DispatchRun{Stage: "apply", Rung: "pane", Kind: "fresh", Cli: "codex", Model: "gpt-6.2-sol", Effort: "xhigh"}
	var published string
	token, err := DispatchStart(dir, run, func(token string) error {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("start must follow token publication: %v", err)
		}
		published = token
		return nil
	})
	if _, hexErr := hex.DecodeString(token); err != nil || hexErr != nil || len(token) != 8 || token != strings.ToLower(token) || token != published {
		t.Fatalf("DispatchStart token = %q, published %q, error = %v", token, published, err)
	}
	start := parseJSON(t, readLastLine(t, path))
	startTS, err := time.Parse(time.RFC3339, start["ts"].(string))
	if err != nil || startTS.Location() != time.UTC {
		t.Fatalf("start timestamp = %v (%v), want RFC3339 UTC", startTS, err)
	}
	want := map[string]interface{}{
		"event": "dispatch", "ts": start["ts"], "action": "start", "stage": "apply", "rung": "pane", "kind": "fresh", "run": token,
		"cli": "codex", "model": "gpt-6.2-sol", "effort": "xhigh",
	}
	if !reflect.DeepEqual(start, want) {
		t.Fatalf("start = %v, want %v", start, want)
	}
	endTS := startTS.Add(1769 * time.Second)
	observer := DispatchRun{Stage: run.Stage, Rung: run.Rung, Kind: "restart", Effort: "low"}
	if appended, err := DispatchEnd(dir, observer, token, "done", endTS); err != nil || !appended {
		t.Fatalf("DispatchEnd = %t, %v", appended, err)
	}
	want["ts"], want["action"], want["state"], want["duration_s"] = endTS.Format(time.RFC3339), "end", "done", float64(1769)
	if end := parseJSON(t, readLastLine(t, path)); !reflect.DeepEqual(end, want) {
		t.Fatalf("end = %v, want %v", end, want)
	}
	startTestRun(t, dir, DispatchRun{Stage: "review", Rung: "native", Kind: "fresh"})
	withoutProfile := parseJSON(t, readLastLine(t, path))
	for _, field := range []string{"cli", "model", "effort"} {
		if _, ok := withoutProfile[field]; ok {
			t.Errorf("start reports empty %s", field)
		}
	}
}

func TestDispatchEndCorrelatesAcrossStagesAndObservers(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	apply := DispatchRun{Stage: "apply", Rung: "pane", Kind: "continuation"}
	review := DispatchRun{Stage: "review", Rung: "native", Kind: "fresh"}
	if appended, err := DispatchEnd(dir, review, "", "done", now); err != nil || appended {
		t.Fatalf("end against missing history = %t, %v", appended, err)
	}
	applyToken := startTestRun(t, dir, apply)
	startTestRun(t, dir, review)
	path := filepath.Join(dir, historyName)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.WriteString(strings.Repeat("invalid", 10000))
	f.Close()
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	ready := make(chan struct{})
	ends := make(chan bool, 2)
	for range 2 {
		go func() {
			<-ready
			launch := apply
			launch.Kind = "fresh"
			appended, err := DispatchEnd(dir, launch, applyToken, "done", now.Add(-time.Hour))
			if err != nil {
				t.Errorf("DispatchEnd: %v", err)
			}
			ends <- appended
		}()
	}
	close(ready)
	if first, second := <-ends, <-ends; first == second {
		t.Fatalf("expected exactly one successful append, got %t and %t", first, second)
	}
	if end := parseJSON(t, readLastLine(t, path)); end["stage"] != "apply" || end["kind"] != "continuation" || end["duration_s"] != float64(0) {
		t.Errorf("wrong correlated or clamped end: %v", end)
	}
	if appended, err := DispatchEnd(dir, review, "", "failed", now); err != nil || !appended {
		t.Fatalf("interleaved review end = %t, %v", appended, err)
	}
	if appended, err := DispatchEnd(dir, DispatchRun{Stage: "hydrate", Rung: "native"}, "", "done", now); err != nil || appended {
		t.Fatalf("end without a start = %t, %v", appended, err)
	}
}

func TestDispatchEndKeepsCLIAndNativeRunsSeparate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, historyName)
	headless := DispatchRun{Stage: "review", Rung: "headless", Kind: "fresh"}
	native := DispatchRun{Stage: "review", Rung: "native", Kind: "fresh"}
	headlessToken := startTestRun(t, dir, headless)
	if appended, err := DispatchEnd(dir, headless, headlessToken, "done", time.Now()); err != nil || !appended {
		t.Fatalf("headless end = %t, %v", appended, err)
	}
	nativeToken := startTestRun(t, dir, native)
	for _, token := range []string{"", headlessToken, nativeToken} {
		if appended, err := DispatchEnd(dir, headless, token, "done", time.Now()); err != nil || appended {
			t.Fatalf("stale CLI end with %q = %t, %v", token, appended, err)
		}
	}
	newHeadlessToken := startTestRun(t, dir, headless)
	if appended, err := DispatchEnd(dir, native, "", "done", time.Now()); err != nil || !appended {
		t.Fatalf("native end = %t, %v", appended, err)
	}
	if end := parseJSON(t, readLastLine(t, path)); end["run"] != nativeToken {
		t.Fatalf("wrong native end: %v", end)
	}
	if appended, err := DispatchEnd(dir, headless, newHeadlessToken, "done", time.Now()); err != nil || !appended {
		t.Fatalf("new headless end = %t, %v", appended, err)
	}
}

func TestDispatchEndNativeRetryLeavesEarlierStartOpen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, historyName)
	first := DispatchRun{Stage: "apply", Rung: "native", Kind: "fresh", Model: "older-model"}
	second := DispatchRun{Stage: "apply", Rung: "native", Kind: "continuation", Cli: "claude", Model: "current-model", Effort: "high"}
	startTestRun(t, dir, first)
	token := startTestRun(t, dir, second)
	observer := DispatchRun{Stage: "apply", Rung: "native"}
	if appended, err := DispatchEnd(dir, observer, "", "done", time.Now()); err != nil || !appended {
		t.Fatalf("native end = %t, %v", appended, err)
	}
	endLine := readLastLine(t, path)
	end := parseJSON(t, endLine)
	if end["run"] != token || end["rung"] != second.Rung || end["kind"] != second.Kind ||
		end["cli"] != second.Cli || end["model"] != second.Model || end["effort"] != second.Effort {
		t.Fatalf("end did not preserve the latest start's profile: %v", end)
	}
	if appended, err := DispatchEnd(dir, observer, "", "done", time.Now()); err != nil || appended {
		t.Fatalf("retried native end = %t, %v", appended, err)
	}
	if got := readLastLine(t, path); got != endLine {
		t.Errorf("retry appended an event: %s", got)
	}
}

func startTestRun(t *testing.T, dir string, run DispatchRun) string {
	t.Helper()
	token, err := DispatchStart(dir, run, nil)
	if err != nil {
		t.Fatal(err)
	}
	return token
}
