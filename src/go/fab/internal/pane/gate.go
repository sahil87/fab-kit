package pane

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Readiness is the classification printed by fab dispatch ready.
type Readiness string

const (
	ReadyReady   Readiness = rkReportReady
	ReadyBooting Readiness = "booting"
	ReadyParked  Readiness = rkReportParked
)

const (
	SnippetLines = 20
	captureLines = 50

	rkReasonSubmitUnverified = "submit_unverified"
	rkReasonComposerChanged  = "composer_changed"
	rkReasonStagedSendFailed = "staged_send_failure"
)

// DeliveryOutcome describes what hexokit's receipt establishes about submission.
type DeliveryOutcome string

const (
	DeliveryDelivered    DeliveryOutcome = rkReportDelivered
	DeliveryUnverified   DeliveryOutcome = rkReasonSubmitUnverified
	DeliveryNotSubmitted DeliveryOutcome = "not submitted"
	DeliveryFailed       DeliveryOutcome = "error"
)

// Gate probes and delivers to a pane on one tmux server.
type Gate struct{ server string }

func NewGate(server string) *Gate { return &Gate{server: server} }

var gateCurrentCommand = CurrentCommand

// Probe classifies a pane and captures the screen for non-ready reports.
func (g *Gate) Probe(paneID string) (Readiness, string, error) {
	command, err := gateCurrentCommand(g.server, paneID)
	if err != nil {
		return "", "", err
	}
	if IsShellCommand(command) {
		snippet, err := g.captureSnippet(paneID)
		if err != nil {
			return "", "", err
		}
		return ReadyBooting, snippet, nil
	}

	args := rkMuxArgs([]string{"await", "--ready"}, paneID, g.server, "--timeout", strconv.Itoa(rkReadyTimeout), "--json")
	result, err := runRKMuxJSON(rkAwaitDeadline, args)
	state, err := classifyReadiness(paneID, result, err)
	if state == ReadyReady {
		return state, "", nil
	}
	var missing *PaneNotFoundError
	if errors.As(err, &missing) {
		return "", "", err
	}

	snippet, captureErr := g.captureSnippet(paneID)
	if err != nil {
		return "", snippet, err
	}
	if captureErr != nil {
		return "", "", captureErr
	}
	return state, snippet, nil
}

func classifyReadiness(paneID string, result rkResult, err error) (Readiness, error) {
	if err != nil {
		var failure *rkFailure
		if errors.As(err, &failure) {
			switch failure.Reason {
			case rkReasonGone:
				return "", &PaneNotFoundError{Pane: paneID}
			case rkReasonDraftPresent:
				return ReadyParked, nil
			}
		}
		return "", err
	}

	switch result.Report {
	case rkReportReady:
		return ReadyReady, nil
	case rkReportParked, rkReportSettled:
		return ReadyParked, nil
	case rkReportRunning:
		return ReadyBooting, nil
	case rkReportNarrow:
		return "", fmt.Errorf("pane %s is %s, below hexokit's %[3]dx%[4]d readiness floor. Widen the pane and re-probe, or set dispatch.min_cols / dispatch.min_rows to %[3]d / %[4]d so the worker opens in its own sized window", paneID, result.Detail, rkReadyMinCols, rkReadyMinRows)
	default:
		return "", fmt.Errorf("hexokit await returned unknown report %q", result.Report)
	}
}

// CheckTakeover refuses delivery while the pane's foreground is a shell.
func (g *Gate) CheckTakeover(paneID string) (string, error) {
	command, err := gateCurrentCommand(g.server, paneID)
	if err != nil || !IsShellCommand(command) {
		return "", err
	}
	snippet, _ := g.captureSnippet(paneID)
	return snippet, fmt.Errorf("pane is %s, not ready", ReadyBooting)
}

// Deliver sends the pointer once. Callers check takeover before publishing
// their record and use the receipt to decide whether to roll it back.
func (g *Gate) Deliver(paneID, pointer string) (DeliveryOutcome, string, error) {
	args := rkMuxArgs([]string{"send"}, paneID, g.server, "--force", "--json", pointer)
	result, err := runRKMuxJSON(rkSendDeadline, args)
	if err == nil {
		if result.Report == rkReportDelivered {
			return DeliveryDelivered, "", nil
		}
		err = fmt.Errorf("hexokit send returned unknown report %q", result.Report)
	}

	snippet, _ := g.captureSnippet(paneID)
	var failure *rkFailure
	hasReceipt := errors.As(err, &failure)
	switch {
	case rkCommandTimedOut(err), hasReceipt && failure.Reason == rkReasonSubmitUnverified:
		return DeliveryUnverified, snippet, fmt.Errorf("%w\nthe prompt may have been submitted; inspect the pane before any resend", err)
	case !hasReceipt:
		return DeliveryFailed, snippet, err
	case failure.Reason == rkReasonComposerChanged || failure.Reason == rkReasonStagedSendFailed:
		err = fmt.Errorf("%w\nthe pointer may still be staged in the input", err)
	}
	return DeliveryNotSubmitted, snippet, err
}

func (g *Gate) captureSnippet(paneID string) (string, error) {
	capture, err := Capture(g.server, paneID, captureLines)
	if err != nil {
		return "", err
	}
	return Snippet(capture), nil
}

// Snippet returns the trailing SnippetLines of a capture, for the evidence a
// non-`ready` report and a failed delivery carry.
//
// Trailing blank lines are dropped FIRST: tmux pads a capture to the pane's full
// height, so a dialog drawn near the top of a tall pane sits above twenty empty
// lines and a raw tail would report a blank screen for exactly the case the
// snippet exists to show. Padding is not content, and the snippet's whole job is
// to show the sequencer what is holding the input.
//
// A non-empty snippet is newline-TERMINATED here rather than at each print site:
// it is whole lines, and every caller writes it as the last thing on its stream,
// so an unterminated tail would leave the shell prompt sitting on the evidence.
// An empty snippet stays empty — a lone newline would be a blank line reporting
// nothing.
func Snippet(capture string) string {
	trimmed := string(Tail([]byte(strings.TrimRight(capture, " \t\r\n")), SnippetLines))
	if trimmed == "" {
		return ""
	}
	return trimmed + "\n"
}

// Tail returns the last n lines of data (Go-side, no external `tail`). n <= 0
// returns the whole content unchanged. A trailing newline is treated as a line
// terminator, not an empty final line, so `Tail(data, 1)` on "a\nb\n" yields
// "b\n".
func Tail(data []byte, n int) []byte {
	if n <= 0 || len(data) == 0 {
		return data
	}
	s := string(data)
	// Split off a single trailing newline so it doesn't count as a blank line.
	trailing := ""
	if strings.HasSuffix(s, "\n") {
		trailing = "\n"
		s = s[:len(s)-1]
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return data
	}
	return []byte(strings.Join(lines[len(lines)-n:], "\n") + trailing)
}
