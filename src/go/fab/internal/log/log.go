package log

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/lockfile"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
)

const (
	historyName         = ".history.jsonl"
	dispatchEvent       = "dispatch"
	DispatchActionStart = "start"
	DispatchActionEnd   = "end"
)

// DispatchRun describes the worker profile and dispatch rung for a stage run.
type DispatchRun struct {
	Stage, Rung, Kind  string
	Cli, Model, Effort string
}

// Command logs a skill invocation.
func Command(fabRoot, cmd, changeArg, args string) error {
	var changeDir string
	var err error

	if changeArg != "" {
		changeDir, err = resolve.ToAbsDir(fabRoot, changeArg)
		if err != nil {
			return err
		}
	} else {
		// No change arg: resolve from .fab-status.yaml symlink, graceful degradation
		repoRoot := filepath.Dir(fabRoot)
		symlinkPath := filepath.Join(repoRoot, ".fab-status.yaml")
		if _, statErr := os.Lstat(symlinkPath); os.IsNotExist(statErr) {
			return nil // silent exit
		}
		changeDir, err = resolve.ToAbsDir(fabRoot, "")
		if err != nil {
			return nil // silent exit
		}
		if _, statErr := os.Stat(changeDir); os.IsNotExist(statErr) {
			return nil // silent exit
		}
	}

	entry := map[string]interface{}{
		"ts":    nowISO(),
		"event": "command",
		"cmd":   cmd,
	}
	if args != "" {
		entry["args"] = args
	}

	return appendJSON(changeDir, entry)
}

// ConfidenceLog logs a confidence score change. changeDir is the
// already-resolved absolute change directory — callers resolve once and pass
// it through instead of triggering another fab/changes directory scan on the
// hook hot path (mz4q F02).
func ConfidenceLog(changeDir string, score float64, delta, trigger string) error {
	entry := map[string]interface{}{
		"ts":      nowISO(),
		"event":   "confidence",
		"score":   score,
		"delta":   delta,
		"trigger": trigger,
	}

	return appendJSON(changeDir, entry)
}

// Review logs a review outcome.
func Review(fabRoot, changeArg, result, rework string) error {
	changeDir, err := resolve.ToAbsDir(fabRoot, changeArg)
	if err != nil {
		return err
	}

	entry := map[string]interface{}{
		"ts":     nowISO(),
		"event":  "review",
		"result": result,
	}
	if rework != "" {
		entry["rework"] = rework
	}

	return appendJSON(changeDir, entry)
}

// Transition logs a stage transition.
func Transition(fabRoot, changeArg, stage, action, from, reason, driver string) error {
	changeDir, err := resolve.ToAbsDir(fabRoot, changeArg)
	if err != nil {
		return err
	}

	entry := map[string]interface{}{
		"ts":     nowISO(),
		"event":  "stage-transition",
		"stage":  stage,
		"action": action,
	}
	if from != "" {
		entry["from"] = from
	}
	if reason != "" {
		entry["reason"] = reason
	}
	if driver != "" {
		entry["driver"] = driver
	}

	return appendJSON(changeDir, entry)
}

// DispatchStart appends the start of a worker run.
func DispatchStart(changeDir string, run DispatchRun) error {
	return withDispatchLock(changeDir, func() error {
		return appendJSON(changeDir, run.entry(DispatchActionStart, nowISO()))
	})
}

// DispatchEnd appends a terminal event once for the latest open run of the stage.
func DispatchEnd(changeDir string, run DispatchRun, state string, endTS time.Time) (bool, error) {
	appended := false
	err := withDispatchLock(changeDir, func() error {
		start, kind, err := openDispatchStart(changeDir, run.Stage)
		if err != nil || start.IsZero() {
			return err
		}
		// Continuation is a property of delivery, so the launch record's kind
		// can differ from that of the run being closed.
		run.Kind = kind
		end := endTS.UTC().Truncate(time.Second)
		entry := run.entry(DispatchActionEnd, end.Format(time.RFC3339))
		entry["state"] = state
		entry["duration_s"] = max(0, int64(end.Sub(start)/time.Second))
		if err := appendJSON(changeDir, entry); err != nil {
			return err
		}
		appended = true
		return nil
	})
	return appended, err
}

func withDispatchLock(changeDir string, fn func() error) error {
	// Serialize dispatch appends and the end scan across CLI processes. The
	// .fab-* lock sibling is covered by the scaffold's ignore rule.
	return lockfile.WithLock(filepath.Join(changeDir, ".fab-dispatch-history"), fn)
}

func (run DispatchRun) entry(action, ts string) map[string]interface{} {
	entry := map[string]interface{}{
		"ts": ts, "event": dispatchEvent, "stage": run.Stage, "action": action,
		"rung": run.Rung, "kind": run.Kind,
	}
	if run.Cli != "" {
		entry["cli"] = run.Cli
	}
	if run.Model != "" {
		entry["model"] = run.Model
	}
	if run.Effort != "" {
		entry["effort"] = run.Effort
	}
	return entry
}

// openDispatchStart returns the start timestamp and kind when the stage's
// latest valid dispatch event is a start. A zero timestamp means no open run.
func openDispatchStart(changeDir, stage string) (start time.Time, kind string, err error) {
	data, err := os.ReadFile(filepath.Join(changeDir, historyName))
	if os.IsNotExist(err) {
		return time.Time{}, "", nil
	}
	if err != nil {
		return time.Time{}, "", fmt.Errorf("read history file: %w", err)
	}
	for line := range bytes.Lines(data) {
		var event struct {
			Event, Stage, Action, Ts, Kind string
		}
		if json.Unmarshal(line, &event) != nil || event.Event != dispatchEvent || event.Stage != stage {
			continue
		}
		ts, err := time.Parse(time.RFC3339, event.Ts)
		if err != nil {
			continue
		}
		switch event.Action {
		case DispatchActionStart:
			start, kind = ts, event.Kind
		case DispatchActionEnd:
			start, kind = time.Time{}, ""
		}
	}
	return start, kind, nil
}

func appendJSON(changeDir string, entry map[string]interface{}) error {
	historyFile := filepath.Join(changeDir, historyName)

	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}

	flags := os.O_APPEND | os.O_CREATE | os.O_WRONLY
	isDispatch := entry["event"] == dispatchEvent
	if isDispatch {
		flags = os.O_APPEND | os.O_CREATE | os.O_RDWR
	}
	f, err := os.OpenFile(historyFile, flags, 0644)
	if err != nil {
		return fmt.Errorf("open history file: %w", err)
	}
	defer f.Close()

	separator := ""
	if isDispatch {
		// A truncated final line must not consume the next valid event.
		separator, err = historyLineSeparator(f)
		if err != nil {
			return fmt.Errorf("read history file boundary: %w", err)
		}
	}
	_, err = fmt.Fprintf(f, "%s%s\n", separator, data)
	return err
}

func historyLineSeparator(f *os.File) (string, error) {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil || size == 0 {
		return "", err
	}
	var last [1]byte
	if _, err := f.ReadAt(last[:], size-1); err != nil {
		return "", err
	}
	if last[0] != '\n' {
		return "\n", nil
	}
	return "", nil
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}
