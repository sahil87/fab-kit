package setupcheck

import (
	"os/exec"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
	"github.com/sahil87/fab-kit/src/go/fab/internal/kitpath"
)

// Input carries every environment seam Run needs, so the aggregation is as
// testable as the individual probes. The zero value is not useful — production
// wiring lives in cmd/fab/setup.go.
type Input struct {
	// BinaryVersion is the running fab-go binary's version stamp (cmd/fab's
	// `version` var). "dev"/"" is reported but never compared.
	BinaryVersion string
	// ProjectConfigPath is fab/project/config.yaml's path, or "" outside a fab
	// repo — the doctor degrades to the system+env tiers instead of erroring
	// (a pre-init machine is exactly where a doctor must still run).
	ProjectConfigPath string
	// ProjectPin is fab/.fab-version's content, "" when unknown/absent.
	ProjectPin string
	// TmuxEnv is $TMUX verbatim (presence is the pane-viability signal).
	TmuxEnv string
	// KitDir is the resolved kit cache directory; "" asks Run to resolve it
	// via internal/kitpath (resolution failure degrades to an Info finding).
	KitDir string
	// LookPath resolves an executable on PATH; nil means exec.LookPath.
	LookPath LookPathFunc
}

// Run executes every probe against the given environment and aggregates the
// structured report. It is the interactive wizard's entry point as much as the
// command's (bare `fab setup` runs the wizard on this same call). Config load failures surface as a Fail finding (a malformed
// project config IS a real problem) with the probes continuing against the
// empty config — the doctor reports as much as it can rather than dying on
// the first bad read.
func Run(in Input) *Report {
	lookPath := in.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}

	report := &Report{}

	cfg := &config.Config{}
	if in.ProjectConfigPath != "" {
		// One cascade run: LoadLayers supplies the merged tree and FromMap derives
		// the typed config from its Effective view — running config.LoadPath as well
		// would re-read the layers and duplicate the fail-open stderr warnings.
		layers, err := config.LoadLayers(in.ProjectConfigPath)
		if err == nil {
			var loaded *config.Config
			if loaded, err = config.FromMap(layers.Effective); err == nil {
				cfg = loaded
			}
		}
		if err != nil {
			report.Findings = append(report.Findings, Finding{
				Check: "config", Severity: Fail, Subject: in.ProjectConfigPath,
				Detail: "project config is unreadable — fix or remove it: " + err.Error(),
			})
		}
	} else {
		// No repo: still honor the system+env tiers so the doctor diagnoses a
		// machine-wide misconfiguration before any repo exists.
		if layers, err := config.LoadLayers(""); err == nil {
			if merged, err := config.FromMap(layers.Effective); err == nil {
				cfg = merged
			}
		}
	}

	probes, findings := ProbeCLIs(lookPath)
	report.CLIs = probes
	report.Findings = append(report.Findings, findings...)

	report.Findings = append(report.Findings, ProbeEnvironment(lookPath, in.TmuxEnv)...)

	kitDir := in.KitDir
	if kitDir == "" {
		if dir, err := kitpath.KitDir(); err == nil {
			kitDir = dir
		}
	}
	report.Findings = append(report.Findings, ProbeVersions(in.BinaryVersion, kitDir, in.ProjectPin)...)

	report.Findings = append(report.Findings, ProbeDispatchMode(cfg, in.TmuxEnv)...)

	return report
}
