package internal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	brewFormula  = "fab-kit"
	shllToolName = "fab-kit"
)

// ErrNotBrewInstalled is returned by Update when fab-kit was not installed
// via shll or Homebrew, so callers (the `fab update` command, versionGuard) can
// distinguish "cannot self-update" from a successful update.
var ErrNotBrewInstalled = errors.New("fab-kit was not installed via shll or Homebrew")

// Update self-updates the fab-kit binary. When shll is on PATH and the install
// is shll-managed or Homebrew-installed, it delegates up to `shll update fab-kit`.
// When shll is absent, Homebrew installs fall back to `brew upgrade`. Unmanaged
// (dev / hand-placed) builds print guidance and return ErrNotBrewInstalled.
func Update(currentVersion string, skipBrewUpdate bool) error {
	shllManaged := isShllInstalled()
	brewManaged := isBrewInstalled()

	if !shllManaged && !brewManaged {
		fmt.Printf("fab-kit v%s was not installed via shll or Homebrew.\n", currentVersion)
		fmt.Println("Upgrade it however you installed it, or install the toolkit via https://hexokit.com/install")
		return ErrNotBrewInstalled
	}

	if shllPath, err := lookPathShll(); err == nil {
		// --skip-brew-update is intentionally a compatibility no-op when
		// delegating to shll (shll update does not accept that flag).
		cmd := exec.CommandContext(context.Background(), shllPath, "update", shllToolName)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}

	if shllManaged {
		return fmt.Errorf("fab-kit v%s is managed by shll, but shll was not found on PATH — add ~/.local/share/shll/bin to PATH or reinstall shll", currentVersion)
	}

	return updateViaBrew(currentVersion, skipBrewUpdate)
}

func updateViaBrew(currentVersion string, skipBrewUpdate bool) error {
	fmt.Printf("Current version: v%s\n", currentVersion)

	// Refresh Homebrew index (unless skipped). Brew runs unbounded with
	// stdout/stderr inherited — the shll update standard forbids SIGKILLing a
	// package manager or capping `brew upgrade` with a short hard timeout
	// (a 120s kill once landed mid-keg-swap and corrupted the install).
	// A hung brew is visible to the user, and Ctrl-C (SIGINT) is brew-trapped.
	if !skipBrewUpdate {
		fmt.Println("Checking for updates...")
		cmd := exec.Command("brew", "update", "--quiet")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("could not check for updates (brew update failed): %w", err)
		}
	}

	// Query latest version from Homebrew
	latest, err := brewLatestVersion()
	if err != nil {
		return fmt.Errorf("could not determine latest version: %w", err)
	}

	if latest == currentVersion {
		fmt.Printf("Already up to date (v%s).\n", currentVersion)
		return nil
	}

	fmt.Printf("Updating v%s → v%s...\n", currentVersion, latest)

	cmd := exec.Command("brew", "upgrade", brewFormula)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("brew upgrade failed: %w", err)
	}

	fmt.Printf("Updated to v%s.\n", latest)
	return nil
}

// brewLatestVersion queries Homebrew for the latest stable version of fab-kit.
func brewLatestVersion() (string, error) {
	out, err := exec.Command("brew", "info", "--json=v2", brewFormula).Output()
	if err != nil {
		return "", err
	}

	var info struct {
		Formulae []struct {
			Versions struct {
				Stable string `json:"stable"`
			} `json:"versions"`
		} `json:"formulae"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return "", err
	}
	if len(info.Formulae) == 0 || info.Formulae[0].Versions.Stable == "" {
		return "", fmt.Errorf("no stable version found in brew info output")
	}
	return info.Formulae[0].Versions.Stable, nil
}

// isShllPath reports whether rawExe or resolvedExe resides inside a shll-managed
// binary or libexec directory (`shll/bin/` or `shll/libexec/`).
func isShllPath(rawExe, resolvedExe string) bool {
	for _, p := range []string{rawExe, resolvedExe} {
		if p == "" {
			continue
		}
		slashed := filepath.ToSlash(p)
		if strings.Contains(slashed, "/shll/libexec/") || strings.Contains(slashed, "/shll/bin/") {
			return true
		}
	}
	return false
}

// isShllInstalled checks whether fab-kit is managed by shll by examining the
// executable path (both raw and symlink-resolved). Package-level var so tests
// can override it (same seam pattern as isBrewInstalled).
var isShllInstalled = func() bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	real, err := filepath.EvalSymlinks(self)
	if err != nil {
		real = ""
	}
	return isShllPath(self, real)
}

// lookPathShll resolves the shll binary on PATH. Package-level var so tests
// are isolated from whether shll happens to be installed on the host.
var lookPathShll = func() (string, error) {
	return exec.LookPath("shll")
}

// isBrewInstalled checks whether fab-kit was installed via Homebrew by resolving
// the executable's symlink and looking for /Cellar/ in the real path. It is a
// package-level var so tests can override the brew-install guard (the test binary's
// path never contains /Cellar/); production behavior is unchanged.
var isBrewInstalled = func() bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	real, err := filepath.EvalSymlinks(self)
	if err != nil {
		return false
	}
	return strings.Contains(real, "/Cellar/")
}

// installedBinaryVersion queries the fab-kit binary on PATH for its version
// (the post-state check versionGuard relies on instead of trusting Update's
// return value — after `brew upgrade`, the PATH symlink points at the new
// Cellar binary even though the running process is still the old one).
// Output format is cobra's stable `fab-kit version vX.Y.Z`. Package-level var
// so tests can override (same seam pattern as isBrewInstalled).
var installedBinaryVersion = func() (string, error) {
	path, err := exec.LookPath("fab-kit")
	if err != nil {
		return "", fmt.Errorf("fab-kit not found on PATH: %w", err)
	}
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("cannot query fab-kit version: %w", err)
	}
	fields := strings.Fields(strings.TrimSpace(string(out)))
	if len(fields) == 0 {
		return "", fmt.Errorf("cannot parse fab-kit --version output %q", string(out))
	}
	return strings.TrimPrefix(fields[len(fields)-1], "v"), nil
}
