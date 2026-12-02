package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The machine config is ~/.config/fab-kit/config.yaml — a fixed root under the
// toolkit config-home standard — with ~/.fab-kit/config.yaml read for one more
// release when the new file is absent. HOME is always a temp dir here.

func writeAt(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSystemConfigPath_IsFixedUnderHomeDotConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // must not move the path

	got, err := SystemConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".config", "fab-kit", "config.yaml"); got != want {
		t.Errorf("SystemConfigPath() = %q, want %q ($XDG_CONFIG_HOME is not honored)", got, want)
	}
	legacy, err := LegacySystemConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".fab-kit", "config.yaml"); legacy != want {
		t.Errorf("LegacySystemConfigPath() = %q, want %q", legacy, want)
	}
}

func TestSystemConfigPath_UnsetHomeIsAnError(t *testing.T) {
	t.Setenv("HOME", "")
	if _, err := SystemConfigPath(); err == nil {
		t.Error("an unset $HOME must be an error, not a guessed path")
	}
	if _, err := LegacySystemConfigPath(); err == nil {
		t.Error("an unset $HOME must be an error for the legacy path too")
	}
}

func TestSystemReadCascade(t *testing.T) {
	const (
		reading = "fab: reading ~/.fab-kit/config.yaml — run `fab config upgrade --system` to move it to ~/.config/fab-kit/config.yaml (the old location is read for one more release)"
		ignored = "fab: ~/.fab-kit/config.yaml is ignored because ~/.config/fab-kit/config.yaml exists — delete the old file"
	)
	cases := []struct {
		name         string
		newBody      string // "" = file absent
		oldBody      string
		wantMode     string
		wantNotice   string // "" = no notice
		wantPathKind string // "new" | "old"
	}{
		{"new only", "dispatch:\n  mode: headless\n", "", "headless", "", "new"},
		{"old only", "", "dispatch:\n  mode: pane\n", "pane", reading, "old"},
		{"both", "dispatch:\n  mode: headless\n", "dispatch:\n  mode: pane\n", "headless", ignored, "new"},
		{"neither", "", "", DefaultDispatchMode, "", "new"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			newPath := filepath.Join(home, ".config", "fab-kit", "config.yaml")
			oldPath := filepath.Join(home, ".fab-kit", "config.yaml")
			if tc.newBody != "" {
				writeAt(t, newPath, tc.newBody)
			}
			if tc.oldBody != "" {
				writeAt(t, oldPath, tc.oldBody)
			}
			var warn bytes.Buffer
			prev := warnw
			warnw = &warn
			t.Cleanup(func() { warnw = prev })
			ResetSystemNotices()

			for i := 0; i < 2; i++ { // twice: the notice is once per process
				cfg := LoadNoProject()
				if got := cfg.GetDispatchMode(); got != tc.wantMode {
					t.Errorf("load %d: dispatch.mode = %q, want %q", i, got, tc.wantMode)
				}
			}
			if tc.wantNotice == "" {
				if warn.Len() != 0 {
					t.Errorf("no notice expected, got %q", warn.String())
				}
			} else if n := strings.Count(warn.String(), tc.wantNotice); n != 1 {
				t.Errorf("notice %q appears %d times over two loads, want exactly 1\n%s", tc.wantNotice, n, warn.String())
			}

			layers := LoadLayersNoProject()
			wantPath := newPath
			if tc.wantPathKind == "old" {
				wantPath = oldPath
			}
			if layers.SystemPath != wantPath {
				t.Errorf("Layers.SystemPath = %q, want the path actually read, %q", layers.SystemPath, wantPath)
			}
		})
	}
}

func TestSystemLayer_UnsetHomeIsFailOpen(t *testing.T) {
	t.Setenv("HOME", "")
	var warn bytes.Buffer
	prev := warnw
	warnw = &warn
	t.Cleanup(func() { warnw = prev })
	cfg := LoadNoProject()
	if got := cfg.GetDispatchMode(); got != DefaultDispatchMode {
		t.Errorf("with no HOME the read cascade falls back to the built-ins, got %q", got)
	}
	if warn.Len() != 0 {
		t.Errorf("an unset HOME on the read path is silent (fail-open), got %q", warn.String())
	}
}
