package pane

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"unicode"
)

const (
	rkBinary       = "rk"
	rkReadyTimeout = 20
	rkReadyMinCols = 80
	rkReadyMinRows = 20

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

// RKAvailability is the installed rk's ability to drive pane dispatch.
type RKAvailability string

const (
	RKAvailable RKAvailability = "available"
	RKNotFound  RKAvailability = "rk not found"
	RKTooOld    RKAvailability = "rk too old (rk mux send lacks " + rkReasonDraftPresent + ")"
)

// Err returns the diagnostic shared by explicit pane commands.
func (a RKAvailability) Err() error {
	switch a {
	case RKAvailable:
		return nil
	case RKNotFound:
		return fmt.Errorf("%s; install HexoKit with `brew install hexokit` or choose headless dispatch with `--headless`", a)
	default:
		return fmt.Errorf("%s; upgrade HexoKit with `brew upgrade hexokit` or choose headless dispatch with `--headless`", a)
	}
}

// runRK is the subprocess seam for pane mechanics and the help probe.
var runRK = func(args ...string) (string, []byte, error) {
	return RunCmd(rkBinary, args...)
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
	out, _, err := runRK("mux", "send", "--help")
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

// runRKMuxJSON honors rk's JSON error even when the child exits nonzero.
// An inconsistent or unreadable envelope is an operational error.
func runRKMuxJSON(args []string) (rkResult, error) {
	out, stderr, runErr := runRK(args...)
	var env rkEnvelope
	valid := json.Unmarshal([]byte(out), &env) == nil && env.OK != nil
	if valid && !*env.OK && env.Error != nil && env.Error.Message != "" {
		return rkResult{}, env.Error
	}
	if runErr != nil {
		if len(stderr) == 0 {
			stderr = []byte(out)
		}
		return rkResult{}, StderrError(fmt.Errorf("rk %s: %w", args[1], runErr), stderr)
	}
	if valid && *env.OK && env.Error == nil && env.Result.Report != "" {
		return env.Result, nil
	}
	if len(stderr) == 0 {
		stderr = []byte(out)
	}
	return rkResult{}, StderrError(fmt.Errorf("rk %s returned an unreadable JSON response", args[1]), stderr)
}
