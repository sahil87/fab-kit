package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// The system (user-global, "machine") config layer lives at
// ~/.config/fab-kit/config.yaml — a fixed root under the toolkit's config-home
// standard. It does NOT honor $XDG_CONFIG_HOME and does not use os.UserConfigDir.
// The version cache ~/.fab-kit/versions/ stays where it is; only this file moved.
//
// For one release the loader still reads the legacy ~/.fab-kit/config.yaml when
// the new file is absent, and says so once per process:
//
//	new file | old file | loader reads | notice (stderr, once per process)
//	present  | absent   | new         | none
//	absent   | present  | old         | reading the old location
//	present  | present  | new only    | the old file is ignored
//	absent   | absent   | neither     | none
//
// `fab config upgrade --system` performs the move.

// SystemConfigDisplay and LegacySystemConfigDisplay are the ~-relative spellings
// used in messages.
const (
	SystemConfigDisplay       = "~/.config/fab-kit/config.yaml"
	LegacySystemConfigDisplay = "~/.fab-kit/config.yaml"
)

const (
	readingLegacyNotice = "fab: reading " + LegacySystemConfigDisplay + " — run `fab config upgrade --system` to move it to " + SystemConfigDisplay + " (the old location is read for one more release)"
	ignoredLegacyNotice = "fab: " + LegacySystemConfigDisplay + " is ignored because " + SystemConfigDisplay + " exists — delete the old file"
)

// ErrHomeUnset is the actionable error of every system-targeted command when
// $HOME cannot be resolved. The read cascade never returns it: reads stay
// fail-open (no system layer) so project-only commands keep working.
var ErrHomeUnset = fmt.Errorf("$HOME is not set; cannot locate %s", SystemConfigDisplay)

// SystemConfigPath returns the machine config's path:
// $HOME/.config/fab-kit/config.yaml. An unresolvable home yields ErrHomeUnset.
func SystemConfigPath() (string, error) {
	home, err := homeDir()
	if err != nil || home == "" {
		return "", ErrHomeUnset
	}
	return filepath.Join(home, ".config", "fab-kit", "config.yaml"), nil
}

// LegacySystemConfigPath returns the pre-2.32 machine config path,
// $HOME/.fab-kit/config.yaml, read as a fallback for one release and moved by
// `fab config upgrade --system`.
func LegacySystemConfigPath() (string, error) {
	home, err := homeDir()
	if err != nil || home == "" {
		return "", ErrHomeUnset
	}
	return filepath.Join(home, ".fab-kit", "config.yaml"), nil
}

// SystemSource says which machine config file the read cascade uses.
type SystemSource struct {
	// Path is the file read, or the new path when neither file exists.
	Path string
	// Legacy is true when Path is the old ~/.fab-kit/config.yaml (new absent).
	Legacy bool
	// OldIgnored is true when both files exist, so the old one is ignored.
	OldIgnored bool
}

// ResolveSystemSource applies the read cascade table above. It performs no
// notices; the loader emits them through systemConfigPath.
func ResolveSystemSource() (SystemSource, error) {
	newPath, err := SystemConfigPath()
	if err != nil {
		return SystemSource{}, err
	}
	oldPath, err := LegacySystemConfigPath()
	if err != nil {
		return SystemSource{}, err
	}
	newExists, oldExists := fileExists(newPath), fileExists(oldPath)
	switch {
	case newExists && oldExists:
		return SystemSource{Path: newPath, OldIgnored: true}, nil
	case !newExists && oldExists:
		return SystemSource{Path: oldPath, Legacy: true}, nil
	default:
		return SystemSource{Path: newPath}, nil
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// systemConfigPath is the loader's read path: the file the cascade reads, after
// the once-per-process notice the table above prescribes. An error resolving the
// home dir yields ("", err); the caller treats it as "no system layer" (fail-open).
func systemConfigPath() (string, error) {
	src, err := ResolveSystemSource()
	if err != nil {
		return "", err
	}
	switch {
	case src.Legacy:
		noteSystemOnce("reading-legacy", readingLegacyNotice)
	case src.OldIgnored:
		noteSystemOnce("legacy-ignored", ignoredLegacyNotice)
	}
	return src.Path, nil
}

var (
	systemNoticeMu sync.Mutex
	systemNoticed  = map[string]bool{}
)

// noteSystemOnce writes text to the loader's warning stream the first time key
// is seen in this process.
func noteSystemOnce(key, text string) {
	systemNoticeMu.Lock()
	defer systemNoticeMu.Unlock()
	if systemNoticed[key] {
		return
	}
	systemNoticed[key] = true
	warnf("%s\n", text)
}

// ResetSystemNotices forgets which machine-config notices were printed. It exists
// for tests, which count notices within one test binary.
func ResetSystemNotices() {
	systemNoticeMu.Lock()
	defer systemNoticeMu.Unlock()
	systemNoticed = map[string]bool{}
}
