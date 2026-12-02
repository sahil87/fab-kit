// LEGACY RESOLVER. Since fab asks gig which agent plays a role (gigroles.go: the
// stage → gig role map and the one-release aliases), nothing on a launch or
// resolution path calls the resolver below any more — it stays compiled only
// because `fab config explain` (internal/configref) still renders its role
// table. Deleting it, its defaults.yaml `clis`/`agent_presets` blocks and the
// retired config keys is F2's job.
//
// Package agent owns fab-kit's per-stage model selection: the six agent ROLES and
// their fixed depth partition, the FIXED stage→role mapping, the built-in CLI
// table with its per-role fills, and the resolution cascade consumed by
// `fab resolve-agent <stage|role>`, `fab agent`, and the operator launcher.
//
// VOCABULARY. A ROLE is one of six fixed slot names (default, operator, doing,
// review, hydrate, fast). A PROFILE is a concrete {cli, model, effort} value.
// A CLI carries independent session, headless, and native launch capabilities
// plus its per-role fills. TIER 1 / TIER 2 name
// agent DEPTH — the agents a user talks to versus the agents pipeline stages
// dispatch to — and that axis is what the two advertised knobs (agent.session,
// agent.workers) select a CLI by.
//
// The tables here are fab-kit's curated judgment, and they are split across two
// files by whether a user can override them. The knobs and the CLI table
// (capability grammars plus every CLI's per-role fills) are DATA: they live in defaults.yaml
// (at the module root, embedded there by the root fab package and parsed below),
// shaped as a config-file fragment, and defaults.yaml is the
// single place to bump when a new top model lands (the "Model upgrade path"). The
// stage→role mapping and the role→depth partition are POLICY: they stay Go maps
// here and are NOT user-overridable (there is no stage_roles config and no
// per-stage escape hatch). Users override only which CLI each depth uses, via
// agent.session/agent.workers; what a single role means, via the sparse
// agent.profiles map; and which launch capabilities exist, via clis:.
//
// THE FILL PRECEDENCE, implemented once here (ResolveRoleWith):
//
//	cli:  invocation --cli  >  agent.profiles.<role>.cli
//	           >  the role's depth knob  >  the built-in claude
//	model /    invocation flag  >  agent.profiles.<role>.<field>
//	effort:    >  clis.<p>.profiles.<role>.<field>
//	           >  clis.<p>.profiles.default.<field>  >  empty
//
// There is exactly ONE cross-role fallback chain and it lives on the CLI side
// (a CLI's `default` role fill). The agent side has none: agent.profiles is
// sparse, and agent.profiles.default is the `default` role's own override, never a
// fallback source for another role. That single-chain shape is what retired the
// cross-cli cutoff rule — with model/effort always sourced from the resolved
// CLI's own fills, no value can be foreign to the CLI that will run it.
//
// Resolution applies NO validation — it echoes the resolved {CLI, model,
// effort} verbatim, whatever they are (CLI neutrality, Constitution
// Principle I), except that the reserved ToolDefaultModel collapses to an empty
// model. Compatibility is the runtime/harness's concern, not fab's.
//
// The role profiles and the stage→role map are mirrored in
// docs/specs/stage-models.md and guarded against drift by TestDocTablesMatchAgentMaps
// (stagemodels_doc_test.go), the same pattern internal/score uses for
// change-types.md.
package agent

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	fabroot "github.com/sahil87/fab-kit/src/go/fab"
	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
)

// defaultsYAML is fab-kit's built-in agent defaults — the depth knobs and the
// CLI table (capability grammars plus every CLI's per-role fills) — compiled into the
// binary. The bytes are embedded by the module-root fab package (go:embed cannot
// reach above the embedding package's directory, and the file lives at the module
// root for visibility); this package owns all parsing and consumption. The
// embed-over-kit-cache rationale lives on fabroot.DefaultsYAML. Copied rather
// than aliased: DefaultsYAML is an exported mutable slice, and a fab-importing
// package's init may legally run before this package's — the copy pins what
// mustParseDefaults sees to the embedded bytes.
var defaultsYAML = append([]byte(nil), fabroot.DefaultsYAML...)

// builtinDefaults is defaultsYAML parsed once, at package initialization, into
// the SAME struct config.LoadPath fills from a user's config.yaml. The file is
// shaped as a config-file fragment, so parsing it through the config schema is
// what keeps the two shapes from diverging — and is what will let this become
// layer 0 of the config cascade without a parser change.
var builtinDefaults = mustParseDefaults(defaultsYAML)

// mustParseDefaults parses the embedded defaults, panicking on a malformed file.
// The bytes are compiled into the binary, so a parse failure is a defective build
// artifact rather than a runtime condition a user can produce or recover from —
// returning an error would force an error path onto every DefaultProfile/ResolveRole
// caller for a state a released binary cannot reach. defaults_test.go is the
// safety net a YAML typo used to get from the compiler.
func mustParseDefaults(data []byte) *config.Config {
	var cfg config.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		panic(fmt.Sprintf("internal/agent: embedded defaults.yaml is malformed: %v", err))
	}
	return &cfg
}

// init pushes defaults.yaml's dispatch: block into internal/config's
// DefaultDispatch* vars (260809-wll4: defaults.yaml is the single value source
// for the built-in defaults, so config's vars carry no literal of their own).
// The push direction is CYCLE-FORCED: this package imports internal/config, so
// config cannot read the values back from here — agent assigning into config at
// init is the only direction the import graph allows. Go runs every package init
// before any runtime use, so every binary that links this package (the fab module
// always does) sees the injected values; a binary that never links agent sees
// config's zero values, a hazard guarded by the blank-import link test in
// internal/config and the wiring guard in defaults_test.go.
func init() {
	config.DefaultDispatchMode = builtinDefaults.Dispatch.Mode
	config.DefaultDispatchColumnWidth = builtinDefaults.Dispatch.ColumnWidth
	config.DefaultDispatchMinCols = builtinDefaults.Dispatch.MinCols
	config.DefaultDispatchMinRows = builtinDefaults.Dispatch.MinRows
	// Dispatch.ReapDone is a *bool (see config.DispatchConfig): defaults.yaml
	// ships the value and TestDefaultsFileDispatchBlockIsPinned pins it non-nil,
	// so a nil here means a hand-trimmed embedded file — leave config's var at
	// its zero value rather than panic at init, and let the pin test name it.
	if builtinDefaults.Dispatch.ReapDone != nil {
		config.DefaultDispatchReapDone = *builtinDefaults.Dispatch.ReapDone
	}
	// The built-in agent_presets table is the lowest tier of the loader's preset
	// definitions merge. Same cycle-forced push direction as the dispatch values.
	config.BuiltinAgentPresets = builtinDefaults.AgentPresets
}

// Role names. Six roles with concrete referents. A role is stage-named only where
// it maps 1:1 to a single referent (review, hydrate); default, doing, and fast keep
// role names because each is multi-referent (fast governs the ship stage AND the
// /fab-proceed prefix-step dispatches).
const (
	RoleDefault  = "default"  // spawned worker sessions, `fab agent` with no role, intake (advisory), the /fab-proceed create-intake dispatch
	RoleOperator = "operator" // the operator coordinator session (`rk operator`)
	RoleDoing    = "doing"    // apply, review-pr — execution that must not err
	RoleReview   = "review"   // review — author/critic separation
	RoleHydrate  = "hydrate"  // hydrate — memory writing
	RoleFast     = "fast"     // ship, the /fab-proceed prefix steps — speed on near-mechanical work
)

// Built-in CLI names — the four keys defaults.yaml defines under
// `clis:`. DefaultCLIName is the CLI a role resolves to when
// neither an agent.profiles override nor the role's depth knob names one; the
// other three are named here so the lookups below (and the validation test) carry
// no bare string.
const (
	DefaultCLIName = "claude"

	cliCodex = "codex"
	cliAgy   = "agy"
	cliKimi  = "kimi"
)

// DefaultInteractiveCommand is the built-in claude CLI's interactive command — the
// relocated agent.spawn_command default. Kept here (not internal/spawn) because
// the CLI table is agent-owned; internal/spawn re-exports the string for its
// own no-config fallback.
//
// It is a TEMPLATE: the trailing {model}/{effort} placeholders are substituted
// with the resolved role profile by spawn.WithProfile's template mode (see
// internal/spawn). Placing them at the END makes the resolved command
// byte-identical to what WithProfile's append mode produced for the former plain
// form — zero behavior change, so the templated form is purely an explicitness
// upgrade (the substitution point is now visible in the command itself, matching
// the other built-in templates).
//
// It is a var rather than a const because defaults.yaml owns the string: a const
// here would mean the same command text lived in two places, which is the drift
// the data file exists to make impossible.
var DefaultInteractiveCommand = defaultCLIs[DefaultCLIName].InteractiveCommand

// DefaultHeadlessCommand is the built-in claude CLI's headless command.
// Its presence describes capability only; dispatch.mode selects whether it runs.
var DefaultHeadlessCommand = defaultCLIs[DefaultCLIName].HeadlessCommand

// The non-claude built-in CLI commands (260805-j3cm). These are the
// invocation templates; the matching per-role fills ship alongside them in
// defaults.yaml (260806-ywkx) for codex and agy, so naming either on a depth knob
// resolves a real model for every role rather than an empty one. Grammar changes at
// binary-release cadence; the non-claude FILLS are refreshed at kit-release cadence
// and are corrected by one config line (clis.<name>.profiles.<role>.model) when
// a catalog moves — see docs/specs/stage-models.md § Refreshing the non-claude fills.
// kimi is the deliberate no-fills built-in (its -m takes a user-config alias, not a
// catalog ID), so it resolves an empty model and the -m pair drops out.
//
// All four CLIs carry a headless_command. Only claude also declares native
// capability; dispatch.mode resolves the adapter independently of command presence.
//
// All three non-claude built-ins carry an INTERACTIVE command and are pane-capable.
// The field is pure launch grammar — fab appends nothing to it and delivers a pane
// worker's prompt afterwards through the verified send-keys choreography. First-run
// walls are handled by the generic readiness gate: agy and kimi both trust-prompt a
// fresh workspace, and one bounded judgment round clears the wall. agy's trust store
// is additionally user-seedable by exact workspace path; fab ships no
// CLI-specific seeding. See defaults.yaml's CLIs-block note.
//
// These are the canonical names internal/configref interpolates into the rendered
// reference, so the reference text carries no literal copy (the same
// no-duplicate-literal rule DefaultInteractiveCommand follows). Their values, like
// every other string here, come from defaults.yaml.
var (
	// DefaultCodexInteractiveCommand opens an interactive codex TUI session.
	DefaultCodexInteractiveCommand = defaultCLIs[cliCodex].InteractiveCommand
	// DefaultCodexHeadlessCommand runs one headless codex task. `codex exec` is a
	// SUBCOMMAND (not a flag) and reads the prompt from stdin, which is where
	// `fab dispatch` pipes it.
	DefaultCodexHeadlessCommand = defaultCLIs[cliCodex].HeadlessCommand
	// DefaultAgyInteractiveCommand opens an interactive agy TUI session. The
	// full-auto flag matches the headless form; agy's model IDs embed effort, so
	// the grammar intentionally carries no {effort} placeholder.
	DefaultAgyInteractiveCommand = defaultCLIs[cliAgy].InteractiveCommand
	// DefaultAgyHeadlessCommand runs one headless agy task. `agy -p` takes the
	// prompt as an ARGUMENT and ignores stdin, so the command NESTS a shell:
	// POSIX expands `$(cat)` before applying `fab dispatch`'s stdin redirect, so
	// the inner sh's stdin is the prompt. It carries NO {effort} placeholder —
	// agy's model IDs embed the reasoning level (gemini-3.1-pro-high), so a
	// separate effort flag would fight the suffix.
	DefaultAgyHeadlessCommand = defaultCLIs[cliAgy].HeadlessCommand
	// DefaultKimiHeadlessCommand runs one headless kimi task. Same nested-shell
	// stdin idiom as agy, and deliberately NO approval flag: `kimi -p` already
	// auto-approves tools and errors on `--yolo`/`--auto`.
	DefaultKimiHeadlessCommand = defaultCLIs[cliKimi].HeadlessCommand
	// DefaultKimiInteractiveCommand opens an interactive kimi TUI session. This is
	// where kimi's full-auto flag belongs (`--auto`), since the headless form
	// rejects it. Its {model} resolves empty — kimi ships no fills — so the -m pair
	// drops out and the CLI's own default_model applies.
	DefaultKimiInteractiveCommand = defaultCLIs[cliKimi].InteractiveCommand
)

// Profile is a concrete {cli, model, effort} triple. An empty CLI names
// no CLI (the caller decides whether that is a lookup failure); an empty Model
// signals "inherit the session/orchestrator model"; an empty Effort omits effort
// entirely.
type Profile struct {
	CLI    string
	Model  string
	Effort string
}

// defaultCLIs is fab-kit's built-in CLI table: four CLIs, parsed
// from the `clis:` block of defaults.yaml verbatim.
//
//   - claude — the default: interactive and headless commands, native capability,
//     and the six per-role fills.
//   - codex — interactive AND headless commands plus its own DENSE per-role fills
//     (every role pins its own model; no row leans on the `default` fallback).
//     Naming it resolves with zero CLIs config; it declares no native
//     capability, so mode resolution runs its stages on the CLI adapters.
//   - agy — interactive AND headless commands plus its own SPARSE per-role fills (a
//     role absent from the map resolves that CLI's `default` entry). Naming it
//     resolves with zero CLIs config; it declares no native capability, so
//     mode resolution runs its stages on the CLI adapters.
//   - kimi — interactive AND headless commands, and deliberately NO fills: its -m
//     takes a user-config model alias rather than a catalog ID, so the empty model
//     drops the -m pair and the CLI's own default_model applies. It declares no
//     native capability, so mode resolution runs its stages on the CLI adapters.
//
// A built-in CLI is INERT until a knob, an agent.profiles entry, or a flag
// names it — adding a row changes no default behavior, which is why the
// presence=intent rule that keeps behavior-changing config commented does not force
// these rows out of the shipped binary.
//
// A project extends/overrides via its own clis: block, per-field merged over
// this (including a per-role, per-field merge of the profiles map).
var defaultCLIs = builtinDefaults.CLIs

// depth is the TIER of agent a role belongs to — the axis the two advertised knobs
// select a CLI by.
type depth int

const (
	// depthSession is Tier 1: agents the user talks to (`fab agent`, `rk operator`,
	// `fab batch` worker sessions). Its CLI comes from agent.session, and it
	// applies at LAUNCH time — fab cannot switch a running session's CLI.
	depthSession depth = iota
	// depthWorkers is Tier 2: agents pipeline stages dispatch to. Its CLI comes
	// from agent.workers, and it applies at every stage dispatch (`fab resolve-agent`).
	depthWorkers
)

// roleDepth is the FIXED, fab-owned role→depth partition, and doubles as the
// canonical set of role names (RoleNames/IsRoleName read it). It stays in Go —
// deliberately NOT in defaults.yaml — because the YAML/Go split doubles as the
// overridable/fixed signal: everything in that file is user-overridable by writing
// the same key in config.yaml, everything here is fab-owned policy.
//
// The split is mechanically real rather than cosmetic: a session role's CLI is
// fixed when the session launches, while a workers role's CLI is re-resolved at
// every dispatch. intake rides `default` and is a session role for exactly that
// reason — it runs foreground in the user's own session.
var roleDepth = map[string]depth{
	RoleDefault:  depthSession,
	RoleOperator: depthSession,
	RoleDoing:    depthWorkers,
	RoleReview:   depthWorkers,
	RoleHydrate:  depthWorkers,
	RoleFast:     depthWorkers,
}

// stageRoles is the FIXED, fab-owned stage→role mapping. Like roleDepth it stays in
// Go, with tested invariants (the review/hydrate fixed-point property below).
// Exhaustive over the six pipeline stages (each stage belongs to exactly one role).
// NOT user-overridable. Two stages share a name with their role (review, hydrate) —
// each such collision is a FIXED POINT (stageRoles[name] == name), which is what
// makes the role-first resolution order in RoleForName immaterial for those names
// (guarded by TestStageRoleCollisionsAreFixedPoints). ship maps to the fast role
// (fast is multi-referent — it also governs the /fab-proceed prefix steps — so it
// keeps its role name, not the stage name). Note review (own role — author/critic
// separation) and review-pr (responsive → doing) are in DIFFERENT roles despite
// sharing the word "review". intake maps to default but is ADVISORY only — it runs
// foreground in the user's own session, which fab cannot re-model. Mirrored in
// docs/specs/stage-models.md § stage→role table (drift-guarded).
var stageRoles = map[string]string{
	"intake":    RoleDefault,
	"apply":     RoleDoing,
	"review":    RoleReview,
	"hydrate":   RoleHydrate,
	"ship":      RoleFast,
	"review-pr": RoleDoing,
}

// DefaultProfile returns fab-kit's built-in profile for a role name and whether the
// role is known. It is defined as resolution against a NIL config — the built-in
// answer is exactly "what resolves when the user has configured nothing" — so there
// is no second built-in table to keep in sync with the resolver. Exposed for the
// drift-guard tests, `fab config explain`, and the launcher fallbacks.
func DefaultProfile(role string) (Profile, bool) {
	p, err := ResolveRole(nil, role)
	if err != nil {
		return Profile{}, false
	}
	return p, true
}

// RoleForStage returns the fixed role a stage maps to and whether the stage is
// known. Exposed for the drift-guard test and for error messages that name a
// stage's role.
func RoleForStage(stage string) (string, bool) {
	r, ok := stageRoles[stage]
	return r, ok
}

// IsRoleName reports whether name is one of the six known role names. Used by
// `fab resolve-agent` to accept a role name positionally alongside a stage name.
// The two sets overlap only at fixed points — a name shared by a stage and a role
// (review, hydrate) is one the stage maps to that same-named role
// (stageRoles[name] == name), so either interpretation resolves identically.
// ("ship" is a stage but NOT a role — it maps to the fast role.)
func IsRoleName(name string) bool {
	_, ok := roleDepth[name]
	return ok
}

// IsSessionRole reports whether a role sits at the SESSION depth (Tier 1 — the
// agents you talk to, CLI from agent.session) rather than the WORKERS depth
// (Tier 2 — CLI from agent.workers). It is the exported read of the fixed
// roleDepth partition, so no caller has to re-encode which roles are which — the
// rendered `agent:` reference segment in internal/configref derives its
// session/workers role lists from this. An unknown role reports false (it is not a
// session role); use IsRoleName to distinguish unknown from workers.
func IsSessionRole(role string) bool {
	return roleDepth[role] == depthSession && IsRoleName(role)
}

// RoleForName maps a positional `<stage|role>` argument to a role. ROLE NAMES ARE
// CHECKED FIRST; everything else is looked up as a stage, and a name that is
// neither yields the unknown-stage error naming the valid stage set. The role-first
// order is immaterial for results (see IsRoleName's fixed-point note).
func RoleForName(name string) (string, error) {
	if IsRoleName(name) {
		return name, nil
	}
	role, ok := stageRoles[name]
	if !ok {
		return "", fmt.Errorf("unknown stage %q (valid: %s)", name, strings.Join(StageNames(), ", "))
	}
	return role, nil
}

// RoleNames returns the known role names, sorted (stable for the drift-guard
// test's set comparison and for error messages).
func RoleNames() []string {
	names := make([]string, 0, len(roleDepth))
	for r := range roleDepth {
		names = append(names, r)
	}
	sort.Strings(names)
	return names
}

// StageNames returns the known stage names, sorted (stable for the drift-guard
// test's set comparison).
func StageNames() []string {
	names := make([]string, 0, len(stageRoles))
	for s := range stageRoles {
		names = append(names, s)
	}
	sort.Strings(names)
	return names
}

// ToolDefaultModel requests the tool's own default model. It participates in
// model precedence as a non-empty value, then resolves to an empty model.
const ToolDefaultModel = "tool-default"

// EffectiveModel collapses the reserved tool-default value after precedence.
// Every other model string passes through verbatim.
func EffectiveModel(model string) string {
	if model == ToolDefaultModel {
		return ""
	}
	return model
}

// modelAliasPrefixes maps a Claude full-ID family prefix to the Claude-Code
// short alias the Agent tool's `model` enum accepts (opus/sonnet/haiku/fable).
// Prefix-matched so dated/versioned variants (claude-haiku-4-5-20251001) resolve
// to their family alias.
var modelAliasPrefixes = []struct{ prefix, alias string }{
	{"claude-opus-", "opus"},
	{"claude-sonnet-", "sonnet"},
	{"claude-haiku-", "haiku"},
	{"claude-fable-", "fable"},
}

// ModelAlias maps a full Claude model ID to its Claude-Code short alias (the
// Agent tool's `model` enum: opus/sonnet/haiku/fable). Returns the input VERBATIM
// when no mapping applies — an empty string (preserving the "inherit the session
// model" signal) or an unrecognized/non-Claude ID. This keeps the alias adapter
// from becoming a Claude-only validator (CLI neutrality): a role pointed at
// another CLI's model still gets its string through unchanged. Matched by
// family prefix so claude-haiku-4-5-20251001 → haiku.
func ModelAlias(model string) string {
	for _, m := range modelAliasPrefixes {
		if strings.HasPrefix(model, m.prefix) {
			return m.alias
		}
	}
	return model
}

// IsModelAlias reports whether model already IS one of the Agent tool's `model`
// aliases (opus/sonnet/haiku/fable) — the form the built-in Claude fills ship in.
// ModelAlias passes such a value through verbatim, so callers that need "does this
// model have a native alias" check ModelAlias's result with IsModelAlias rather
// than comparing it to the input.
func IsModelAlias(model string) bool {
	for _, m := range modelAliasPrefixes {
		if model == m.alias {
			return true
		}
	}
	return false
}

// HasNativeModel reports whether the native Agent-tool rung can carry model:
// either it is empty (inherit the session model) or ModelAlias maps it to a
// supported alias. ToolDefaultModel resolves to empty before this predicate
// runs, so it retains the same inherit behavior.
func HasNativeModel(model string) bool {
	return model == "" || IsModelAlias(ModelAlias(model))
}

// Overrides is an invocation-time {cli, model, effort} override set — the
// top rung of the fill precedence, supplied by flags rather than config
// (`fab resolve-agent <stage|role> [--cli] [--model] [--effort]`). Each field
// is applied only when its Set companion is true, so an explicitly-empty flag value
// is distinguishable from an absent flag (the same Flag.Changed discipline
// `fab agent` uses).
type Overrides struct {
	CLI       string
	CLISet    bool
	Model     string
	ModelSet  bool
	Effort    string
	EffortSet bool
}

// ResolveRole resolves a role name → a concrete {cli, model, effort} profile
// from config alone (no invocation overrides). See ResolveRoleWith.
func ResolveRole(cfg *config.Config, role string) (Profile, error) {
	return ResolveRoleWith(cfg, role, Overrides{})
}

// ResolveRoleWith resolves a role name → a concrete {cli, model, effort}
// profile, applying an invocation-time override set as the top rung. It is the
// SINGLE implementation of the fill precedence documented in the package doc:
//
//	cli:  --cli  >  agent.profiles.<role>.cli  >  depth knob  >  claude
//	model /    flag  >  agent.profiles.<role>.<field>
//	effort:    >  clis.<p>.profiles.<role>.<field>
//	           >  clis.<p>.profiles.default.<field>  >  empty
//
// where <p> is the RESOLVED CLI — so a --cli swap re-derives model and
// effort from the new CLI's own fills rather than carrying the old CLI's
// values. That is what makes a swap safe WITHOUT the retired cross-cli cutoff:
// nothing is inherited across CLIs in the first place. An explicit
// agent.profiles.<role>.model still wins over the swap — a pin the user wrote is the
// user's own escape hatch, not inheritance.
//
// The depth knob is applied only when the CLI was NOT supplied on the command
// line, so an explicitly-empty `--cli=` resolves an empty CLI (a LOOKUP
// failure for the caller to report) rather than falling through to the knob.
//
// NO validation: the resolved fields are returned verbatim (ToolDefaultModel
// excepted — it collapses to an empty model). An unknown role is the
// only role-resolution error; an unknown CLI name is a lookup concern for the
// caller (which lists CLINames and exits non-zero), not an error here.
func ResolveRoleWith(cfg *config.Config, role string, o Overrides) (Profile, error) {
	p, _, err := ResolveRoleWithSource(cfg, role, o)
	return p, err
}

// ResolveRoleWithSource is ResolveRoleWith plus a per-field trace of the rung
// that supplied CLI/model/effort. This is the single implementation of the
// precedence: ResolveRoleWith delegates here and discards only the trace.
func ResolveRoleWithSource(cfg *config.Config, role string, o Overrides) (Profile, Source, error) {
	if !IsRoleName(role) {
		return Profile{}, Source{}, fmt.Errorf("unknown role %q (valid: %s)", role, strings.Join(RoleNames(), ", "))
	}

	override, _ := cfg.GetAgentProfile(role)
	preset := cfg.GetPreset()

	cli := override.CLI
	cliSource := "agent.profiles." + role
	if cli != "" && preset.Supplies("profiles."+role+".cli") {
		cliSource = presetSource(preset)
	}
	if cli == "" {
		cli, cliSource = depthCLIWithSource(cfg, role)
	}
	if o.CLISet {
		cli = o.CLI
		cliSource = "flag"
	}

	prov, _ := ResolveCLI(cfg, cli)
	fillModel, fillEffort, fillSource := cliFillWithSource(prov, cli, role)

	p := Profile{
		CLI:    cli,
		Model:  firstNonEmpty(override.Model, fillModel),
		Effort: firstNonEmpty(override.Effort, fillEffort),
	}
	source := Source{
		CLI:    cliSource,
		Model:  fillSource.Model,
		Effort: fillSource.Effort,
	}
	if override.Model != "" {
		source.Model = "agent.profiles." + role
		if preset.Supplies("profiles." + role + ".model") {
			source.Model = presetSource(preset)
		}
	}
	if override.Effort != "" {
		source.Effort = "agent.profiles." + role
		if preset.Supplies("profiles." + role + ".effort") {
			source.Effort = presetSource(preset)
		}
	}
	if o.ModelSet {
		p.Model = o.Model
		source.Model = "flag"
	}
	if o.EffortSet {
		p.Effort = o.Effort
		source.Effort = "flag"
	}
	p.Model = EffectiveModel(p.Model)
	return p, source, nil
}

// Resolve maps a stage → its fixed role → a concrete {cli, model, effort}
// profile (via ResolveRole). An unknown stage is the only resolution-side error.
func Resolve(cfg *config.Config, stage string) (Profile, error) {
	role, ok := stageRoles[stage]
	if !ok {
		return Profile{}, fmt.Errorf("unknown stage %q (valid: %s)", stage, strings.Join(StageNames(), ", "))
	}
	// stageRoles only ever names roles present in roleDepth (guarded by the
	// drift-guard test), so ResolveRole cannot miss on a known stage.
	return ResolveRole(cfg, role)
}

// depthCLIWithSource returns the CLI the role's DEPTH KNOB names: agent.session for
// a Tier-1 role, agent.workers for a Tier-2 one, then defaults.yaml's own knob
// value, then the built-in claude. The last rung is belt-and-braces — defaults.yaml
// ships both knobs — so a hand-trimmed defaults file can never resolve a role to no
// CLI at all. The latter two are one built-in provenance rung because neither
// came from user configuration.
func depthCLIWithSource(cfg *config.Config, role string) (string, string) {
	configured, builtin := cfg.GetAgentWorkers(), builtinDefaults.Agent.Workers
	source, leaf := "agent.workers", "workers"
	if roleDepth[role] == depthSession {
		configured, builtin = cfg.GetAgentSession(), builtinDefaults.Agent.Session
		source, leaf = "agent.session", "session"
	}
	if configured != "" {
		if preset := cfg.GetPreset(); preset.Supplies(leaf) {
			source = presetSource(preset)
		}
		return configured, source
	}
	return firstNonEmpty(builtin, DefaultCLIName), "built-in"
}

// presetSource is the `source.*` label for a field an active agent preset supplied:
// the dotted path to the definition, in the style of `agent.profiles.review` and
// `clis.codex.profiles.review`.
func presetSource(p *config.AppliedPreset) string {
	return "agent_presets." + p.Name
}

// cliFillWithSource returns the {model, effort} a resolved CLI supplies
// for a role: its own `profiles.<role>` entry, then its `profiles.default` entry
// (the CLI's cross-role fallback), then empty, per field. It records the
// literal rung path alongside each non-empty value.
//
// The DEPRECATED flat clis.<name>.model/.effort is NOT a rung here — it is
// folded into the override's own profiles.default by ResolveCLI, which is the
// alias it is documented to be. So prov.Model/prov.Effort are deliberately not read:
// this function's only call site passes ResolveCLI's output, where a non-empty
// flat fill has already become Profiles[RoleDefault]. The CLI table has already
// been merged, so this remains the only fill precedence implementation.
func cliFillWithSource(prov config.CLIConfig, cli, role string) (model, effort string, source Source) {
	forRole := prov.Profiles[role]
	forDefault := prov.Profiles[RoleDefault]
	roleSource := fmt.Sprintf("clis.%s.profiles.%s", cli, role)
	defaultSource := fmt.Sprintf("clis.%s.profiles.default", cli)

	if forRole.Model != "" {
		model, source.Model = forRole.Model, roleSource
	} else if forDefault.Model != "" {
		model, source.Model = forDefault.Model, defaultSource
	}
	if forRole.Effort != "" {
		effort, source.Effort = forRole.Effort, roleSource
	} else if forDefault.Effort != "" {
		effort, source.Effort = forDefault.Effort, defaultSource
	}
	return model, effort, source
}

// firstNonEmpty returns the first non-empty string, or "" when all are empty. It is
// the whole of the per-field fill precedence: each rung is one argument, in order.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// BuiltinCLI returns the built-in CLI table entry for name EXACTLY as
// parsed from the embedded defaults.yaml — BEFORE any user-override merge — and
// whether the CLI is built in at all. It exists for introspection surfaces
// that need to compare user config against what the running binary actually
// shipped (the `fab setup check` override-masking skew check): ResolveCLI
// cannot serve that, since its output already has the overrides folded in.
// The returned value carries the embedded table's own Profiles map; callers
// MUST NOT mutate it (copy via mergeCLIProfiles if mutation is needed).
func BuiltinCLI(name string) (config.CLIConfig, bool) {
	p, ok := defaultCLIs[name]
	return p, ok
}

// CLINames returns the CLI names ResolveCLI can resolve for cfg:
// the union of fab-kit's built-in CLI table and the project's own clis:
// block, sorted (stable for error messages and tests). Exposed so a lookup failure
// (`fab agent --cli <unknown>`) can name the available set rather than leaving
// the caller to guess it. Listing the resolvable NAMES is not validation of any
// command's CONTENT — the document-don't-validate contract is untouched.
func CLINames(cfg *config.Config) []string {
	seen := make(map[string]struct{}, len(defaultCLIs))
	for name := range defaultCLIs {
		seen[name] = struct{}{}
	}
	for _, name := range cfg.CLINames() {
		seen[name] = struct{}{}
	}

	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ResolveCLI returns the {interactive_command, headless_command, models_command, native, profiles} for a
// CLI name: the project's clis.<name> override PER-FIELD merged over
// fab-kit's built-in CLI table (an override field that is set wins; an omitted
// field inherits the built-in). The profiles map merges per ROLE and then per FIELD,
// so overriding `clis.claude.profiles.review.model` leaves the other five roles
// (and review's effort) on the built-in values. A CLI present in neither the
// project config nor the built-in table resolves to a zero CLIConfig with
// ok=false — the caller decides whether that is an error (a session with no
// interactive_command, or a dispatch with no reachable capability at or below the
// selected mode, are the two failure surfaces).
//
// The DEPRECATED flat clis.<name>.model/.effort is folded into the OVERRIDE's
// own profiles.default before that merge, which is exactly the alias it is
// documented to be — so a config that has not yet run the 2.16.19-to-2.17.0
// migration keeps outranking the built-in fill it is trying to replace. Reading it
// as a rung BELOW profiles.default instead (its former shape) was indistinguishable
// while no non-claude built-in carried a profiles.default; now that codex and agy
// do, a rung would silently shadow the user's own pin with fab-kit's shipped one. The
// user's own profiles.default still wins over their flat fill — the modern spelling
// beats its alias.
//
// The returned Profiles map is always a fresh map, never the built-in table's own,
// so a caller cannot mutate the shipped defaults through it.
//
// NO validation: every string is returned verbatim.
func ResolveCLI(cfg *config.Config, name string) (config.CLIConfig, bool) {
	resolved, known := defaultCLIs[name]
	resolved.Profiles = mergeCLIProfiles(resolved.Profiles, nil)

	if override, ok := cfg.GetCLI(name); ok {
		known = true
		interactive := override.InteractiveCommand
		if interactive == "" {
			interactive = override.SessionCommand
		}
		mergeField(&resolved.InteractiveCommand, interactive)
		headless := override.HeadlessCommand
		if headless == "" {
			headless = override.DispatchCommand
		}
		mergeField(&resolved.HeadlessCommand, headless)
		mergeField(&resolved.ModelsCommand, override.ModelsCommand)
		if override.NativeSet || override.Native {
			resolved.Native = override.Native
		}
		mergeField(&resolved.Model, override.Model)
		mergeField(&resolved.Effort, override.Effort)
		resolved.Profiles = mergeCLIProfiles(resolved.Profiles, withFlatFillAlias(override))
	}

	return resolved, known
}

// withFlatFillAlias returns the override's profiles map with its DEPRECATED flat
// model/effort folded into the `default` role, per field — the alias semantics the
// flat spelling has always been documented to carry. The override's own
// profiles.default wins where it sets a field; the flat value fills only what it
// leaves empty. Returns the map unchanged when no flat fill is set, so the common
// path allocates nothing.
func withFlatFillAlias(override config.CLIConfig) map[string]config.CLIProfile {
	if override.Model == "" && override.Effort == "" {
		return override.Profiles
	}
	aliased := make(map[string]config.CLIProfile, len(override.Profiles)+1)
	for role, p := range override.Profiles {
		aliased[role] = p
	}
	fallback := aliased[RoleDefault]
	fallback.Model = firstNonEmpty(fallback.Model, override.Model)
	fallback.Effort = firstNonEmpty(fallback.Effort, override.Effort)
	aliased[RoleDefault] = fallback
	return aliased
}

// mergeCLIProfiles returns a FRESH per-role fill map: base copied, then over
// merged in per role and per field (a set field wins; an empty one inherits). A nil
// `over` therefore yields a defensive copy of base — which is how ResolveCLI
// detaches the built-in table's map before handing it out.
func mergeCLIProfiles(base, over map[string]config.CLIProfile) map[string]config.CLIProfile {
	if len(base) == 0 && len(over) == 0 {
		return nil
	}
	merged := make(map[string]config.CLIProfile, len(base)+len(over))
	for role, p := range base {
		merged[role] = p
	}
	for role, p := range over {
		existing := merged[role]
		mergeField(&existing.Model, p.Model)
		mergeField(&existing.Effort, p.Effort)
		merged[role] = existing
	}
	return merged
}

// mergeField overwrites *dst with v only when v is non-empty (per-field merge:
// a set override field wins; an empty field inherits).
func mergeField(dst *string, v string) {
	if v != "" {
		*dst = v
	}
}
