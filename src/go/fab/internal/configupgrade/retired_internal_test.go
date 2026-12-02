package configupgrade

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
)

// deleteRetiredKeys and MoveSystemConfig are the engine behind F2's migration:
// `fab config upgrade` deletes the retired agent keys and moves the machine file.

const allRetired = `# project identity
project:
    name: demo

# commented example — not a live key
# clis:
#   codex: {}

# Which CLI plays session and workers
agent:
    session: codex
    profiles:
        review:
            cli: codex
# interior-looking comment that really leads the next key
agent_presets:
    mine:
        workers: codex
# CLI table
clis:
    codex:
        interactive_command: codex
providers:
    codex:
        interactive_command: codex
dispatch:
    mode: pane
`

func TestDeleteRetiredKeys_RemovesEveryKeyWithItsLeadingComments(t *testing.T) {
	out, report := deleteRetiredKeys(allRetired)

	for _, gone := range []string{
		"agent:", "agent_presets:", "clis:\n    codex", "providers:",
		"# Which CLI plays session and workers", "# interior-looking comment", "# CLI table",
		"interactive_command", "workers: codex",
	} {
		if strings.Contains(out, gone) {
			t.Errorf("%q must be deleted:\n%s", gone, out)
		}
	}
	for _, kept := range []string{
		"# project identity\nproject:\n    name: demo\n",
		"# commented example — not a live key\n# clis:\n#   codex: {}\n",
		"dispatch:\n    mode: pane\n",
	} {
		if !strings.Contains(out, kept) {
			t.Errorf("%q must be byte-preserved:\n%s", kept, out)
		}
	}
	if len(report) != 4 {
		t.Fatalf("report = %v, want one line per retired key", report)
	}
	for i, key := range []string{"agent", "agent_presets", "clis", "providers"} {
		if want := `removed retired key "` + key + `"`; !strings.HasPrefix(report[i], want) {
			t.Errorf("report[%d] = %q, want it to start with %q (file order)", i, report[i], want)
		}
	}
	if err := validateYAML(out); err != nil {
		t.Errorf("the result must still parse: %v\n%s", err, out)
	}
}

func TestDeleteRetiredKeys_IsIdempotent(t *testing.T) {
	once, _ := deleteRetiredKeys(allRetired)
	twice, report := deleteRetiredKeys(once)
	if once != twice {
		t.Errorf("a second pass changed bytes:\n%s\n---\n%s", once, twice)
	}
	if len(report) != 0 {
		t.Errorf("a second pass reports %v, want nothing", report)
	}
}

func TestDeleteRetiredKeys_NoKeysIsUnchanged(t *testing.T) {
	const clean = "# note\nproject:\n    name: demo\n\n# hooks\nstage_hooks:\n    apply:\n        pre: echo\n"
	out, report := deleteRetiredKeys(clean)
	if out != clean || len(report) != 0 {
		t.Errorf("a clean file changed: %q report %v", out, report)
	}
}

func TestDeleteRetiredKeys_OnlyLiveColumnZeroKeysCount(t *testing.T) {
	// A nested `agent:` under another key, and commented scaffold lines, are not
	// retired top-level keys.
	const src = "stage_hooks:\n    apply:\n        agent: not-top-level\n# agent:\n#   session: claude\n"
	out, report := deleteRetiredKeys(src)
	if out != src || len(report) != 0 {
		t.Errorf("only live top-level keys are retired: %q report %v", out, report)
	}
}

func TestDeleteRetiredKeys_BlockWithInteriorCommentIsRemovedWhole(t *testing.T) {
	const src = "agent:\n    session: codex\n# interior column-0 comment\n    workers: codex\nproject:\n    name: x\n"
	out, report := deleteRetiredKeys(src)
	if out != "project:\n    name: x\n" {
		t.Errorf("the whole block, interior comment included, must go (no orphaned indented lines): %q", out)
	}
	if len(report) != 1 {
		t.Errorf("report = %v", report)
	}
}

func TestDeleteRetiredKeys_BlankLineSeparatedCommentsStay(t *testing.T) {
	const src = "# a general note about the file\n\nagent:\n    session: codex\n"
	out, _ := deleteRetiredKeys(src)
	if !strings.Contains(out, "# a general note about the file") {
		t.Errorf("a comment separated by a blank line is not the key's own leading comment: %q", out)
	}
}

func TestUpgrade_DeletesRetiredKeysAndNeverParksThem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(allRetired), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []Target{ProjectTarget(path)} {
		res, err := Upgrade(target, "2.32.0")
		if err != nil {
			t.Fatal(err)
		}
		if !res.Changed || strings.Count(strings.Join(res.Report, "\n"), "removed retired key") != 4 {
			t.Fatalf("result = %+v", res)
		}
		got, _ := os.ReadFile(path)
		if strings.Contains(string(got), "parked") || strings.Contains(string(got), "interactive_command") {
			t.Errorf("retired keys must be deleted, not parked:\n%s", got)
		}
		again, err := Upgrade(target, "2.32.0")
		if err != nil || again.Changed {
			t.Errorf("second upgrade = %+v, %v; want a no-op", again, err)
		}
	}
}

func TestUpgrade_SystemTargetDeletesRetiredKeysToo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("dispatch:\n    mode: pane\nagent:\n    session: codex\nclis:\n    x: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Upgrade(SystemTarget(path), "2.32.0")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(strings.Join(res.Report, "\n"), "removed retired key"); n != 2 {
		t.Errorf("report = %v, want 2 removals", res.Report)
	}
	got, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(got), "dispatch:\n    mode: pane\n") || strings.Contains(string(got), "agent:\n") {
		t.Errorf("system file after upgrade:\n%s", got)
	}
}

func writeAt(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMoveSystemConfig(t *testing.T) {
	t.Run("old only: moved", func(t *testing.T) {
		home := t.TempDir()
		oldPath, newPath := filepath.Join(home, ".fab-kit", "config.yaml"), filepath.Join(home, ".config", "fab-kit", "config.yaml")
		writeAt(t, oldPath, "dispatch:\n  mode: pane\n")
		res, err := MoveSystemConfig(newPath, oldPath)
		if err != nil || !res.Moved || res.LeftInPlace {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
			t.Error("the old file must be gone")
		}
		if b, _ := os.ReadFile(newPath); string(b) != "dispatch:\n  mode: pane\n" {
			t.Errorf("moved bytes = %q", b)
		}
		info, err := os.Stat(filepath.Dir(newPath))
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("the new directory must be created 0755: %v %v", info, err)
		}
		// Idempotent: a second call finds nothing to move.
		if again, err := MoveSystemConfig(newPath, oldPath); err != nil || again.Moved || again.LeftInPlace {
			t.Errorf("second call = %+v, %v; want a no-op", again, err)
		}
	})

	t.Run("both present: left in place, never merged or overwritten", func(t *testing.T) {
		home := t.TempDir()
		oldPath, newPath := filepath.Join(home, ".fab-kit", "config.yaml"), filepath.Join(home, ".config", "fab-kit", "config.yaml")
		writeAt(t, oldPath, "dispatch:\n  mode: pane\n")
		writeAt(t, newPath, "dispatch:\n  mode: native\n")
		res, err := MoveSystemConfig(newPath, oldPath)
		if err != nil || res.Moved || !res.LeftInPlace {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if b, _ := os.ReadFile(oldPath); string(b) != "dispatch:\n  mode: pane\n" {
			t.Errorf("the old file must be untouched, got %q", b)
		}
		if b, _ := os.ReadFile(newPath); string(b) != "dispatch:\n  mode: native\n" {
			t.Errorf("the new file must be untouched, got %q", b)
		}
	})

	t.Run("neither: nothing to do", func(t *testing.T) {
		home := t.TempDir()
		oldPath, newPath := filepath.Join(home, ".fab-kit", "config.yaml"), filepath.Join(home, ".config", "fab-kit", "config.yaml")
		res, err := MoveSystemConfig(newPath, oldPath)
		if err != nil || res.Moved || res.LeftInPlace {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if _, err := os.Stat(filepath.Join(home, ".config")); !os.IsNotExist(err) {
			t.Error("a no-op must not create the new directory")
		}
	})

	t.Run("new only: nothing to do", func(t *testing.T) {
		home := t.TempDir()
		oldPath, newPath := filepath.Join(home, ".fab-kit", "config.yaml"), filepath.Join(home, ".config", "fab-kit", "config.yaml")
		writeAt(t, newPath, "x: 1\n")
		res, err := MoveSystemConfig(newPath, oldPath)
		if err != nil || res.Moved || res.LeftInPlace {
			t.Fatalf("result = %+v, %v", res, err)
		}
	})
}

// Every key on the canonical retired list (config.RetiredConfigKeys, shared with
// the runtime notice) has a deletion reason, so the upgrade deletes exactly the
// keys the notice says it will.
func TestEveryRetiredConfigKeyHasADeletionReason(t *testing.T) {
	for _, key := range config.RetiredConfigKeys {
		if reason, ok := retiredReason(key); !ok || reason == "" {
			t.Errorf("retired key %q has no deletion reason", key)
		}
	}
	doc := "project:\n  name: x\n"
	for _, key := range config.RetiredConfigKeys {
		doc += key + ":\n  child: 1\n"
	}
	out, report := deleteRetiredKeys(doc)
	if len(report) != len(config.RetiredConfigKeys) {
		t.Errorf("report = %v, want one line per retired key", report)
	}
	if strings.TrimSpace(out) != "project:\n  name: x" {
		t.Errorf("out = %q, want only the surviving key", out)
	}
}
