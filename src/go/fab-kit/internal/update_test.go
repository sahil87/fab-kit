package internal

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeBrewScript is a portable /bin/sh stand-in for the `brew` executable. It
// appends each invocation's subcommand ($1) to the log file named by
// $FAB_BREW_LOG, and for `info` emits valid --json=v2 output so
// brewLatestVersion() parses a stable version (9.9.9) different from the
// currentVersion the test passes to Update — so the up-to-date short-circuit
// does not fire and `brew upgrade` is reached.
const fakeBrewScript = `#!/bin/sh
printf '%s\n' "$1" >> "$FAB_BREW_LOG"
if [ "$1" = "info" ]; then
  printf '%s' '{"formulae":[{"versions":{"stable":"9.9.9"}}]}'
fi
exit 0
`

// fakeShllScript logs its full argument list to $FAB_SHLL_LOG and exits with
// $FAB_SHLL_EXIT (default 0).
const fakeShllScript = `#!/bin/sh
printf '%s\n' "$*" >> "$FAB_SHLL_LOG"
exit "${FAB_SHLL_EXIT:-0}"
`

func overrideUpdateSeams(t *testing.T, shllManaged, brewManaged bool, shllPath string) {
	t.Helper()
	origShll := isShllInstalled
	origBrew := isBrewInstalled
	origLook := lookPathShll
	isShllInstalled = func() bool { return shllManaged }
	isBrewInstalled = func() bool { return brewManaged }
	if shllPath == "" {
		lookPathShll = func() (string, error) { return "", exec.ErrNotFound }
	} else {
		lookPathShll = func() (string, error) { return shllPath, nil }
	}
	t.Cleanup(func() {
		isShllInstalled = origShll
		isBrewInstalled = origBrew
		lookPathShll = origLook
	})
}

func TestIsShllPath(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		resolved string
		want     bool
	}{
		{
			name:     "shll libexec target",
			raw:      "/home/u/.local/share/shll/bin/fab-kit",
			resolved: "/home/u/.local/share/shll/libexec/fab-kit/2.34.0/fab-kit",
			want:     true,
		},
		{
			name:     "shll bin direct",
			raw:      "/Users/u/.local/share/shll/bin/fab-kit",
			resolved: "/Users/u/.local/share/shll/bin/fab-kit",
			want:     true,
		},
		{
			name:     "custom SHLL_HOME libexec",
			raw:      "/tmp/custom/shll/libexec/fab-kit/2.34.0/fab-kit",
			resolved: "",
			want:     true,
		},
		{
			name:     "homebrew cellar",
			raw:      "/opt/homebrew/bin/fab-kit",
			resolved: "/opt/homebrew/Cellar/fab-kit/2.34.0/bin/fab-kit",
			want:     false,
		},
		{
			name:     "local dev build",
			raw:      "/home/u/code/fab-kit/dist/bin/fab-kit",
			resolved: "/home/u/code/fab-kit/dist/bin/fab-kit",
			want:     false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isShllPath(tc.raw, tc.resolved); got != tc.want {
				t.Errorf("isShllPath(%q, %q) = %v, want %v", tc.raw, tc.resolved, got, tc.want)
			}
		})
	}
}

func TestUpdate_DelegatesToShllWhenPresent(t *testing.T) {
	tests := []struct {
		name           string
		shllManaged    bool
		brewManaged    bool
		skipBrewUpdate bool
	}{
		{name: "shll-managed default", shllManaged: true, brewManaged: false, skipBrewUpdate: false},
		{name: "shll-managed ignores skip-brew-update", shllManaged: true, brewManaged: false, skipBrewUpdate: true},
		{name: "brew-managed migrates via shll", shllManaged: false, brewManaged: true, skipBrewUpdate: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()

			shllPath := filepath.Join(tmpDir, "shll")
			if err := os.WriteFile(shllPath, []byte(fakeShllScript), 0755); err != nil {
				t.Fatalf("write fake shll: %v", err)
			}
			shllLog := filepath.Join(tmpDir, "shll.log")
			t.Setenv("FAB_SHLL_LOG", shllLog)

			// Place a failing fake brew on PATH so any unexpected brew invocation fails the test.
			brewPath := filepath.Join(tmpDir, "brew")
			if err := os.WriteFile(brewPath, []byte("#!/bin/sh\nexit 99\n"), 0755); err != nil {
				t.Fatalf("write fake brew: %v", err)
			}
			t.Setenv("PATH", tmpDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			overrideUpdateSeams(t, tt.shllManaged, tt.brewManaged, shllPath)

			if err := Update("2.34.0", tt.skipBrewUpdate); err != nil {
				t.Fatalf("Update returned unexpected error: %v", err)
			}

			data, err := os.ReadFile(shllLog)
			if err != nil {
				t.Fatalf("read shll log: %v", err)
			}
			got := strings.TrimSpace(string(data))
			if got != "update fab-kit" {
				t.Errorf("shll args = %q, want %q", got, "update fab-kit")
			}
		})
	}
}

func TestUpdate_ShllExitCodePropagates(t *testing.T) {
	tmpDir := t.TempDir()
	shllPath := filepath.Join(tmpDir, "shll")
	if err := os.WriteFile(shllPath, []byte(fakeShllScript), 0755); err != nil {
		t.Fatalf("write fake shll: %v", err)
	}
	t.Setenv("FAB_SHLL_LOG", filepath.Join(tmpDir, "shll.log"))
	t.Setenv("FAB_SHLL_EXIT", "2")

	overrideUpdateSeams(t, true, false, shllPath)

	err := Update("2.34.0", false)
	if err == nil {
		t.Fatal("expected non-nil error when shll exits 2")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected *exec.ExitError, got %T: %v", err, err)
	}
	if exitErr.ExitCode() != 2 {
		t.Errorf("exit code = %d, want 2", exitErr.ExitCode())
	}
}

func TestUpdate_ShllManagedWithoutShllErrors(t *testing.T) {
	overrideUpdateSeams(t, true, false, "")

	err := Update("2.34.0", false)
	if err == nil {
		t.Fatal("expected error when shll-managed binary has no shll on PATH")
	}
	if errors.Is(err, ErrNotBrewInstalled) {
		t.Errorf("shll-managed missing shll must not return unmanaged sentinel, got: %v", err)
	}
	if !strings.Contains(err.Error(), "shll") || !strings.Contains(err.Error(), "PATH") {
		t.Errorf("error should mention shll and PATH, got: %v", err)
	}
}

func TestUpdateSkipBrewUpdateGating(t *testing.T) {
	tests := []struct {
		name           string
		skipBrewUpdate bool
		wantUpdate     bool // whether the brew log should contain "update"
	}{
		{name: "skip omits update but keeps upgrade", skipBrewUpdate: true, wantUpdate: false},
		{name: "default runs all three", skipBrewUpdate: false, wantUpdate: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()

			// Place a fake `brew` on PATH that logs subcommands.
			brewPath := filepath.Join(tmpDir, "brew")
			if err := os.WriteFile(brewPath, []byte(fakeBrewScript), 0755); err != nil {
				t.Fatalf("write fake brew: %v", err)
			}
			logPath := filepath.Join(tmpDir, "brew.log")
			t.Setenv("FAB_BREW_LOG", logPath)
			t.Setenv("PATH", tmpDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			// Simulate a standalone Homebrew-only host (shll absent).
			overrideUpdateSeams(t, false, true, "")

			if err := Update("1.0.0", tt.skipBrewUpdate); err != nil {
				t.Fatalf("Update returned error: %v", err)
			}

			data, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatalf("read brew log: %v", err)
			}
			log := string(data)

			if got := strings.Contains(log, "update"); got != tt.wantUpdate {
				t.Errorf("brew log update-present = %v, want %v (log: %q)", got, tt.wantUpdate, log)
			}
			// info (version check) and upgrade must run in both cases.
			if !strings.Contains(log, "info") {
				t.Errorf("brew log must contain %q (log: %q)", "info", log)
			}
			if !strings.Contains(log, "upgrade") {
				t.Errorf("brew log must contain %q (log: %q)", "upgrade", log)
			}
		})
	}
}

// TestUpdate_AlreadyUpToDateExitsZero pins the shll update standard's
// "exit 0 on success incl. already-up-to-date" clause: when brew's stable
// version equals the running version, Update returns nil without ever
// invoking `brew upgrade`.
func TestUpdate_AlreadyUpToDateExitsZero(t *testing.T) {
	tmpDir := t.TempDir()

	brewPath := filepath.Join(tmpDir, "brew")
	if err := os.WriteFile(brewPath, []byte(fakeBrewScript), 0755); err != nil {
		t.Fatalf("write fake brew: %v", err)
	}
	logPath := filepath.Join(tmpDir, "brew.log")
	t.Setenv("FAB_BREW_LOG", logPath)
	t.Setenv("PATH", tmpDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	overrideUpdateSeams(t, false, true, "")

	// fakeBrewScript reports stable 9.9.9 — pass the same as currentVersion
	// so the up-to-date short-circuit fires.
	if err := Update("9.9.9", false); err != nil {
		t.Fatalf("Update returned error on already-up-to-date: %v", err)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read brew log: %v", err)
	}
	log := string(data)
	if strings.Contains(log, "upgrade") {
		t.Errorf("already-up-to-date run must not invoke brew upgrade (log: %q)", log)
	}
	if !strings.Contains(log, "info") {
		t.Errorf("brew log must contain %q (log: %q)", "info", log)
	}
}

func TestUpdate_NotBrewInstalledReturnsSentinel(t *testing.T) {
	tests := []struct {
		name     string
		shllPath string
	}{
		{name: "without shll on PATH", shllPath: ""},
		{name: "even with shll on PATH", shllPath: "/usr/local/bin/shll"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			overrideUpdateSeams(t, false, false, tt.shllPath)

			origStdout := os.Stdout
			r, w, pipeErr := os.Pipe()
			if pipeErr != nil {
				t.Fatalf("os.Pipe: %v", pipeErr)
			}
			os.Stdout = w
			err := Update("1.0.0", true)
			w.Close()
			os.Stdout = origStdout

			var buf bytes.Buffer
			if _, copyErr := io.Copy(&buf, r); copyErr != nil {
				t.Fatalf("read captured stdout: %v", copyErr)
			}
			r.Close()

			if err == nil {
				t.Fatal("expected ErrNotBrewInstalled, got nil (fab update would exit 0 having updated nothing)")
			}
			if !errors.Is(err, ErrNotBrewInstalled) {
				t.Errorf("expected errors.Is(err, ErrNotBrewInstalled), got: %v", err)
			}
			out := buf.String()
			if !strings.Contains(out, "https://shll.ai/install") {
				t.Errorf("stdout = %q, want it to contain %q", out, "https://shll.ai/install")
			}
			if strings.Contains(out, "hexokit.com/install") {
				t.Errorf("stdout = %q, must not reference legacy hexokit.com/install", out)
			}
		})
	}
}

func TestInstalledBinaryVersion_ParsesPathBinary(t *testing.T) {
	tmpDir := t.TempDir()
	fake := filepath.Join(tmpDir, "fab-kit")
	script := "#!/bin/sh\nprintf 'fab-kit version v9.9.9\\n'\n"
	if err := os.WriteFile(fake, []byte(script), 0755); err != nil {
		t.Fatalf("write fake fab-kit: %v", err)
	}
	t.Setenv("PATH", tmpDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	got, err := installedBinaryVersion()
	if err != nil {
		t.Fatalf("installedBinaryVersion failed: %v", err)
	}
	if got != "9.9.9" {
		t.Errorf("expected 9.9.9, got %q", got)
	}
}
