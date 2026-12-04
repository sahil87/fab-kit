package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// execLogCommand runs `fab log command <args...>` via the cobra command and
// returns (execute error, stderr).
func execLogCommand(t *testing.T, args ...string) (error, string) {
	t.Helper()
	cmd := logCommandCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	return cmd.Execute(), errOut.String()
}

// TestLogCommand_NoFabRootExitsZeroWithWarning: `fab log command` owns its
// best-effort contract (F28) — outside a fab repo it warns on stderr and
// still exits 0, so an unguarded skill call can never STOP a pipeline.
func TestLogCommand_NoFabRootExitsZeroWithWarning(t *testing.T) {
	chdirTestEnv(t, t.TempDir(), map[string]string{})

	err, stderr := execLogCommand(t, "fab-test")
	if err != nil {
		t.Fatalf("log command must exit 0 without a fab root, got: %v", err)
	}
	if !strings.Contains(stderr, "Warning: fab log command:") {
		t.Errorf("expected stderr warning, got: %q", stderr)
	}
}

// TestLogCommand_BadExplicitChangeExitsZeroWithWarning: an explicit change
// arg that fails to resolve (previously exit 1) is now warn-and-exit-0.
func TestLogCommand_BadExplicitChangeExitsZeroWithWarning(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "fab", "changes"), 0o755)
	chdirTestEnv(t, root, map[string]string{})

	err, stderr := execLogCommand(t, "fab-test", "zzzz-no-such-change")
	if err != nil {
		t.Fatalf("log command must exit 0 on a bad change arg, got: %v", err)
	}
	if !strings.Contains(stderr, "Warning: fab log command:") {
		t.Errorf("expected stderr warning, got: %q", stderr)
	}
}

// TestLogCommand_SuccessAppendsEntry: the happy path still appends to
// .history.jsonl with no warning.
func TestLogCommand_SuccessAppendsEntry(t *testing.T) {
	root := t.TempDir()
	changeDir := filepath.Join(root, "fab", "changes", "260401-ab12-add-feature")
	os.MkdirAll(changeDir, 0o755)
	chdirTestEnv(t, root, map[string]string{})

	err, stderr := execLogCommand(t, "fab-test", "ab12")
	if err != nil {
		t.Fatalf("log command failed: %v", err)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}

	data, readErr := os.ReadFile(filepath.Join(changeDir, ".history.jsonl"))
	if readErr != nil {
		t.Fatalf("history file not written: %v", readErr)
	}
	if !strings.Contains(string(data), `"cmd":"fab-test"`) {
		t.Errorf("history entry missing, got: %s", data)
	}
}

// TestLogCommand_UnwritableHistoryExitsZeroWithWarning: an unwritable
// .history.jsonl (previously exit 1) warns and exits 0.
func TestLogCommand_UnwritableHistoryExitsZeroWithWarning(t *testing.T) {
	root := t.TempDir()
	changeDir := filepath.Join(root, "fab", "changes", "260401-ab12-add-feature")
	os.MkdirAll(changeDir, 0o755)
	// Make the history path unopenable by creating it as a directory.
	os.MkdirAll(filepath.Join(changeDir, ".history.jsonl"), 0o755)
	chdirTestEnv(t, root, map[string]string{})

	err, stderr := execLogCommand(t, "fab-test", "ab12")
	if err != nil {
		t.Fatalf("log command must exit 0 on unwritable history, got: %v", err)
	}
	if !strings.Contains(stderr, "Warning: fab log command:") {
		t.Errorf("expected stderr warning, got: %q", stderr)
	}
}

func TestLogDispatch(t *testing.T) {
	root := t.TempDir()
	changeDir := filepath.Join(root, "fab", "changes", "260401-ab12-add-feature")
	if err := os.MkdirAll(changeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	chdirTestEnv(t, root, nil)
	path := filepath.Join(changeDir, ".history.jsonl")
	for _, tc := range []struct {
		name    string
		args    []string
		warning string
	}{
		{name: "start defaults to native and fresh", args: []string{"ab12", "review", "start", "--model", "claude-opus-5-5", "--effort", "high"}},
		{name: "invalid rung on end", args: []string{"ab12", "review", "end", "--state", "done", "--rung", "headless"}, warning: `invalid --rung "headless"`},
		{name: "CLI-only state on native end", args: []string{"ab12", "review", "end", "--state", "killed"}, warning: "requires --state done or failed"},
		{name: "end ignores profile flags", args: []string{"ab12", "review", "end", "--state", "done", "--kind", "ignored", "--cli", "ignored", "--effort", "ignored"}},
		{name: "duplicate", args: []string{"ab12", "review", "end", "--state", "done"}, warning: "no open dispatch start"},
		{name: "bad change", args: []string{"zzzz", "review", "start"}, warning: "zzzz"},
		{name: "bad stage", args: []string{"ab12", "reveiw", "start"}, warning: `unknown stage "reveiw"`},
		{name: "bad action", args: []string{"ab12", "review", "finish"}, warning: "invalid action"},
		{name: "bad start kind", args: []string{"ab12", "review", "start", "--kind", "restart"}, warning: "invalid --kind"},
		{name: "invalid rung on start", args: []string{"ab12", "review", "start", "--rung", "pane"}, warning: `invalid --rung "pane"`},
		{name: "missing state", args: []string{"ab12", "review", "end"}, warning: "--state"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := logCmd()
			var out, errOut bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)
			cmd.SetArgs(append([]string{"dispatch"}, tc.args...))
			if err := cmd.Execute(); err != nil || out.Len() != 0 {
				t.Fatalf("log dispatch = %q, %v", out.String(), err)
			}
			stderr := errOut.String()
			if tc.warning == "" {
				if stderr != "" {
					t.Fatalf("unexpected warning: %q", stderr)
				}
			} else if !strings.HasPrefix(stderr, "Warning: fab log dispatch:") || !strings.Contains(stderr, tc.warning) || strings.Count(stderr, "\n") != 1 {
				t.Fatalf("stderr = %q, want one warning containing %q", stderr, tc.warning)
			}
		})
	}
	events := readDispatchEvents(t, path)
	if len(events) != 2 || events[0]["action"] != "start" || events[1]["action"] != "end" || events[1]["state"] != "done" {
		t.Fatalf("want one start/end pair, got %v", events)
	}
	for _, event := range events {
		if event["rung"] != "native" || event["kind"] != "fresh" || event["model"] != "claude-opus-5-5" || event["effort"] != "high" || event["cli"] != nil {
			t.Errorf("unexpected native run profile: %v", event)
		}
	}
}

func readDispatchEvents(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var events []map[string]any
	for line := range bytes.Lines(data) {
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid history entry %q: %v", line, err)
		}
		if event["event"] == "dispatch" {
			events = append(events, event)
		}
	}
	return events
}
