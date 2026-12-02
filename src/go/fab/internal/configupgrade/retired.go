package configupgrade

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/atomicfile"
)

// retiredKeys are the live top-level keys fab no longer has: gig decides which
// agent CLI, model and effort play a role, so `agent` (every agent.* child is
// retired with it), `agent_presets`, `clis` and `providers` (the pre-2.31 spelling
// of `clis`) are DELETED by every upgrade of a file — project, `--system` or
// `--all` — rather than parked. The reason is the report line's explanation.
// Order is the report order.
var retiredKeys = []struct{ key, reason string }{
	{"agent", "which agent plays a role is gig's decision now — see `gig preset`"},
	{"agent_presets", "agent presets live in gig now — see `gig preset`"},
	{"clis", "agent CLI definitions live in gig now — see `gig clis`"},
	{"providers", "the pre-2.31 spelling of clis; agent CLI definitions live in gig now — see `gig clis`"},
}

func retiredReason(key string) (string, bool) {
	for _, r := range retiredKeys {
		if r.key == key {
			return r.reason, true
		}
	}
	return "", false
}

// deleteRetiredKeys removes every live retired top-level key from the user-owned
// preamble, with its value block and its own leading comment lines (the
// contiguous `#` lines directly above it), and returns one report line per key
// in file order. Commented scaffold lines are never touched — only a live
// `key:` line at column 0 counts — and every other key and comment survives
// byte for byte. It is idempotent: a second pass finds nothing.
func deleteRetiredKeys(preamble string) (string, []string) {
	lines := strings.Split(preamble, "\n")
	var kept []string
	var report []string
	for i := 0; i < len(lines); {
		m := topLevelKeyRe.FindStringSubmatch(lines[i])
		if m == nil {
			kept = append(kept, lines[i])
			i++
			continue
		}
		reason, retired := retiredReason(m[1])
		start := i
		i++
		i = advancePastBlock(lines, i)
		if !retired {
			kept = append(kept, lines[start:i]...)
			continue
		}
		// The key's own leading comments go with it: the contiguous column-0 `#`
		// lines directly above (no blank line between).
		for len(kept) > 0 && strings.HasPrefix(kept[len(kept)-1], "#") {
			kept = kept[:len(kept)-1]
		}
		report = append(report, fmt.Sprintf("removed retired key %q (%s)", m[1], reason))
	}
	return strings.Join(kept, "\n"), report
}

// MoveResult reports what MoveSystemConfig did.
type MoveResult struct {
	// Moved is true when the old file was moved to the new path.
	Moved bool
	// LeftInPlace is true when both files exist: the new one wins and the old one
	// is neither merged nor modified nor deleted.
	LeftInPlace bool
}

// MoveSystemConfig moves the legacy machine config oldPath to newPath
// (~/.config/fab-kit/config.yaml):
//
//   - old present, new absent: create the new file's directory (0755) and move the
//     file — a rename, falling back to copy plus remove across devices;
//   - both present: nothing moves; the old file is left untouched and LeftInPlace
//     is set (it is never overwritten over the new one and never merged);
//   - old absent: nothing to move.
//
// A second call after a move is a no-op, so the move happens once.
func MoveSystemConfig(newPath, oldPath string) (MoveResult, error) {
	oldInfo, err := os.Stat(oldPath)
	if err != nil {
		if os.IsNotExist(err) {
			return MoveResult{}, nil
		}
		return MoveResult{}, fmt.Errorf("configupgrade: checking %s: %w", oldPath, err)
	}
	if _, err := os.Stat(newPath); err == nil {
		return MoveResult{LeftInPlace: true}, nil
	} else if !os.IsNotExist(err) {
		return MoveResult{}, fmt.Errorf("configupgrade: checking %s: %w", newPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return MoveResult{}, fmt.Errorf("configupgrade: creating %s: %w", filepath.Dir(newPath), err)
	}
	if err := os.Rename(oldPath, newPath); err == nil {
		return MoveResult{Moved: true}, nil
	}
	// Rename fails across devices: copy the bytes, then remove the original.
	data, err := os.ReadFile(oldPath)
	if err != nil {
		return MoveResult{}, fmt.Errorf("configupgrade: reading %s: %w", oldPath, err)
	}
	if err := atomicfile.WriteFile(newPath, data, oldInfo.Mode().Perm()); err != nil {
		return MoveResult{}, fmt.Errorf("configupgrade: writing %s: %w", newPath, err)
	}
	if err := os.Remove(oldPath); err != nil {
		return MoveResult{}, fmt.Errorf("configupgrade: removing %s after copying it to %s: %w", oldPath, newPath, err)
	}
	return MoveResult{Moved: true}, nil
}
