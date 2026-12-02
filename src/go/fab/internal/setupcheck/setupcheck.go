// Package setupcheck is the reusable probe layer behind `fab setup check` — a
// read-only environment doctor for fab's own setup state (config viability,
// CLI roster, dispatch-mode viability, version/bottle skew). It answers
// the questions fab-kit's `fab doctor` deliberately does not: `doctor` covers
// system prerequisites ("is this machine good enough to use fab-kit"), while
// this package diagnoses the setup state of an installed fab ("is the effective
// config viable against what is actually on this machine").
//
// Every probe is a pure-ish function returning STRUCTURED results (Findings
// plus roster rows) with its environment seams injected — lookPath, $TMUX, the
// kit-cache dir, and the config layers are all parameters (the
// internal/dispatch.SelectMode purity precedent) — so the whole package is
// table-testable and the interactive `fab setup` wizard consumes
// the same structs to filter its interview options without shelling out. The
// cobra command (cmd/fab/setup.go) owns only input wiring, rendering, and
// exit-code mapping.
//
// HARD INVARIANT: nothing here writes — no config mutation, no trust-store
// seeding, no agent/pane launches, no state files. Probes read config, run
// exec.LookPath, and read the kit cache's VERSION file.
package setupcheck

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/agent"
	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/shellparse"
)

// Severity is the seriousness of one probe finding. The exit-code contract
// rides on it: only Fail findings produce exit 1; Warn and Info never affect
// the exit code (a warnings-only report exits 0).
type Severity int

const (
	// OK is a passing check — rendered as a ✓ row, never counted against the run.
	OK Severity = iota
	// Info is an informational note (rk absent, unconfigured CLI missing,
	// kit cache unresolvable) — advisory only.
	Info
	// Warn is a real but non-breaking condition (unviable-but-descending
	// dispatch.mode, version skew, load-bearing override, gh/yq absent).
	Warn
	// Fail is a real problem — something the effective config names cannot
	// actually run. Any Fail finding makes the command exit 1.
	Fail
)

// String renders the severity for output and tests.
func (s Severity) String() string {
	switch s {
	case OK:
		return "ok"
	case Info:
		return "info"
	case Warn:
		return "warn"
	case Fail:
		return "fail"
	default:
		return fmt.Sprintf("severity(%d)", int(s))
	}
}

// Finding is one structured probe result: which probe area, how severe, what
// it concerns, and a human-readable explanation.
type Finding struct {
	Check    string // probe area: "clis", "environment", "versions", "dispatch", "config"
	Severity Severity
	Subject  string // CLI name, tool, or config key the finding is about
	Detail   string
}

// CLIProbe is one row of the CLI roster: the CLI's declared
// capabilities (presence grammar — "here is how", never "select this mode"),
// the executables its commands resolve to, and whether PATH has them.
type CLIProbe struct {
	Name        string
	Interactive bool // interactive_command declared (pane-capable grammar)
	Headless    bool // headless_command declared
	Native      bool // native capability declared
	// Executables are the distinct leading executable tokens resolved from the
	// CLI's commands (nested `sh -c '...'` forms unwrap to the CLI's
	// executable — agy/kimi, never sh). Missing is the subset not on PATH.
	Executables []string
	Missing     []string
	// Configured reports whether any role resolves to this CLI (a depth
	// knob or an agent.profiles.<role>.cli names it) — the line between a
	// Fail (configured but unrunnable) and an Info (inert built-in) finding.
	Configured bool
}

// Found reports whether every executable the CLI's commands need is on
// PATH. A CLI with no commands at all (a native-only user CLI) has
// nothing to look up and reads as found.
func (p CLIProbe) Found() bool { return len(p.Missing) == 0 }

// Report is the aggregated doctor output the command renders. Producers are
// the Probe* functions and Run; consumers are the doctor's renderer and the
// wizard's option filtering.
type Report struct {
	CLIs     []CLIProbe
	Findings []Finding
}

// Failures counts the failure-severity findings — the exit-1 driver.
func (r *Report) Failures() int { return r.countSeverity(Fail) }

// Warnings counts the warning-severity findings (never exit-affecting).
func (r *Report) Warnings() int { return r.countSeverity(Warn) }

// HasFailures reports whether the run found any real problem (exit 1).
func (r *Report) HasFailures() bool { return r.Failures() > 0 }

func (r *Report) countSeverity(s Severity) int {
	n := 0
	for _, f := range r.Findings {
		if f.Severity == s {
			n++
		}
	}
	return n
}

// LookPathFunc is the injectable PATH-resolution seam (production: exec.LookPath).
type LookPathFunc func(string) (string, error)

// LeadingExecutable resolves the executable a CLI command actually runs.
// The plain form's first word is the answer (`claude --model ...` → `claude`);
// a nested-shell wrapper (`sh -c 'agy -p "$(cat)"'`) recurses into the -c
// argument so the CLI's executable (`agy`) is resolved, never `sh` — the
// wrapper is fab's own stdin idiom, not the binary the user must install.
// Returns "" for an empty command (capability not declared).
func LeadingExecutable(command string) string {
	words := shellparse.Words(command)
	if len(words) == 0 {
		return ""
	}
	switch words[0] {
	case "sh", "bash", "env":
		// sh -c '<inner>' / bash -c '<inner>': the inner command's leading
		// executable is the real one. `env` gets the same treatment for the
		// user-defined command it prefixes.
		for i := 1; i < len(words); i++ {
			if words[i] == "-c" && i+1 < len(words) {
				return LeadingExecutable(words[i+1])
			}
			// env VAR=value prefixes carry no executable; skip assignments.
			if words[0] == "env" && strings.Contains(words[i], "=") && !strings.HasPrefix(words[i], "-") {
				continue
			}
			if !strings.HasPrefix(words[i], "-") {
				return words[i]
			}
		}
		return words[0]
	default:
		return words[0]
	}
}

// ProbeCLIs builds the CLI roster for the effective config: every
// resolvable CLI (built-ins ∪ project/system CLIs) with its declared
// capabilities and binary presence, plus a finding per CLI whose
// executables are missing — Fail when a role resolves to it (dispatch would
// break mid-pipeline), Info when it is an inert built-in nobody named. A
// configured-and-present CLI earns an OK finding, so the report shows the
// positive check alongside the roster table.
func ProbeCLIs(cfg *config.Config, lookPath LookPathFunc) ([]CLIProbe, []Finding) {
	configured := gigResolvedCLIs()

	var probes []CLIProbe
	var findings []Finding
	add := func(p CLIProbe, exes []string) {
		p.Configured = configured[p.Name].roles != ""
		for _, exe := range uniqueNonEmpty(exes) {
			p.Executables = append(p.Executables, exe)
			if _, err := lookPath(exe); err != nil {
				p.Missing = append(p.Missing, exe)
			}
		}
		probes = append(probes, p)
		findings = append(findings, cliFindings(p, configured[p.Name].roles)...)
	}

	inTable := make(map[string]bool)
	for _, name := range agent.CLINames(cfg) {
		inTable[name] = true
		prov, _ := agent.ResolveCLI(cfg, name)
		add(CLIProbe{
			Name:        name,
			Interactive: prov.InteractiveCommand != "",
			Headless:    prov.HeadlessCommand != "",
			Native:      prov.Native,
		}, []string{LeadingExecutable(prov.InteractiveCommand), LeadingExecutable(prov.HeadlessCommand)})
	}

	// A CLI only gig defines (~/.config/gig/clis/<name>.yaml) that a role resolves
	// to is absent from fab's legacy table; add it from gig's answer so its
	// missing binary is still flagged.
	var gigOnly []string
	for name := range configured {
		if !inTable[name] {
			gigOnly = append(gigOnly, name)
		}
	}
	sort.Strings(gigOnly)
	for _, name := range gigOnly {
		c := configured[name]
		add(CLIProbe{
			Name:        name,
			Interactive: len(c.start) > 0,
			Headless:    c.canRun,
			Native:      c.native,
		}, []string{firstWord(c.start), firstWord(c.run)})
	}
	return probes, findings
}

func firstWord(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	return argv[0]
}

func uniqueNonEmpty(in []string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// cliFindings is the finding a probed CLI earns: Fail when a role resolves to a
// CLI whose binary is missing, Info when it is inert, OK when configured and present.
func cliFindings(p CLIProbe, roles string) []Finding {
	switch {
	case len(p.Missing) > 0 && p.Configured:
		return []Finding{{
			Check:    "clis",
			Severity: Fail,
			Subject:  p.Name,
			Detail: fmt.Sprintf("CLI %q (named by %s) is not runnable: executable %s not found on PATH",
				p.Name, roles, strings.Join(p.Missing, ", ")),
		}}
	case len(p.Missing) > 0:
		return []Finding{{
			Check:    "clis",
			Severity: Info,
			Subject:  p.Name,
			Detail: fmt.Sprintf("CLI %q executable %s not found on PATH (not configured — inert until a gig role resolves to it)",
				p.Name, strings.Join(p.Missing, ", ")),
		}}
	case p.Configured:
		detail := fmt.Sprintf("CLI %q (named by %s): %s on PATH",
			p.Name, roles, strings.Join(p.Executables, ", "))
		if len(p.Executables) == 0 {
			// Native-only cli: no commands declared, so there is
			// nothing to resolve on PATH — say so instead of rendering an
			// empty executable list.
			detail = fmt.Sprintf("CLI %q (named by %s): no commands declared — nothing to check on PATH",
				p.Name, roles)
		}
		return []Finding{{Check: "clis", Severity: OK, Subject: p.Name, Detail: detail}}
	}
	return nil
}

// resolvedCLI is what gig's answers say about one CLI that a shipped role
// resolves to.
type resolvedCLI struct {
	roles      string // "gig role(s): review, worker"
	start, run []string
	canRun     bool
	native     bool
}

// gigResolvedCLIs maps each CLI gig resolves a shipped role to → its roles and
// capabilities. It is the RESOLVED view — presets, hooks and repo files included
// — because gig answers it; the retired agent.* and clis keys play no part. A
// role gig cannot answer is skipped.
func gigResolvedCLIs() map[string]resolvedCLI {
	client := gig.Client{Stderr: io.Discard}
	roles := make(map[string][]string)
	out := make(map[string]resolvedCLI)
	for _, role := range []string{agent.GigRoleSession, agent.GigRoleWorker, agent.GigRoleReview, agent.GigRoleQuick} {
		answer, err := client.Who("", role, gig.Overrides{})
		if err != nil || answer.CLI == "" {
			continue
		}
		roles[answer.CLI] = append(roles[answer.CLI], role)
		out[answer.CLI] = resolvedCLI{
			start: answer.Command.Start, run: answer.Command.Run,
			canRun: answer.Can.Run, native: answer.Can.Native,
		}
	}
	for name, rs := range roles {
		sort.Strings(rs)
		c := out[name]
		c.roles = "gig role(s): " + strings.Join(rs, ", ")
		out[name] = c
	}
	return out
}
