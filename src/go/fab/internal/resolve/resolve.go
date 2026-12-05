package resolve

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Typed resolution sentinels. Callers use errors.Is to distinguish
// "this reference matches no active change" (ErrNotFound — may be already
// archived, an idempotent soft skip) from "this reference is ambiguous"
// (ErrAmbiguous — a real user error that must surface). Without these,
// callers re-resolve against the archive to guess, which itself cannot tell
// not-found from ambiguous (jznd (d); precedent: archive.ErrAlreadyArchived).
var (
	ErrNotFound  = errors.New("no matching change")
	ErrAmbiguous = errors.New("ambiguous change reference")

	// ErrNoFabRoot marks the EXPECTED outcome of FabRoot when no fab/ exists
	// anywhere up the tree — "you are not in a project", which the config-only
	// commands degrade on. It is deliberately distinct from FabRoot's other
	// failure (os.Getwd), which means a genuinely broken environment (a deleted
	// or unreadable cwd) and must surface rather than be silently read as
	// "no project". Callers branch with errors.Is, never on the message text.
	ErrNoFabRoot = errors.New("fab/ directory not found")
)

// classifiedError pairs a sentinel kind with a user-facing message. Its
// Error() returns the message verbatim — the documented Common Error Messages
// strings are preserved unchanged — while errors.Is(err, kind) matches the
// sentinel, so callers can branch on not-found vs ambiguous without parsing
// the text.
type classifiedError struct {
	kind error
	msg  string
}

func (e *classifiedError) Error() string { return e.msg }
func (e *classifiedError) Unwrap() error { return e.kind }

// notFoundf / ambiguousf build a classifiedError whose surfaced text is the
// formatted message and whose sentinel is ErrNotFound / ErrAmbiguous.
func notFoundf(format string, a ...any) error {
	return &classifiedError{kind: ErrNotFound, msg: fmt.Sprintf(format, a...)}
}

func ambiguousf(format string, a ...any) error {
	return &classifiedError{kind: ErrAmbiguous, msg: fmt.Sprintf(format, a...)}
}

// noFabRoot builds the classified "no fab/ anywhere up the tree" error. The
// surfaced text is unchanged from before the sentinel existed, so the documented
// `ERROR: fab/ directory not found` message and anything matching on it still
// hold; only the errors.Is classification is new.
func noFabRoot() error {
	return &classifiedError{kind: ErrNoFabRoot, msg: "fab/ directory not found"}
}

// FabRoot returns the fab/ directory path by searching upward from cwd.
//
// Its two failures are DIFFERENT and callers must not conflate them: a cwd that
// cannot be read (os.Getwd) is a broken environment and is returned as-is, while
// exhausting the upward search returns ErrNoFabRoot — the ordinary "not in a
// project" answer that config-only commands degrade on. Match with
// errors.Is(err, ErrNoFabRoot).
func FabRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "fab")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", noFabRoot()
		}
		dir = parent
	}
}

// ToFolder resolves a change reference to a full folder name.
// If override is empty, reads .fab-status.yaml symlink at repo root.
func ToFolder(fabRoot, override string) (string, error) {
	changesDir := filepath.Join(fabRoot, "changes")

	if override != "" {
		return resolveOverride(changesDir, override)
	}
	return resolveFromCurrent(fabRoot, changesDir)
}

// ExtractID extracts the 4-char change ID from a YYMMDD-XXXX-slug folder name.
func ExtractID(folder string) string {
	parts := strings.SplitN(folder, "-", 3)
	if len(parts) >= 2 {
		return parts[1]
	}
	return ""
}

// ToAbsDir returns the absolute directory path.
func ToAbsDir(fabRoot, override string) (string, error) {
	folder, err := ToFolder(fabRoot, override)
	if err != nil {
		return "", err
	}
	return filepath.Join(fabRoot, "changes", folder), nil
}

// ToAbsStatus returns the absolute .status.yaml path.
func ToAbsStatus(fabRoot, override string) (string, error) {
	folder, err := ToFolder(fabRoot, override)
	if err != nil {
		return "", err
	}
	return filepath.Join(fabRoot, "changes", folder, ".status.yaml"), nil
}

func resolveOverride(changesDir, override string) (string, error) {
	if _, err := os.Stat(changesDir); os.IsNotExist(err) {
		return "", fmt.Errorf("fab/changes/ not found.")
	}

	folders, err := ChangeFolders(changesDir)
	if err != nil {
		return "", err
	}
	if len(folders) == 0 {
		return "", notFoundf("No active changes found.")
	}

	overrideLower := strings.ToLower(override)

	// Exact match
	for _, f := range folders {
		if strings.ToLower(f) == overrideLower {
			return f, nil
		}
	}

	// Substring match
	var partials []string
	for _, f := range folders {
		if strings.Contains(strings.ToLower(f), overrideLower) {
			partials = append(partials, f)
		}
	}

	if len(partials) == 1 {
		return partials[0], nil
	}
	if len(partials) > 1 {
		return "", ambiguousf("Multiple changes match \"%s\": %s.", override, strings.Join(partials, ", "))
	}

	return "", notFoundf("No change matches \"%s\".", override)
}

func resolveFromCurrent(fabRoot, changesDir string) (string, error) {
	// Read .fab-status.yaml symlink at repo root
	repoRoot := filepath.Dir(fabRoot)
	symlinkPath := filepath.Join(repoRoot, ".fab-status.yaml")
	if target, err := os.Readlink(symlinkPath); err == nil {
		// target is "fab/changes/{name}/.status.yaml"
		name := ExtractFolderFromSymlink(target)
		if name != "" {
			// Trust the pointer only when its target still exists: a dangling
			// pointer (change archived/deleted underneath the gitignored
			// symlink) must fall through to the no-active-change /
			// single-change logic below so callers get the actionable
			// /fab-switch guidance instead of a silently stale folder (mz4q
			// F08). The link is left in place — resolve is a pure query with
			// no side effects. Only genuine absence falls through: any other
			// stat failure (permission, I/O) surfaces with its cause instead
			// of masquerading as "no active change" (mz4q F06 posture).
			statusPath := filepath.Join(changesDir, name, ".status.yaml")
			_, statErr := os.Stat(statusPath)
			if statErr == nil {
				return name, nil
			}
			if !os.IsNotExist(statErr) {
				return "", fmt.Errorf("stat active change target %s: %w", statusPath, statErr)
			}
		}
	}

	// Fallback: single-change guess
	if _, err := os.Stat(changesDir); os.IsNotExist(err) {
		return "", notFoundf("No active change. Run /fab-new <description> to start one, or /fab-switch to activate an existing one.")
	}

	var candidates []string
	entries, _ := os.ReadDir(changesDir)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		statusPath := filepath.Join(changesDir, e.Name(), ".status.yaml")
		if _, err := os.Stat(statusPath); err == nil {
			candidates = append(candidates, e.Name())
		}
	}

	if len(candidates) == 1 {
		fmt.Fprintf(os.Stderr, "(resolved from single active change)\n")
		return candidates[0], nil
	}
	if len(candidates) == 0 {
		return "", notFoundf("No active change. Run /fab-new <description> to start one, or /fab-switch to activate an existing one.")
	}
	return "", ambiguousf("No active change (multiple changes exist — use /fab-switch).")
}

// ExtractFolderFromSymlink extracts the change folder name from a symlink target path.
// Expected format: "fab/changes/{name}/.status.yaml"
func ExtractFolderFromSymlink(target string) string {
	// Normalize separators for cross-platform
	target = filepath.ToSlash(target)
	const prefix = "fab/changes/"
	const suffix = "/.status.yaml"
	if strings.HasPrefix(target, prefix) && strings.HasSuffix(target, suffix) {
		name := target[len(prefix) : len(target)-len(suffix)]
		if name != "" && !strings.Contains(name, "/") {
			return name
		}
	}
	return ""
}

// ChangeFolders lists direct child directories with a change name or a status file.
// A well-formed name remains visible for diagnosing a missing status file.
func ChangeFolders(changesDir string) ([]string, error) {
	entries, err := os.ReadDir(changesDir)
	if err != nil {
		return nil, err
	}
	var folders []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		date, rest, _ := strings.Cut(name, "-")
		id, slug, _ := strings.Cut(rest, "-")
		if len(date) == 6 && strings.Trim(date, "0123456789") == "" && len(id) == 4 && slug != "" {
			folders = append(folders, name)
			continue
		}
		if _, err := os.Lstat(filepath.Join(changesDir, name, ".status.yaml")); !os.IsNotExist(err) {
			folders = append(folders, name)
		}
	}
	return folders, nil
}

// SetActivePointer atomically points .fab-status.yaml at target: the symlink
// is created under a unique temp name and renamed over the pointer — rename
// replaces the old link atomically on POSIX, so concurrent readers never
// observe a missing pointer and concurrent switches never race into EEXIST
// (mz4q F05). Shared by Switch and Rename, matching the temp+rename
// convention of statusfile.Save.
func SetActivePointer(repoRoot, target string) error {
	symlinkPath := filepath.Join(repoRoot, ".fab-status.yaml")
	tmpPath := filepath.Join(repoRoot, fmt.Sprintf(".fab-status.yaml.%d.tmp", os.Getpid()))
	_ = os.Remove(tmpPath) // stale temp from a crashed prior attempt
	if err := os.Symlink(target, tmpPath); err != nil {
		return fmt.Errorf("create .fab-status.yaml symlink: %w", err)
	}
	if err := os.Rename(tmpPath, symlinkPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("activate .fab-status.yaml symlink: %w", err)
	}
	return nil
}
