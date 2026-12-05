package log

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/lockfile"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
)

const (
	historyName          = ".history.jsonl"
	stageTransitionEvent = "stage-transition"
	transitionActionExit = "exit"
	taskEvent            = "task"
	taskActionDone       = "done"
	taskIDPattern        = `^T\d{3,}$`
	dispatchEvent        = "dispatch"
	dispatchNativeRung   = "native"
	DispatchActionStart  = "start"
	DispatchActionEnd    = "end"
)

var taskIDRE = regexp.MustCompile(taskIDPattern)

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
		"event":  stageTransitionEvent,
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

// TransitionExit logs the end of a stage's active interval. A nil duration
// means the interval had no usable start timestamp.
func TransitionExit(fabRoot, changeArg, stage, state, driver string, durationS *int, at time.Time) error {
	changeDir, err := resolve.ToAbsDir(fabRoot, changeArg)
	if err != nil {
		return err
	}

	entry := map[string]interface{}{
		"ts":     at.UTC().Format(time.RFC3339),
		"event":  stageTransitionEvent,
		"stage":  stage,
		"action": transitionActionExit,
		"state":  state,
	}
	if durationS != nil {
		entry["duration_s"] = *durationS
	}
	if driver != "" {
		entry["driver"] = driver
	}

	return appendJSON(changeDir, entry)
}

// Task logs a completed plan task for an explicitly named change.
func Task(fabRoot, changeArg, taskID, action string) error {
	if changeArg == "" {
		return fmt.Errorf("a change reference is required")
	}
	if !taskIDRE.MatchString(taskID) {
		return fmt.Errorf("invalid task ID %q (expected T followed by at least three digits)", taskID)
	}
	if action != taskActionDone {
		return fmt.Errorf("invalid action %q (expected %s)", action, taskActionDone)
	}
	changeDir, err := resolve.ToAbsDir(fabRoot, changeArg)
	if err != nil {
		return err
	}

	return appendJSON(changeDir, map[string]interface{}{
		"ts":     nowISO(),
		"event":  taskEvent,
		"task":   taskID,
		"action": action,
	})
}

// DispatchStart assigns a run token and appends the start event. If supplied,
// publish saves the token in the dispatch record before the event is appended.
func DispatchStart(changeDir string, run DispatchRun, publish func(string) error) (string, error) {
	var token string
	err := withDispatchLock(changeDir, func() error {
		events, err := readDispatchHistory(changeDir)
		if err != nil {
			return err
		}
		token = newDispatchToken(events)
		if publish != nil {
			if err := publish(token); err != nil {
				return err
			}
		}
		return appendJSON(changeDir, run.entry(DispatchActionStart, nowISO(), token))
	})
	return token, err
}

// NewDispatchToken prepares a token for a pane delivery whose verification and
// history start will happen after the token is saved to the dispatch record.
func NewDispatchToken(changeDir string) (string, error) {
	events, err := readDispatchHistory(changeDir)
	if err != nil {
		return "", err
	}
	return newDispatchToken(events), nil
}

// DispatchStartWithToken appends a verified pane start with a prepared token.
func DispatchStartWithToken(changeDir string, run DispatchRun, token string) error {
	if token == "" {
		return fmt.Errorf("missing dispatch run token")
	}
	return withDispatchLock(changeDir, func() error {
		events, err := readDispatchHistory(changeDir)
		if err != nil {
			return err
		}
		for _, event := range events {
			if event.Run == token {
				return fmt.Errorf("dispatch run token %q already exists", token)
			}
		}
		return appendJSON(changeDir, run.entry(DispatchActionStart, nowISO(), token))
	})
}

// DispatchEnd targets the CLI run identified by token or, with an empty token
// on the native rung, the stage's latest native start. A closed run is a no-op.
func DispatchEnd(changeDir string, run DispatchRun, token, state string, endTS time.Time) (bool, error) {
	if token == "" && run.Rung != dispatchNativeRung {
		return false, nil
	}
	appended := false
	err := withDispatchLock(changeDir, func() error {
		events, err := readDispatchHistory(changeDir)
		if err != nil {
			return err
		}
		start, found := openDispatchStart(events, run, token)
		if !found {
			return nil
		}
		end := endTS.UTC().Truncate(time.Second)
		entry := start.DispatchRun.entry(DispatchActionEnd, end.Format(time.RFC3339), start.Run)
		entry["state"] = state
		entry["duration_s"] = max(0, int64(end.Sub(start.Ts)/time.Second))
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

func (run DispatchRun) entry(action, ts, token string) map[string]interface{} {
	entry := map[string]interface{}{
		"ts": ts, "event": dispatchEvent, "stage": run.Stage, "action": action,
		"rung": run.Rung, "kind": run.Kind, "run": token,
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

type dispatchHistoryEvent struct {
	DispatchRun
	Event, Action, Run string
	Ts                 time.Time
}

func readDispatchHistory(changeDir string) ([]dispatchHistoryEvent, error) {
	data, err := os.ReadFile(filepath.Join(changeDir, historyName))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read history file: %w", err)
	}
	var events []dispatchHistoryEvent
	for line := range bytes.Lines(data) {
		var event dispatchHistoryEvent
		if json.Unmarshal(line, &event) == nil && event.Event == dispatchEvent && !event.Ts.IsZero() {
			events = append(events, event)
		}
	}
	return events, nil
}

func newDispatchToken(events []dispatchHistoryEvent) string {
	used := make(map[string]bool, len(events))
	for _, event := range events {
		used[event.Run] = true
	}
	for {
		var random [4]byte
		rand.Read(random[:])
		token := hex.EncodeToString(random[:])
		if !used[token] {
			return token
		}
	}
}

func openDispatchStart(events []dispatchHistoryEvent, run DispatchRun, token string) (dispatchHistoryEvent, bool) {
	closed := make(map[string]bool)
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		if event.Stage != run.Stage || event.Rung != run.Rung || (token != "" && event.Run != token) {
			continue
		}
		switch event.Action {
		case DispatchActionEnd:
			closed[event.Run] = true
		case DispatchActionStart:
			return event, event.Run != "" && !closed[event.Run]
		}
	}
	return dispatchHistoryEvent{}, false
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
