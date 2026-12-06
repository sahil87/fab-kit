package pane

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	rkBinary       = "hexokit"
	rkReadyTimeout = 20
	rkReadyMinCols = 80
	rkReadyMinRows = 20

	rkHelpDeadline    = 5 * time.Second
	rkAwaitDeadline   = rkReadyTimeout*time.Second + 5*time.Second
	rkSendDeadline    = 30 * time.Second
	rkCaptureDeadline = 5 * time.Second
	rkKillDeadline    = 5 * time.Second

	rkReasonDraftPresent = "draft_present"
	rkReasonGone         = "gone"

	rkReportReady     = "ready"
	rkReportParked    = "parked"
	rkReportSettled   = "settled"
	rkReportRunning   = "running"
	rkReportNarrow    = "narrow"
	rkReportDelivered = "delivered"
	rkReportKilled    = "killed"
)

// DispatchRKLockBudget covers a help probe, the longest operation under a
// dispatch record lock, and any failure capture, including pipe drain time.
const DispatchRKLockBudget = rkHelpDeadline +
	max(rkAwaitDeadline+rkCaptureDeadline, rkSendDeadline+rkCaptureDeadline, rkKillDeadline) +
	3*subprocessOutputGrace

// RKAvailability is the installed hexokit's ability to drive pane dispatch.
type RKAvailability string

const (
	RKAvailable RKAvailability = "available"
	RKNotFound  RKAvailability = "hexokit not found"
	RKTooOld    RKAvailability = "hexokit too old (hexokit mux send lacks " + rkReasonDraftPresent + ")"
)

// Err returns the diagnostic shared by explicit pane commands.
func (a RKAvailability) Err() error {
	const headless = "For a headless launch, use `fab dispatch start <change> <stage> --headless` or `fab dispatch restart <change> <stage> --headless`."
	switch a {
	case RKAvailable:
		return nil
	case RKNotFound:
		return fmt.Errorf("%s. Install HexoKit with `brew install hexokit`. %s", a, headless)
	default:
		return fmt.Errorf("%s. Upgrade HexoKit with `brew upgrade hexokit`. %s", a, headless)
	}
}

// runRKCommand is the subprocess seam for pane mechanics and the help probe.
var runRKCommand = RunCmdContext

func runRK(limit time.Duration, args ...string) (string, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	out, stderr, err := runRKCommand(ctx, rkBinary, args...)
	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	return out, stderr, err
}

var rkCapability = sync.OnceValue(probeRKCapability)

// RKCapability probes the installed binary once per process.
func RKCapability() RKAvailability {
	return rkCapability()
}

func probeRKCapability() RKAvailability {
	if _, err := exec.LookPath(rkBinary); err != nil {
		return RKNotFound
	}
	out, _, err := runRK(rkHelpDeadline, "mux", "send", "--help")
	words := strings.FieldsFunc(out, func(r rune) bool {
		return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if err != nil || !slices.Contains(words, rkReasonDraftPresent) {
		return RKTooOld
	}
	return RKAvailable
}

// rkMuxArgs places the server flag after the target for every mux operation.
// The await verb's leading --ready option is part of its command prefix.
func rkMuxArgs(command []string, paneID, server string, flags ...string) []string {
	args := append([]string{"mux"}, command...)
	args = append(args, paneID)
	return append(args, WithServer(server, flags...)...)
}

type rkResult struct {
	Report string `json:"report"`
	Detail string `json:"detail"`
}

type rkFailure struct {
	Message string `json:"message"`
	Reason  string `json:"reason"`
}

func (f *rkFailure) Error() string {
	if f.Reason == "" {
		return f.Message
	}
	return fmt.Sprintf("%s (%s)", f.Message, f.Reason)
}

type rkEnvelope struct {
	OK     *bool      `json:"ok"`
	Result rkResult   `json:"result"`
	Error  *rkFailure `json:"error"`
}

// runRKMuxJSON honors hexokit's JSON error even when the child exits nonzero.
// An inconsistent or unreadable envelope is an operational error.
func runRKMuxJSON(limit time.Duration, args []string) (rkResult, error) {
	out, stderr, runErr := runRK(limit, args...)
	var env rkEnvelope
	valid := json.Unmarshal([]byte(out), &env) == nil && env.OK != nil
	if runErr == nil && valid && *env.OK && env.Error == nil && env.Result.Report != "" {
		return env.Result, nil
	}
	if !rkCommandTimedOut(runErr) && valid && !*env.OK && env.Error != nil && env.Error.Message != "" {
		return rkResult{}, env.Error
	}

	if len(stderr) == 0 {
		stderr = []byte(out)
	}
	if runErr != nil {
		return rkResult{}, StderrError(fmt.Errorf("hexokit %s: %w", args[1], runErr), stderr)
	}
	return rkResult{}, StderrError(fmt.Errorf("hexokit %s returned an unreadable JSON response", args[1]), stderr)
}

// A deadline or a pipe-drain timeout can interrupt a receipt after the
// subprocess has already acted on the pane.
func rkCommandTimedOut(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, exec.ErrWaitDelay)
}
