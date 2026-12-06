package setupcheck

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
)

// ProbeEnvironment reports the machine facts the config's viability depends
// on: $TMUX presence (the pane-rung viability signal, classified with
// internal/dispatch's TmuxAvailability enum — presence/absence only, the same
// resolution `fab dispatch resolve` uses; a reachability upgrade is dispatch start's
// job) and the PATH presence of the pipeline's helper tools. gh/yq absence is
// Warn (pipeline tooling). hexokit absence is Info because native and headless
// dispatch can run without it. ProbeDispatchMode evaluates the pane rung.
func ProbeEnvironment(lookPath LookPathFunc, tmuxEnv string) []Finding {
	var findings []Finding

	if tmuxEnv != "" {
		findings = append(findings, Finding{
			Check: "environment", Severity: OK, Subject: "tmux",
			Detail: fmt.Sprintf("$TMUX is set (tmux %s)", dispatch.TmuxAvailable),
		})
	} else {
		findings = append(findings, Finding{
			Check: "environment", Severity: Info, Subject: "tmux",
			Detail: fmt.Sprintf("$TMUX is not set (tmux %s) — pane-mode dispatch is not viable from here", dispatch.TmuxAbsent),
		})
	}

	for _, tool := range []struct {
		name     string
		severity Severity
		note     string
	}{
		{"gh", Warn, "needed by the ship/review-pr stages"},
		{"yq", Warn, "needed by kit scripts and skills"},
		{"hexokit", Info, "required for pane dispatch"},
	} {
		if path, err := lookPath(tool.name); err == nil {
			findings = append(findings, Finding{
				Check: "environment", Severity: OK, Subject: tool.name,
				Detail: fmt.Sprintf("%s found (%s)", tool.name, path),
			})
		} else {
			findings = append(findings, Finding{
				Check: "environment", Severity: tool.severity, Subject: tool.name,
				Detail: fmt.Sprintf("%s not found on PATH — %s", tool.name, tool.note),
			})
		}
	}
	return findings
}

// ProbeVersions reports the three version sources that can disagree — the
// running binary's version, the kit cache's VERSION file, and the project pin
// (fab/.fab-version) — and warns on any mismatch. Mismatches are WARN, never
// Fail: a triplet disagreement is a skew SIGNAL (the #573 bottle-skew class),
// not proof of breakage. A "dev"/empty binary version is reported but never
// compared (a dev build has no release tag to skew against); an empty pin
// (outside a fab repo) and an unresolvable kit dir simply drop their side of
// the comparison, the latter with an Info finding naming the cause.
func ProbeVersions(binaryVersion, kitDir, projectPin string) []Finding {
	kitVersion := ""
	var findings []Finding
	if kitDir == "" {
		findings = append(findings, Finding{
			Check: "versions", Severity: Info, Subject: "kit cache",
			Detail: "kit cache directory could not be resolved — kit version unknown",
		})
	} else {
		data, err := os.ReadFile(filepath.Join(kitDir, "VERSION"))
		if err != nil {
			findings = append(findings, Finding{
				Check: "versions", Severity: Info, Subject: "kit cache",
				Detail: fmt.Sprintf("kit cache VERSION unreadable at %s (%v)", kitDir, err),
			})
		} else {
			kitVersion = strings.TrimSpace(string(data))
		}
	}

	display := func(v string) string {
		if v == "" {
			return "(none)"
		}
		return v
	}
	findings = append(findings, Finding{
		Check: "versions", Severity: OK, Subject: "version triplet",
		Detail: fmt.Sprintf("binary %s, kit cache %s, project pin %s",
			display(binaryVersion), display(kitVersion), display(projectPin)),
	})

	// normalize strips a leading "v" so a v-prefixed tag and a bare semver
	// compare equal.
	normalize := func(v string) string { return strings.TrimPrefix(strings.TrimSpace(v), "v") }
	comparable := binaryVersion != "" && binaryVersion != "dev"
	if comparable && kitVersion != "" && normalize(binaryVersion) != normalize(kitVersion) {
		findings = append(findings, Finding{
			Check: "versions", Severity: Warn, Subject: "version skew",
			Detail: fmt.Sprintf("binary version %s does not match the kit cache version %s — possible bottle/install skew; verify the binary's behavior, not its version string",
				binaryVersion, kitVersion),
		})
	}
	if comparable && projectPin != "" && normalize(binaryVersion) != normalize(projectPin) {
		findings = append(findings, Finding{
			Check: "versions", Severity: Warn, Subject: "version skew",
			Detail: fmt.Sprintf("binary version %s does not match the project pin %s (fab/.fab-version) — run 'fab upgrade-repo' to reconcile",
				binaryVersion, projectPin),
		})
	}
	return findings
}

// ProbeDispatchMode checks whether the worker role's CLI and environment can
// satisfy the dispatch.mode preference. It uses the dispatch selector's descent
// reasons. A working descent is Warn and an unreachable ladder is Fail.
func ProbeDispatchMode(cfg *config.Config, tmuxEnv string) []Finding {
	preference := cfg.GetDispatchMode()

	answer, err := gig.Client{Stderr: io.Discard}.Who("", agent.GigRoleWorker, gig.Overrides{})
	if err != nil {
		return []Finding{{
			Check: "dispatch", Severity: Warn, Subject: "dispatch.mode",
			Detail: fmt.Sprintf("could not resolve the worker role through gig: %v", err),
		}}
	}
	tmux := dispatch.TmuxAbsent
	if tmuxEnv != "" {
		tmux = dispatch.TmuxAvailable
	}
	native := dispatch.NativeAvailabilityFor(answer.Can.Native, agent.HasNativeModel(answer.Model))
	hasStart := len(answer.Command.Start) > 0
	rk := dispatch.AutomaticPaneRK(preference, tmux, hasStart, pane.RKCapability)
	mode, reason, err := dispatch.SelectMode(false, false, false, false, preference,
		native, hasStart, answer.Can.Run, tmux, rk)
	switch {
	case err != nil:
		return []Finding{{
			Check: "dispatch", Severity: Fail, Subject: "dispatch.mode",
			Detail: fmt.Sprintf("dispatch.mode %q has no reachable rung for CLI %q: %v", preference, answer.CLI, err),
		}}
	case string(mode) != preference:
		return []Finding{{
			Check: "dispatch", Severity: Warn, Subject: "dispatch.mode",
			Detail: fmt.Sprintf("dispatch.mode %q would descend at dispatch time: %s", preference, reason),
		}}
	default:
		return []Finding{{
			Check: "dispatch", Severity: OK, Subject: "dispatch.mode",
			Detail: fmt.Sprintf("dispatch.mode %q is viable (%s)", preference, reason),
		}}
	}
}
