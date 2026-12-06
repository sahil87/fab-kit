// Package pane manages tmux pane creation, identity reads, and hexokit mux calls.
package pane

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
)

// AgentStateOption is the tmux pane user option that carries an agent's
// lifecycle state, written by HexoKit's `hexokit agent setup` global agent-harness
// hooks and read by the fab pane commands. The name follows HexoKit's
// @rk_<scope>_<name> scheme (scope encoded in the name because tmux format
// expansion walks pane → window → session → global). Its value is
// "<state>:<epoch_seconds>[:<pid>]" where state is one of the AgentState*
// constants below; the optional pid segment is validated and ignored by fab
// (see parseAgentState). fab is a pure CONSUMER of this convention — it never
// writes the option (HexoKit owns the schema); it reads it with plain tmux
// commands, so there is no dependency on HexoKit software being installed.
const AgentStateOption = "@rk_pane_agent_state"

// LegacyAgentStateOption is the pre-scope-prefix name of AgentStateOption.
// Hook generations installed before HexoKit's rename write only this name,
// and HexoKit dual-writes both during its deprecation window, so readers
// consult it only when AgentStateOption is unset on the pane. Dropping this
// fallback is a follow-up sequenced after HexoKit removes its own legacy
// reads.
const LegacyAgentStateOption = "@rk_agent_state"

// Agent lifecycle states carried by AgentStateOption:
//   - active  — turn in progress
//   - waiting — blocked on a human (permission prompt / menu / elicitation)
//   - idle    — turn complete
//
// An absent option, an unknown token, or a value without a parseable epoch
// suffix is treated as unknown (no state).
const (
	AgentStateActive  = "active"
	AgentStateWaiting = "waiting"
	AgentStateIdle    = "idle"
)

// WithServer prepends "-L <server>" to a tmux argument list when server is
// non-empty, and returns args unchanged otherwise. Callers use this to build
// the argv for `exec.Command("tmux", ...)` so the --server/-L CLI flag is
// plumbed through to every tmux invocation. The input args slice is never
// mutated; a new slice is allocated when a prefix is added.
//
// Exported (rather than unexported as originally drafted) so that the
// `cmd/fab` package — which owns the pane subcommand wiring — shares the
// single canonical argv builder instead of duplicating the logic.
func WithServer(server string, args ...string) []string {
	if server == "" {
		return args
	}
	return append([]string{"-L", server}, args...)
}

// RunCmd executes an external command, capturing stdout and stderr
// separately. Returns the raw stdout string (untrimmed — callers that need
// trimming do it themselves, so capture-style output is never altered), the
// raw stderr bytes, and the exec error. It is the single subprocess-capture
// pattern for any child command (tmux, git, wt), so call sites stop
// discarding the child's diagnostic.
func RunCmd(name string, args ...string) (string, []byte, error) {
	return RunCmdContext(context.Background(), name, args...)
}

// Limit waits on pipes inherited by descendants after the child exits or
// cancellation kills it. Unbounded calls keep their usual output behavior.
const subprocessOutputGrace = time.Second

// RunCmdContext is RunCmd with a caller-supplied context (via
// exec.CommandContext) for callers that must bound the subprocess — a
// deadline/cancel kills the child and surfaces as the returned error. The
// capture shape is identical to RunCmd, which stays the unbounded default;
// the policy (timeout value) belongs to the caller, not this package.
func RunCmdContext(ctx context.Context, name string, args ...string) (string, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if _, bounded := ctx.Deadline(); bounded {
		cmd.WaitDelay = subprocessOutputGrace
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.Bytes(), err
}

// StderrError enriches err with the trimmed child stderr when present, so a
// subprocess failure surfaces the child's diagnostic (the self-correction
// signal for agent-facing CLI output) instead of a bare "exit status 1".
// Returns err unchanged when stderr is empty; the original error remains
// unwrappable via errors.Is/As.
func StderrError(err error, stderr []byte) error {
	msg := strings.TrimSpace(string(stderr))
	if msg == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, msg)
}

// IsPaneMissing reports whether tmux stderr indicates a missing pane (as
// opposed to other tmux failures such as a dead server or socket error).
// Matching is case-insensitive substring, mirroring tmux's "can't find pane"
// / "no such pane" wording in tmux and hexokit diagnostics.
func IsPaneMissing(stderr []byte) bool {
	s := strings.ToLower(string(stderr))
	return strings.Contains(s, "can't find pane") ||
		strings.Contains(s, "no such pane") ||
		(strings.Contains(s, "pane") && strings.Contains(s, "not found"))
}

// PaneNotFoundError reports a missing tmux pane.
type PaneNotFoundError struct {
	Pane string
}

func (e *PaneNotFoundError) Error() string {
	return fmt.Sprintf("pane %s not found", e.Pane)
}

// ValidatePane checks that a tmux pane exists and that the argument is its
// exact pane ID, via a single targeted probe:
//
//	tmux display-message -t <pane> -p '#{pane_id}'
//
// comparing the probe output to the argument. The comparison preserves
// ID-exactness: `-t` accepts the full tmux target grammar (window names,
// session:win.pane), but any such target resolves to a real pane ID that
// differs from the argument and is rejected — matching the previous
// `list-panes -a` exact-ID semantics without the O(server) enumeration.
//
// Error-path equivalence (verified on tmux 3.6a): a missing pane yields the
// same "pane <id> not found" error — on tmux ≥3.6 display-message exits 0
// with empty output for a missing pane (caught by the comparison); older
// tmux errors with "can't find pane" stderr (caught by the mapping). A dead
// server still fails with exit 1, now carrying tmux's connection diagnostic.
// If server is non-empty, the tmux invocation is scoped via `-L <server>`.
func ValidatePane(paneID, server string) error {
	out, stderr, err := RunCmd("tmux", WithServer(server, "display-message", "-t", paneID, "-p", "#{pane_id}")...)
	return validatePaneResult(paneID, out, stderr, err)
}

// validatePaneResult is the pure decision half of ValidatePane: it maps the
// probe's (stdout, stderr, exec error) to the validation outcome. Extracted
// for unit-testability without a tmux server.
func validatePaneResult(paneID, out string, stderr []byte, err error) error {
	if err != nil {
		if IsPaneMissing(stderr) {
			return &PaneNotFoundError{Pane: paneID}
		}
		return StderrError(fmt.Errorf("tmux display-message: %w", err), stderr)
	}
	if strings.TrimSpace(out) != paneID {
		return &PaneNotFoundError{Pane: paneID}
	}
	return nil
}

// Capture returns hexokit's raw capture bytes for the named pane.
func Capture(server, paneID string, lines int) (string, error) {
	args := rkMuxArgs([]string{"capture"}, paneID, server, "--raw", "-l", strconv.Itoa(lines))
	out, stderr, err := runRK(rkCaptureDeadline, args...)
	if err != nil {
		return "", StderrError(fmt.Errorf("hexokit capture for pane %s: %w", paneID, err), stderr)
	}
	return out, nil
}

// shellCommands is the fixed set of shell names IsShellCommand matches
// (basename, case-sensitive). It covers every common login shell; reading
// tmux's default-shell option to extend it was considered and deferred
// (intake open question — extend on demand).
var shellCommands = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true,
	"ksh": true, "tcsh": true, "csh": true, "nu": true,
}

// IsShellCommand reports whether the foreground command's basename is a known shell.
func IsShellCommand(cmd string) bool {
	if cmd == "" {
		return false
	}
	return shellCommands[filepath.Base(cmd)]
}

// CurrentCommandArgs returns the tmux display-message argv that reads a
// pane's FOREGROUND command (`#{pane_current_command}`) — who owns the pane's
// tty right now. When server is non-empty the argv is prefixed with
// `-L <server>`.
func CurrentCommandArgs(server, paneID string) []string {
	return WithServer(server, "display-message", "-p", "-t", paneID, "#{pane_current_command}")
}

// CurrentCommand returns the foreground command used by the dispatch takeover check.
func CurrentCommand(server, paneID string) (string, error) {
	out, stderr, err := RunCmd("tmux", CurrentCommandArgs(server, paneID)...)
	if err != nil {
		return "", StderrError(fmt.Errorf("pane %s: %w", paneID, err), stderr)
	}
	return strings.TrimSpace(out), nil
}

// GetPanePID returns the shell PID of a tmux pane. If server is non-empty, the
// tmux invocation is scoped to that server via `-L <server>`.
func GetPanePID(paneID, server string) (int, error) {
	out, err := exec.Command("tmux", WithServer(server, "display-message", "-t", paneID, "-p", "#{pane_pid}")...).Output()
	if err != nil {
		return 0, fmt.Errorf("tmux display-message: %w", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, fmt.Errorf("parsing pane PID: %w", err)
	}
	return pid, nil
}

// LivePanePID reads the pane's identity, process state, and shell PID together.
// A pane retained by remain-on-exit has no live process to hand work to.
func LivePanePID(paneID, server string) (int, error) {
	out, stderr, err := RunCmd("tmux", WithServer(server, "display-message", "-p", "-t", paneID,
		"#{pane_id} #{pane_dead} #{pane_pid}")...)
	if err != nil {
		return 0, StderrError(fmt.Errorf("read live pane %s: %w", paneID, err), stderr)
	}
	return parseLivePanePID(paneID, out)
}

func parseLivePanePID(paneID, output string) (int, error) {
	fields := strings.Fields(output)
	if len(fields) != 3 || fields[0] != paneID || fields[1] != "0" {
		return 0, fmt.Errorf("tmux did not report a live process and PID for pane %s", paneID)
	}
	pid, err := strconv.Atoi(fields[2])
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("invalid PID %q for live pane %s", fields[2], paneID)
	}
	return pid, nil
}

// listPanePIDsTimeout bounds the server-wide pane-pid enumeration (the
// operator tick's per-tick fingerprint fetch) — the same bounded posture the
// track probe runner applies to its subprocesses.
const listPanePIDsTimeout = 10 * time.Second

// panePIDsRunner is the injectable subprocess seam for ListPanePIDs (the
// runRK precedent): argv-only tmux, never a shell string, bounded by
// listPanePIDsTimeout.
var panePIDsRunner = func(server string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listPanePIDsTimeout)
	defer cancel()
	out, _, err := RunCmdContext(ctx, "tmux", WithServer(server, "list-panes", "-a", "-F", "#{pane_id} #{pane_pid}")...)
	return out, err
}

// ListPanePIDs returns every pane's shell pid on the server, keyed by pane id
// — ONE batched `tmux list-panes -a -F '#{pane_id} #{pane_pid}'` call (the
// operator tick's per-tick fingerprint snapshot: O(1) subprocesses regardless
// of fleet size). If server is non-empty,
// the tmux invocation is scoped to that server via `-L <server>`.
func ListPanePIDs(server string) (map[string]int, error) {
	out, err := panePIDsRunner(server)
	if err != nil {
		return nil, fmt.Errorf("tmux list-panes: %w", err)
	}
	return parsePanePIDLines(out), nil
}

// parsePanePIDLines parses `<pane_id> <pane_pid>` lines into the pid map.
// Malformed lines are skipped — a partial map degrades those panes to
// "unreadable", which the fingerprint rule treats as not-a-mismatch.
func parsePanePIDLines(output string) map[string]int {
	pids := map[string]int{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		id, pidStr, found := strings.Cut(line, " ")
		if !found || id == "" {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(pidStr))
		if err != nil {
			continue
		}
		pids[id] = pid
	}
	return pids
}

// FindMainWorktreeRoot returns the main worktree root by parsing
// `git worktree list --porcelain`. Derives the root from one of the
// provided pane CWDs so the command works even outside the repo.
func FindMainWorktreeRoot(cwds []string) string {
	for _, cwd := range cwds {
		out, err := exec.Command("git", "-C", cwd, "worktree", "list", "--porcelain").Output()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(line, "worktree ") {
				return strings.TrimPrefix(line, "worktree ")
			}
		}
	}
	return ""
}

// GitWorktreeRoot returns the git worktree root for a given path.
func GitWorktreeRoot(dir string) (string, error) {
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// WorktreeDisplayPath computes the display path for a worktree.
// Main worktree shows "(main)", others show path relative to main's parent.
func WorktreeDisplayPath(wtRoot, mainRoot string) string {
	if mainRoot != "" && wtRoot == mainRoot {
		return "(main)"
	}
	if mainRoot != "" {
		parent := filepath.Dir(mainRoot)
		rel, err := filepath.Rel(parent, wtRoot)
		if err == nil {
			return rel + "/"
		}
	}
	return filepath.Base(wtRoot) + "/"
}

// ReadFabCurrent reads .fab-status.yaml symlink and returns (displayName, folderName).
func ReadFabCurrent(wtRoot string) (string, string) {
	symlinkPath := filepath.Join(wtRoot, ".fab-status.yaml")
	target, err := os.Readlink(symlinkPath)
	if err != nil {
		return "(no change)", ""
	}
	folderName := resolve.ExtractFolderFromSymlink(target)
	if folderName == "" {
		return "(no change)", ""
	}
	return folderName, folderName
}

// parseAgentState parses the raw value of the agent-state pane option
// ("<state>:<epoch_seconds>[:<pid>]") into its state token and epoch. The
// value has exactly two or three colon-separated segments: a state token in
// {active, waiting, idle}, an integer epoch, and — written by current HexoKit
// hooks — an optional positive-integer pid of the agent process. fab does not
// consume the pid (PID-liveness reconciliation is hexokit's), but per HexoKit's
// contract a malformed value is WHOLLY unknown, so the segment is validated
// when present. It returns ok=false for an empty value, any other segment
// count, a non-integer epoch, a non-positive or non-integer pid, or an
// unknown state token — every "unknown" case collapses to ok=false so callers
// render a single unknown sentinel. Pure (no tmux), so the grammar is
// unit-testable without a tmux server.
func parseAgentState(raw string) (state string, epoch int64, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0, false
	}
	parts := strings.Split(raw, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return "", 0, false
	}
	state = parts[0]
	switch state {
	case AgentStateActive, AgentStateWaiting, AgentStateIdle:
	default:
		return "", 0, false
	}
	epoch, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", 0, false
	}
	if len(parts) == 3 {
		pid, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || pid <= 0 {
			return "", 0, false
		}
	}
	return state, epoch, true
}

// AgentDisplayFromOption converts a raw agent-state option value into a
// display state and (for idle only) an idle-duration string. It returns
// ("", "") for the unknown case (unparseable / absent / unknown token), which
// callers map to the em-dash / JSON-null sentinel. Only the idle state
// carries a duration — active/waiting describe an in-progress state with no
// meaningful "idle for" measure, mirroring the pre-divestment active-has-no-
// duration semantics.
func AgentDisplayFromOption(raw string) (state, idleDuration string) {
	st, epoch, ok := parseAgentState(raw)
	if !ok {
		return "", ""
	}
	if st != AgentStateIdle {
		return st, ""
	}
	elapsed := time.Now().Unix() - epoch
	if elapsed < 0 {
		elapsed = 0
	}
	return AgentStateIdle, FormatIdleDuration(elapsed)
}

// AgentStateDurationFromOption converts a raw agent-state option value into
// the (state, state-duration) pair — the duration is the formatted age of the
// state's epoch for waiting AND idle ("" for active/unknown). It is the
// operator tick's candidates state_duration source on the internal (hexokit-less)
// enumeration path; the delegated hexokit path carries hexokit's agent_state_duration
// verbatim instead. idle_duration keeps its idle-only meaning
// (AgentDisplayFromOption) — this helper never feeds it.
func AgentStateDurationFromOption(raw string) (state, stateDuration string) {
	st, epoch, ok := parseAgentState(raw)
	if !ok || st == AgentStateActive {
		return st, ""
	}
	elapsed := time.Now().Unix() - epoch
	if elapsed < 0 {
		elapsed = 0
	}
	return st, FormatIdleDuration(elapsed)
}

// ReadAgentStateOption reads the raw agent-state pane user option for a
// single pane via `tmux [-L <server>] show-options -pv -t <pane>
// @rk_pane_agent_state`. The `-v` flag returns the bare value when the option is
// SET. An *unset* option is not an empty-stdout success: on tmux 3.6a
// `show-options -pv` for a missing option exits 1 with an error on stderr and
// no stdout. An unset option, missing pane, or dead server yields unknown.
// If server is non-empty, the invocation is scoped via `-L <server>`.
//
// An empty paneID returns "" (unknown) without touching tmux: `show-options
// -pv -t ""` would silently target the client's CURRENT pane, reading a
// wrong-pane state rather than failing — so the empty case is refused up front.
//
// Dual-read: the canonical AgentStateOption is read first; only when that read
// errors (unset) or yields an empty value is the identical read repeated for
// LegacyAgentStateOption. Two targeted `show-options -pv` calls are used rather
// than one `display-message -F` with both keys because `#{@opt}` format
// expansion walks pane → window → session → global — the scope leak HexoKit's
// rename exists to remove — while `show-options -p` reads the pane scope
// strictly and keeps the error→unknown mapping above. The second call fires
// only for legacy-hook and uninstrumented panes.
func ReadAgentStateOption(paneID, server string) string {
	if paneID == "" {
		return ""
	}
	if raw := readPaneOption(paneID, server, AgentStateOption); raw != "" {
		return raw
	}
	return readPaneOption(paneID, server, LegacyAgentStateOption)
}

// readPaneOption runs `tmux show-options -pv -t <pane> <option>` and returns
// the trimmed value, or "" on any error (unset option, missing pane, dead
// server). If server is non-empty, the invocation is scoped via `-L <server>`.
func readPaneOption(paneID, server, option string) string {
	out, _, err := RunCmd("tmux", WithServer(server, "show-options", "-pv", "-t", paneID, option)...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// FormatIdleDuration formats elapsed seconds into a human-readable duration.
// Uses floor division: <60s -> Ns, 60s-3599s -> Nm, >=3600s -> Nh. Formats
// the epoch-derived idle durations of the agent-state option readers.
func FormatIdleDuration(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%dm", seconds/60)
	}
	return fmt.Sprintf("%dh", seconds/3600)
}
