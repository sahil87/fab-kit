---
type: memory
description: "Context loading, helper declarations and point-of-use reads, standard subagent context, domain lookup, SRAD, and Next conventions. Covers the preamble core, the `_dispatch` helper, resolved stage profiles, and the `/fab-incognito` context override."
---
# Context Loading

**Domain**: _shared

## Overview

The context loading convention defines how fab skills load project context before execution. It is implemented in `$(fab kit-path)/skills/_preamble.md` as a shared preamble read by all skills. The convention uses a layered approach: always-load essentials, change-specific artifacts, and selective domain memory loading.

## Requirements

### Always Load Layer (Descriptive — Skill File Wins)

The always-load layer is the **default** every skill inherits **unless the skill's own Context Loading section says otherwise** — the skill file wins (260611-zc9m; the contract is descriptive, not exhaustive — a self-exempting skill does not contradict the preamble). Override is opt-in, not opt-out-by-silence: a skill with no Context Loading section still defaults to the full layer.

**The exception set is rule-derived, never enumerated in the preamble (d9rs)**: `_preamble.md` §1 does not name the exception skills — the authoritative source for any override is the skill file itself (its `## Context Loading` section, or an explicit context note near its header, e.g. `fab-proceed.md`'s "skips preflight/context loading itself" note). Why rule-derived, not enumerated: see § Design Decisions → "Exception Set Rule-Derived, Never Enumerated". See § Exception Skills below for the shipped set.

Skills on the default path read seven files as baseline context:

1. `fab/project/config.yaml` — project configuration: identity and paths, `dispatch.mode` plus pane width/reaping preferences, and optional stage hooks (no agent keys — which agent plays a role is gig's decision)
2. `fab/project/constitution.md` — project principles and constraints (MUST/SHOULD/MUST NOT rules)
3. `fab/project/context.md` — free-form project context: tech stack, conventions, architecture *(optional — no error if missing)*
4. `fab/project/code-quality.md` — coding standards for apply/review: principles, anti-patterns, test strategy *(optional — no error if missing)*
5. `fab/project/code-review.md` — review policy: severity definitions, scope, rework budget *(optional — no error if missing)*
6. `docs/memory/index.md` — documentation landscape (which domains exist; a domain may contain sub-domains, surfaced in that domain's index via a `## Sub-Domains` table — see Selective Domain Loading)
7. `docs/specs/index.md` — specifications landscape (pre-implementation design intent, human-curated)

This gives the agent awareness of project settings, constraints, project context, coding standards, review policy, the documentation landscape, and the specifications landscape before generating any artifact.

`_preamble.md` is the universal helper. It covers context loading, naming, the common fab commands, native dispatch essentials, and the fail-silent `rk` detection rule. `_dispatch.md` owns pipeline-stage dispatch. `_cli-external.md` owns rk tool delegation and the escalation command template.

### Skill Helper Declaration (Opt-In)

Skills declare additional helper files via the `helpers:` frontmatter list. Allowed values (fourteen): `_generation`, `_review`, `_cli-fab`, `_cli-fab-lifecycle`, `_cli-fab-pr`, `_cli-fab-docs`, `_cli-fab-pane`, `_cli-external`, `_cli-agents`, `_srad`, `_pipeline`, `_intake`, `_dispatch`, `_memory-write`. After reading `_preamble`, the agent MUST read `.agents/skills/{helper}/SKILL.md` for each declared helper before executing the skill body. Pipeline skills reach `_cli-fab-pane.md` § fab dispatch by pointer through `_dispatch.md` § CLI-Adapter Dispatch.

**Stage-conditional loading**: A skill may read a helper at its point of use with an explicit in-body instruction. This leaves the helper off the unconditional frontmatter list. The `/fab-continue` sequencer reads `_dispatch` before post-intake dispatch. Intake regeneration reads `_intake` and `_srad`. The apply worker's Plan Generation sub-step reads `_generation` and `_srad`. Review Behavior reads `_review`. Hydrate Behavior reads `_memory-write`. See [Execution Skills](/pipeline/execution-skills.md) § Stage-Conditional Helper Loading.

Current mapping:

| Skill(s) | `helpers:` |
|----------|------------|
| `fab-new`, `fab-draft` | `[_srad, _intake]` |
| `fab-continue` | omitted (in-body reads of `_intake`, `_generation`, `_review`, `_srad`, `_dispatch`, `_memory-write`) |
| `fab-ff`, `fab-fff` | `[_generation, _review, _srad, _pipeline, _dispatch]` (driver-level rework edits `plan.md` sections directly, so `_generation` stays unconditional; `_pipeline` is the shared ff/fff pipeline bracket and constitutes the wrappers' entire body, so its load is unconditional by construction (szxd)) |
| `fab-adopt` | `[_srad, _review, _pipeline, _dispatch]` |
| `fab-clarify` | `[_srad]` |
| `code-reorg`, `code-dedupe` | `[_srad]` (report-only analysis skills — SRAD grades report-item confidence; no `_intake`/`_generation`) |
| `fab-incognito` | `[_pipeline, _intake, _srad, _generation, _review, _dispatch]` |
| `docs-hydrate-memory`, `docs-distill-memory`, `docs-reorg-memory` | `[_memory-write]` |
| All other skills | omitted / `[]` (load only `_preamble` before the body) |

The closed list excludes `_naming` and `_cli-rk`. Naming and rk detection live in `_preamble.md`, with rk usage in `_dispatch.md` and `_cli-external.md`. `_preamble` itself is implicit. `/fab-proceed` dispatches the `_intake` procedure to a subagent that reads the helper. Internal partials rely on their consumers' declarations or point-of-use reads.

**Shared workflow helpers.** The sequencing skills load reusable procedures and supply stage- or caller-specific options:

| Phase | Helper | Knob(s) | Consumers |
|-------|--------|---------|-----------|
| plan generation | `_generation` | — | `fab-continue` (apply entry), `fab-ff`, `fab-fff` |
| review mechanics | `_review` | `{mode}` | `fab-continue`, `fab-ff`, `fab-fff`, `fab-adopt` |
| intake creation and generation | `_intake` | `{questioning-mode}` (creation only) | `fab-new`, `fab-draft`, `fab-proceed`, `fab-continue` (regeneration only) |
| post-intake orchestration | `_pipeline` | `{driver}`, `{terminal}` | `fab-ff`, `fab-fff`, `fab-adopt` |
| stage dispatch | `_dispatch` | stage | `fab-ff`, `fab-fff`, `fab-adopt`, and the `fab-continue` sequencer |
| memory writes | `_memory-write` | — | `docs-hydrate-memory`, `docs-distill-memory`, `docs-reorg-memory`, and `fab-continue` hydrate |

`_intake` (3xaj) is the **pre-boundary** counterpart to the **post-boundary** `_pipeline` (szxd): intake is the single context-bearing boundary in the pipeline; everything up to and including intake creation runs in the main session context (pre-boundary: `_intake`), the post-intake bracket operates over the intake artifact (post-boundary: `_pipeline`). Both extractions mirror the same shape (shared body + one-or-two knobs + call-site tails). See [pipeline/planning-skills.md](/pipeline/planning-skills.md) § The `_intake` Shared Create-Intake Procedure for the full pre-boundary decomposition.

### Preflight Script for Change Context

Skills that operate on an active change resolve the change context by running `fab preflight [change-name]` via Bash. The command accepts an optional positional argument as a change name override. When provided, it resolves the change using case-insensitive substring matching against folder names in `fab/changes/` (excluding `archive/`) instead of reading `.fab-status.yaml`. The override is transient — `.fab-status.yaml` is never modified. When no argument is provided, it reads `.fab-status.yaml`.

The matching supports full folder names, partial slug matches, and 4-char random IDs (e.g., `zq9x`). Exact match takes priority; single partial match resolves directly; multiple matches or no match produce a non-zero exit with a descriptive error.

The command validates project initialization, the change directory, and `.status.yaml`, then outputs structured YAML with `id`, `name`, `change_dir`, `stage`, `display_stage`, `display_state`, `progress`, `plan`, and `confidence` fields. On non-zero exit, the agent stops and surfaces the stderr error message. On success, the agent uses the stdout YAML instead of re-reading `.status.yaml`.

Since preflight validates `config.yaml` and `constitution.md` existence, skills using preflight don't need separate existence checks for these files — they only need to read them for content.

The 4-step validation sequence (check current, check directory, check .status.yaml, check config/constitution) is documented in `_preamble.md` as reference for what the command validates internally.

### Generic fab-Command Failure Rule

`_preamble.md` § Common fab Commands "Key behaviors" carries a generic failure rule covering every fab invocation, not just preflight: **any fab command that exits non-zero → STOP and surface stderr** — resumability handles the re-run. The rule is unconditional — there is no guard-marked exemption class (ye8r): `fab log command` can never trip the rule through internal failure because it owns its best-effort contract in Go — it always exits 0 given valid usage, surfacing internal failures as a stderr warning only (a cobra arg-count error is a usage error that exits 2 before RunE), so no shell guard is needed. The rule **defers to explicit per-skill handling** where a skill intentionally branches on a non-zero exit by design (e.g., `fab-proceed`'s active-change probe, `fab-discuss`'s context probe, `git-pr`'s already-shipped check, `fab-archive`'s archive-state check) — those carve-outs are unaffected. This closes the gap where only preflight (§2 step 2) had a stated non-zero-exit STOP and a mid-pipeline failure of any other fab command (e.g., `fab status finish`) had no defined handling, risking skills proceeding with silently diverged state.

### Selective Domain Loading

When operating on an active change, skills selectively load relevant memory files based on the change's scope. An Affected Memory entry is either **flat** (`{domain}/{name}`) or **sub-domained** (`{domain}/{sub-domain}/{name}` — used after an over-wide domain has been split by `docs-reorg-memory`). Loading is an **up-to-3-hop walk**:

1. Read the intake's Affected Memory section to identify relevant domains (and sub-domains)
2. **Domain index**: for each referenced domain, read `docs/memory/{domain}/index.md` — its `## Sub-Domains` table lists any sub-domains the domain contains
3. **Sub-domain index** *(only if the entry is sub-domained)*: when the referenced file lives in a sub-domain (3-part `{domain}/{sub-domain}/{name}` form), read `docs/memory/{domain}/{sub-domain}/index.md` next
4. **File**: read the specific memory file referenced — `docs/memory/{domain}/{name}.md` for a flat entry, or `docs/memory/{domain}/{sub-domain}/{name}.md` for a sub-domained entry
5. If a referenced domain, sub-domain, or file doesn't exist yet, note this and proceed without error (it will be created during hydrate)
6. Do not load unrelated domains — keeps context focused and efficient

A flat domain is just the degenerate 2-hop case (domain index → file); the sub-domain index hop is taken only when the Affected Memory entry carries the 3-part form. This matches `_preamble.md` § Memory File Lookup (uliv). The always-load layer loads root + domain indexes; its description acknowledges that a domain may contain sub-domains.

This applies to all skills operating on an active change, not just spec-writing skills.

### Standard Subagent Context

Every fresh subagent prompt instructs the worker to read the project files in `_preamble.md` § Subagent Dispatch (core) before it starts. This applies at every nesting level. `_dispatch.md` § Standard Subagent Context references that list for native, headless, and pane stage dispatch.

The standard subagent context includes:

**Required** (subagent reports error if missing):
- `fab/project/config.yaml`
- `fab/project/constitution.md`

**Optional** (skip gracefully if missing):
- `fab/project/context.md`
- `fab/project/code-quality.md`
- `fab/project/code-review.md`

This is a subset of the Always Load layer — it includes the 5 `fab/project/**` files but excludes `docs/memory/index.md` and `docs/specs/index.md` (which are navigation aids for the parent agent, not project principles needed by subagents).

**Nested dispatch**: When a subagent dispatches its own sub-subagent, the inner prompt MUST also include the standard subagent context instruction. The same 5 files are loaded at every nesting level.

**Relationship to Always Load**: The Always Load layer is what the parent agent reads. The Standard Subagent Context is what the parent agent instructs its subagents to read. The parent does not re-pass `docs/memory/index.md` or `docs/specs/index.md` to subagents — those are for the parent's own domain awareness.

**Continuation contexts.** Native continuations and same-stage pane rework use the project context the worker already holds. They carry the result obligation, terminal refresh, and block contract. Pane hydrate handoffs also carry the context instruction so the persisted prompt works for a fresh worker on restart. See `_dispatch.md` § Worker Continuation.

A terminal hand-off can use the Skill tool because the caller has no further sequencing to perform. `/fab-proceed` hands off to `/fab-fff` this way after dispatching its prefix steps. The rule lives in `_preamble.md` § Subagent Dispatch (core).

### Per-Stage Model Resolution

`_dispatch.md` § Stage Dispatch Procedure governs each fresh pipeline-stage dispatch. It uses the scoped resolution and all-empty guard in `_preamble.md` § Subagent Dispatch (core). A caller that assigns a role or stage resolves it immediately before dispatch and surfaces the YAML. The fixed stage-to-role map is `intake` → `session`, `apply`/`hydrate`/`review-pr` → `worker`, `review` → `review`, and `ship` → `quick`. Gig selects the CLI, model, and effort for the role. When gig is absent the resolver reports the built-in Claude fallback.

- **Output** is structured YAML carrying `selector`, `kind`, `role` (the gig role the stage maps to), gig's own answer verbatim under `result` (`result.cli`, `result.model`, `result.effort`, `result.command`, `result.can`, `result.skill_prefix`), `model_alias`, and an optional `dispatch:` mapping. `fab dispatch resolve` derives `dispatch` through the shared pane → native → headless descent. Native is represented by an **absent** `dispatch:` key; pane and headless include a labelled `rung` and fab’s composed shell `command`. Pane uses gig’s `start` argv. Headless uses gig’s `run` argv and prompt mode. A descent adds an `omitempty` `reason` after `command` carrying the skipped-rung causes (e.g. `native unavailable: model has no native alias`). Dispatch sites branch only on key presence: absent invokes the native Agent tool, present invokes `fab dispatch`. The mapping is surfaced for compliance and never executed by the skill; `fab dispatch start` re-resolves the same ladder. `model_alias` supplies the Agent-tool seam; CLI commands contain gig's resolved model verbatim.
- **Automatic adapter resolution is preference-bounded.** Pane requires tmux and a gig `start` argv, native requires gig's `can.native` and a resolved model that is empty or has a native Agent-tool alias, and headless requires `can.run` (gig's `run` argv). Selection begins at `dispatch.mode`, never ascends, and fails only when no reachable rung exists. `fab dispatch start|restart` perform the real tmux probe and may continue descending when tmux is unreachable. If their automatic selection lands on native, they fail before any dispatch-state write and direct the caller back to native dispatch; if `start`'s lands on **pane**, it fails the same way and directs the caller to `fab dispatch open`, since `start` launches only the headless arm. Explicit `--pane`/`--headless`, timeout, and server semantics retain precedence and hard-error on missing prerequisites. Successful automatic output reports either `mode: <rung> (preferred)` or `mode: <rung> (descended: <reasons>)`.
- **Recovery policy — bounded, sequencer-owned, composed OVER the five states (mnri).** Neither `fab dispatch` mode has in-harness supervision: a native sub-agent is retried on 5xx and its death is harness-reported, while a CLI or pane worker that exhausts its CLI's internal retry simply stops and one wedged at an error banner reads `running` forever. So the observation wiring carries its own bounded recovery, composed **over** the five states — **no state added or renamed, and the result-file contract and prompt obligations untouched**:
  - **Restart is tier 2's only recovery verb — never a nudge.** A stage dispatch carries no irreplaceable conversational state (fab checkpoints it into artifacts, so a relaunched worker resumes from the last `[x]`), which makes `fab dispatch restart <change> <stage>` cheap and deterministic; it relaunches from the persisted `{stage}-prompt.md`, so the sequencer needs no prompt in context, and it **re-derives the mode from the current environment** (a pane dispatch orphaned *by* a dead tmux server lands headless). See [runtime/dispatch.md](/runtime/dispatch.md) § `fab dispatch restart`.
  - **Budget: one restart per stage dispatch.** The sequencer tracks the budget in context only. Dispatch history records runs independently of that budget.
  - **`orphaned` spends it automatically**, after which the sequencer re-arms `wait` (whose ~2s liveness tick is what surfaced the death almost immediately). **`failed` gets no automatic restart** (a deterministic failure — bad config, a real test failure, a `124` timeout — would loop), though the sequencer MAY read the `fab dispatch logs --tail N` output and spend the **same** budget on a clearly-transient signature (provider 5xx / overload). **`failed (no-result)` always escalates and never restarts** — a contract violation needs eyes.
  - **Peek on suspicion**: on **every timeout-return of `fab dispatch wait`** — a `running` state printed after the `--timeout 300` bound expired, the same ~5-minute cadence — take a **read-only** peek — `fab dispatch logs --tail 40` (headless) or `fab pane capture [-L <server>] <pane>` (pane) — and classify three ways: (a) progressing ⇒ re-arm `wait`; (b) parked / dead-ended ⇒ `fab dispatch kill` + restart within the same budget; (c) awaiting genuine human input ⇒ **notify without killing**. `--timeout` is the peek **cadence carrier**, not a poll interval.
  - **Escalation** = surface the per-mode evidence + a `rk notify` **gated on `command -v rk`** (fail-silent per the rk universal rule) + stop per the stage's existing failure path. Escalation introduces no new state and no new transition — it is the stage's ordinary stop, reached only once recovery is exhausted.
  - **Against a WORKER the pipeline's verb set is exactly peek / kill / restart / notify / stop / reap — no send-keys, ever.** **`kill` handles recovery** within the restart budget. **`reap` reclaims eligible `done` panes** when `dispatch.reap_done` allows it. The sequencer defers reap for apply and auto-rework review. See [runtime/dispatch.md](/runtime/dispatch.md) § `fab dispatch reap`. Nudging and answering a delivered worker stay the operator's and the user's affordances: a pipeline nudge channel would fork the cross-adapter contract, since a native worker has none. The readiness gate's judgment rounds may type into a pane that holds no stage context. The existing-record check on takeover uses read-only capture when delivery is unconfirmed. See `_dispatch.md` § CLI-Adapter Dispatch for both procedures. `fab dispatch ready` and `deliver` refuse a mid-stage worker in code. The **pane subset carries the same policy** (`orphaned` gets the same one restart) while `failed`/`failed (no-result)` stay *unreachable* there rather than newly handled. The contract boundary is fixed in [`docs/specs/harness-adapters.md`](../../specs/harness-adapters.md) § Recovery is sequencer policy over these states.
- **The dispatch-prompt obligations bind ALL THREE adapters.** The result-file obligation, the standard-subagent-context instruction, and the terminal `fab status refresh <change>` epilogue are composed identically whatever adapter dispatches the stage; only the **delivery mechanism** varies — the dispatched prompt itself (native), the command's stdin (headless CLI), or a prompt file plus a one-line pointer typed in after spawn by `fab dispatch deliver` and verified against the screen (pane). On the pane adapter the result file is the *sole* completion signal, so that obligation is load-bearing there rather than merely contractual. For continuation prompts, see `_dispatch.md` § Worker Continuation. The same helper owns § CLI-Adapter Dispatch and § Dispatch-Prompt Obligations.
- **Empty model** ⇒ omit the dispatch `model` param entirely (inherit the sequencer/session model — today's behavior). **Empty effort** ⇒ omit the effort instruction (see § The two halves dispatch through two seams below).
- The resolver maps `<stage>` (or role) → fixed gig role → gig's answer `{cli, model, effort, command, can}`, then selects an adapter from the answer's independent capabilities. CLI, model and effort precedence is gig's (invocation flag → preset/role definition → CLI default). The stage→role mapping is fixed in Go; `gig preset` (or a repo `gig.yaml`, or a gig context hook) and `dispatch.mode` are the persistent configuration surfaces — fab has no agent config keys, and a retired one still on disk is ignored with one notice.

**User-directed per-stage overrides ride the SAME single call — and bind the NATIVE arm only.** When the user directs a CLI/model/effort for specific stages ("run review on codex", "apply on sonnet this once"), the dispatch site adds override flags to its **existing single** `fab dispatch resolve <stage> -o yaml` call — `--cli <name>` and/or `--model <id>` / `--effort <level>`, forwarded to gig as `--cli`/`--model`/`--effort` (see [runtime/clis-and-profiles.md](/runtime/clis-and-profiles.md) § `fab dispatch resolve`). A `--cli` swap re-derives model and effort from gig for the named CLI, so swapping to a CLI with no resolved model yields an empty `model` — pair it with `--model` when the stage should run a specific one. Nothing else about the seam changes: one resolve call per stage, the same two seams for a native dispatch, the same branch on `dispatch:` key presence, the same compliance-visibility obligation (an override makes *what* was resolved even more worth surfacing). There is **no new dispatch machinery and no persistent state** — an override is per-invocation, so "use codex for the next N stages" means passing the same flags on those N resolve calls.

**An invocation-time override reaches only the native Agent-tool arm and CANNOT move a stage onto CLI dispatch.** The `fab dispatch` launch verbs take no override flags — they re-resolve the stage through gig themselves — so an overridden profile is silently discarded there (the headless arm errors when the unoverridden CLI has no `run` argv; `open` launches the unoverridden CLI's `start` argv). A `dispatch:` mapping that appears **only because of an override** is therefore not actionable, and the two remedies are **not interchangeable**: dispatching natively with the overridden profile is executable only for a **within-claude** `--model`/`--effort` override, because the Agent tool's `model` param is a Claude-alias enum (`opus`/`sonnet`/`haiku`/`fable`) and a non-Claude model has no native seam to ride. That leaves a **gig preset** (`gig preset`) as the **sole executable path for a cross-CLI `--cli` override** — it is what `dispatch start`'s own re-resolution sees.

**The two halves dispatch through two seams (model param + prompt instruction) (m3d4).** The resolved profile has a model half and an effort half, and Claude Code consumes them through *different* seams: the **model** rides the Agent tool's `model` parameter (empty ⇒ omit/inherit); the **effort** is injected as an explicit imperative line in the dispatched subagent prompt — ``Operate at `<effort>` reasoning effort for this task.`` — because the Agent tool has **no `effort` parameter**. Empty effort ⇒ omit the instruction (mirroring the empty-model omit rule). The effort-via-prompt seam is imperfect and **not reliably honored**: the session-level reasoning effort dominates, so a sub-agent dispatched from a `high`-effort session generally keeps running at the session's effort whatever its prompt asks for (a known Claude Code limitation — GitHub issues #64033 and #39220 — not a fab bug). It is nonetheless the only per-sub-agent effort seam that exists; a first-class per-sub-agent `effort` param on the Agent tool would close it cleanly and is the **residual harness ask** ([`docs/specs/stage-models.md`](../../specs/stage-models.md) § Skill wiring — out of fab's control, not built).

**Effort asymmetry — the two arms are not equally reliable.** **Model** differentiation works on both dispatch arms. **Effort** differentiation is trustworthy only on the **CLI arms** — `fab dispatch` headless and pane — where the resolved effort rides `--effort` (or the CLI's equivalent) inside a *composed command line* the harness reads as configuration. On the **native Agent-tool arm** it rides a prompt instruction and is therefore **advisory**. Practical consequence: a project that genuinely needs a cheaper-thinking stage reaches for a cheaper *model* (or runs that stage through `fab dispatch`), not a lower effort on a natively-dispatched stage. See [`docs/specs/stage-models.md`](../../specs/stage-models.md) § Effort asymmetry.

**Compliance visibility (m3d4).** Each dispatch site MUST **surface the resolved YAML** — at minimum `result.cli`, `result.model`, `model_alias`, `result.effort`, and `dispatch:` presence — in the sequencer's own step output and carry the applicable model/effort values into the dispatch prompt. A skipped structured-resolution call (the sub-agent silently inherits the session profile) or a mis-resolved role is therefore **visible rather than silent**. There is no code-level guard fab can install (dispatch is harness-internal), so visibility is the available seam; the preamble core requires flagging an all-empty resolution and stopping before dispatch.

**Harness-adapter boundary (Claude Code).** The resolution (stage→role→`{model, effort}`) is **CLI-neutral**; injecting it into the actual dispatch is **harness-specific**. For Claude Code the model adapter is the **Agent tool's `model` parameter** and the effort adapter is the subagent-prompt instruction above. One concrete harness detail: the Agent tool's `model` param is a **hard enum of short aliases** (`opus`/`sonnet`/`haiku`/`fable`), **not** the full versioned id (`claude-opus-4-8`) in the YAML `model` key — so Agent-tool dispatch reads **`model_alias` from `fab dispatch resolve <stage> -o yaml`**, which carries the deterministic Go-side translation (prefix-matched so dated variants resolve; empty for non-Claude IDs, which have no native seam); no agent hand-maps the id. The native seam never sees a non-empty alias-less model — such a role resolves a `dispatch:` mapping instead — so an empty `model_alias` on the native branch means an empty model: omit the Agent tool's `model` and inherit the session model. Named explicitly as the Claude-Code adapter, not as universal truth; the coupling is not new (fab's entire subagent-dispatch design is already Claude-Code-shaped), so per-stage selection is exactly as portable as fab's existing dispatch.

**Review resolves once per fresh dispatch.** The sequencer runs `fab dispatch resolve review -o yaml` once for each fresh launch of the single review worker (pag2). A continued review worker keeps the profile it received at launch (2izi). See [pipeline/execution-skills.md](/pipeline/execution-skills.md) § Shared Pipeline Bracket.

**Per-stage selection applies on every dispatched post-intake stage (fgxx).** Per-stage selection is a property of dispatched sub-agent runs. `/fab-continue` (a one-stage sequencer) resolves `fab dispatch resolve <stage> -o yaml` and dispatches every post-intake stage's block, and the `/fab-ff`/`/fab-fff` drivers do the same in their full lane — so structured resolution applies uniformly across apply/review/hydrate regardless of caller. The one post-intake **foreground** path is the drivers' **light lane** (≤ 5 plan tasks, or `--light`): apply task execution and hydrate (and, for `/fab-fff`, ship) run **inline** in the sequencer's own context — no dispatch and no YAML stage resolution (see [pipeline/execution-skills.md](/pipeline/execution-skills.md) § Shared Pipeline Bracket); review stays dispatched in both lanes. Intake is pre-boundary — it runs in the main session, so no dispatch resolves a role for it. The residual advisory case covers any stage executed with **no dispatch at all** (inline light-lane stages, or a stage skill genuinely run standalone): fab cannot switch the session model mid-run, so such execution MAY note "this stage is configured for X; you're on Y" but MUST NOT attempt to switch. The effort half of the profile is injected via the subagent-prompt instruction (see § The two halves dispatch through two seams above); the lone remaining residual is a first-class per-sub-agent `effort` param on the Agent tool, a harness ask outside fab's control.

**Prefix steps and self-managed stages.**

- `/fab-proceed` resolves `quick` for `/fab-switch` and `/git-branch`, and `session` for the `_intake` Create-Intake Procedure. Those native dispatches follow `_preamble.md` § Subagent Dispatch (core).
- `/fab-continue`, full-lane `/fab-fff`, and `/fab-adopt` use `_dispatch.md` § Self-Managed Stage Dispatch (ship/review-pr) for the applicable stages. The dispatched git skill receives the full change folder name and owns its stage transitions.

See [Configuration](/_shared/configuration.md) for dispatch settings, [CLIs and Profiles](/runtime/clis-and-profiles.md) for resolution, and [Worker Run History](/pipeline/execution-skills.md#worker-run-history) for how the sequencer records fresh and continued native profiles.

### SRAD Protocol (via the `_srad` Helper)

Skills load the SRAD autonomy framework through `helpers:` or an explicit in-body read. `/fab-continue` uses an in-body read for intake regeneration and Plan Generation. Its intake regeneration places Tentative assumption markers under the same rules as the other intake writers. The always-load layer carries a pointer in `_preamble.md` § SRAD Autonomy Framework. The framework defines:
- **SRAD scoring table** — four dimensions evaluated on a continuous 0–100 scale per decision point
- **Fuzzy-to-grade mapping** — composite score via weighted mean (w_S=0.20, w_R=0.30, w_A=0.30, w_D=0.20) (4yi8), mapped to **indicative-only** grades via half-open bands: composite ≥ 80 Certain, 50 ≤ c < 80 Confident, 20 ≤ c < 50 Tentative, else Unresolved (the bands align with the demerit penalty-curve knees; the grade is derived from the composite and never read by the score formula) (4yi8)
- **Critical Rule** — surface genuine unknowns by asking at intake or recording a deferred
  Unresolved row in a promptless dispatch. The scoring formula applies the row's penalty.
  `_srad.md` § Critical Rule owns the defer-and-surface behavior.
- **Confidence grades** — Certain, Confident, Tentative, Unresolved with corresponding artifact markers
- **Worked examples** — three examples in a compact one-liner style
- **Artifact markers** — `<!-- assumed: ... -->` for Tentative, `<!-- clarified: ... -->` for resolved assumptions
- **Assumptions Summary Block** — standard format with required `Scores` column for per-dimension data; all four grades (Certain, Confident, Tentative, Unresolved) recorded

The companion confidence-scoring internals — the `.status.yaml` `confidence:` schema, the score formula (the demerit model (4yi8): `score = clamp(5.0 − Σ penalty(composite), 0, 5)`, no coverage factor and no `expected_min` in the score path), and the status-template notes — live in `_cli-fab.md` § fab score (extended) (zc9m). Agents never compute the score: `fab score` (Go) does, reading `intake.md` as the sole scoring source. `_preamble.md` § Confidence Scoring points to `_cli-fab.md` § fab score (extended) for the single flat-3.0 intake gate via `fab score --check-gate --stage intake`. Under Template, that section records how `/fab-new` and `/fab-draft` persist the intake score through `_intake.md` Step 7 and how `/fab-clarify` re-persists it after resolving assumptions. The preamble's Confidence Scoring section also points to `fab-clarify.md` Step 2 (Suggest Mode) for bulk confirmation (see [pipeline/clarify.md](/pipeline/clarify.md)).

### Next Steps Convention (State Table, Scoped MUST)

The `_preamble.md` preamble defines the **state-keyed Next Steps Convention**. Skills derive their `Next:` line from the State Table unless the skill's own **output instructions** define a different ending (its Output section or its report step — `/code-reorg` and `/code-dedupe` opt out in their report step). The discussion skills define their ready signals in Output, and `/git-pr` and `/git-pr-review` define their own completion output (y6k7). The convention includes:

1. **State Table** — 10 states (none, initialized, intake, apply, review pass, review fail, hydrate, ship, review-pr pass, review-pr fail) each mapping to available commands and a default. The `hydrate` row routes to `/git-pr`; the `ship` row routes to `/git-pr-review` — ship is the automatic pipeline's terminal stage, and `/git-pr-review` is the manual-triage command for the still-`pending` review-pr stage; the `review-pr (pass)` row carries **no commands** (`—`), while `review-pr (fail)` routes to `/git-pr-review`. `/fab-archive` appears in no row — it is post-merge housekeeping, never a routed next command (see *Archive Is Never a Routed Next Command* below)
2. **State derivation rules** — how to determine the current state from `config.yaml` existence, `.fab-status.yaml`, and `.status.yaml` progress map
3. **Lookup procedure** — determine state, look up in table, output default first
4. **No-command terminal state** — when the state reached has no available commands (the `review-pr (pass)` row), the skill omits the `Next:` line and prints `Pipeline complete.` instead; `/fab-ff`'s and `/fab-fff`'s existing `Pipeline complete.` + `Next: {per state table}` rendering is unaffected, because their terminal states (`hydrate` and `ship` respectively) still carry a command
5. **Activation preamble** — when a skill creates/restores a change without activating it (`/fab-draft` always, `/fab-archive restore` without `--switch`), the `Next:` line includes a `/fab-switch {name}` instruction before state-derived commands (`/fab-new` auto-activates and does not need it)

No skill duplicates or maintains its own suggestion logic — skills on the default path derive from this single canonical table.

### Exception Skills

The exception set is **declared by the skill files themselves** (the preamble never enumerates it) (d9rs). The shipped override set (d9rs), per each skill's own `## Context Loading` section (or header context note):

- `/fab-setup` — declares mode-specific loading in Context Loading. Bootstrap skips the always-load layer on first run and loads it on re-runs when available. Config, constitution, and migrations use their respective project files.
- `/fab-switch` — navigation only (requires no always-load files) (zc9m)
- `/fab-status` — declares minimal context for read-only status display. `fab preflight` checks that config and constitution exist.
- `/docs-hydrate-memory` — ingests/generates memory content, doesn't pre-load the landscape (carries an explicit `## Context Loading` override section) (d9rs)
- `/fab-help` — uses no context at all
- `/fab-archive` — none beyond preflight (`fab change archive` reads `intake.md` and the backlog itself)
- `/docs-hydrate-specs`, `/docs-reorg-memory`, `/docs-reorg-specs`, `/docs-distill-memory` — load their own doc-tree working sets and run without config, constitution, or an active change. `/docs-hydrate-specs` and `/docs-reorg-specs` read config when present to determine index ownership. `/docs-distill-memory` reads each target domain's topic files and only §3.2–§3.3 of `$(fab kit-path)/reference/fkf.md`; a no-arg invocation first runs a read-only heuristic survey across all domains, then loops every flagged domain sequentially — one domain per approval unit — see [distill](/memory-docs/distill.md)
- `/fab-proceed` — skips preflight/context loading itself, delegating all pipeline context loading to `/fab-fff` (header context note)
- `/fab-incognito` — loads a reduced 5-file `fab/project/` set (`config.yaml`, `constitution.md`, plus the three optional files) and skips **both doc indexes**; its payload is the process helpers (`_preamble` + `helpers: [_pipeline, _intake, _srad, _generation, _review, _dispatch]`) and a frontmatter-only catalog of every deployed skill, with skill bodies and the `_cli-*` partials lazy-loaded on demand. It then holds a **Standing Session Rule** for the rest of the discussion: no file under `docs/memory/` or `docs/specs/` is opened and Memory File Lookup is suspended, except a file the user names (opened without its index walk); the rule binds the discussion only — a later user-invoked skill follows its own Context Loading section. Read-blind, not trace-free: the invocation is logged via `fab log command` to the active change's history when one exists (nothing is written with no active change). Sibling of `/fab-discuss` with the opposite load profile (znw8)


**Discussion orientation**. `/fab-discuss` loads the full seven-file always-load layer. `/fab-incognito` loads the helper and catalog context defined by its override. Both use `fab resolve --folder --or-none` and show “No active change” on `(none)`. When a change resolves, `fab status display-stage <change>` supplies the stage and state, including a parked review failure. On `review-pr:done` or `review-pr:skipped`, the skill checks `fab status progress-map <change>` and reports completion only when every stage is `done` or `skipped`. Both skills skip preflight, leave change artifacts unopened, and end with their Output section's ready signal (y6k7).

## Design Decisions

### Archive Is Never a Routed Next Command
**Decision**: `/fab-archive` appears in no row of the Next-Steps state table — it is removed from the routing table entirely rather than demoted from default.
**Why**: archiving is post-merge housekeeping whose timing fab cannot observe — the user merges by hand, sometimes days later, often in batches (PR #690 archived 9 changes at once). A routing entry that is only sometimes correct is precisely what produces the repeated "Should I run fab archive?" question. Archiving early also actively breaks the remaining manual stage: the resolver skips `archive/`, so `/git-pr-review <change>` hard-STOPs on an archived change.
**Rejected**: keeping `/fab-archive` listed but non-default (still mentioned on every completed change, so the prompt persists); adding a per-skill suppression rule (treats the symptom, leaves the wrong entry in the table).
*Introduced by*: 261008-or8g-ship-copilot-request-drop-archive-nudge

### Incognito Anchors a Redesign Discussion on Operative Behavior, Not Documented Narrative
**Decision**: `/fab-incognito` is a standalone sibling of `/fab-discuss` with its own `## Context Loading` override — it loads the process helper partials and a frontmatter-only skill catalog, skips `docs/memory/index.md` and `docs/specs/index.md`, and holds a Standing Session Rule against opening memory or specs for the rest of the discussion. Skill bodies and the `_cli-*` partials open only on demand.
**Why**: present-truth memory anchors an agent to defend what exists, so redesign proposals get pattern-matched onto the current structure; the fab *process* lives in the deployed skills, not in memory, and the load-time difference alone is small (fab-discuss loads only the two indexes) — the durable lever is a skill-owned rule that suspends Memory File Lookup for the session. The constitution stays loaded because its MUST rules are the guardrails a redesign must still respect. "Clean context" is a misnomer: ~120 KB of helpers is a different anchor, not less context, which is why the ~834 KB of skill bodies stay lazy.
**Rejected**: a `--incognito` flag on `/fab-discuss` (hides the affordance and makes the very Context Loading section the preamble points readers at conditional); loading every deployed skill body up front (size); enforcing the rule mechanically (hooks or file-access denial — Constitution I keeps it a prompt-level obligation).
*Introduced by*: 260915-znw8-fab-incognito-skill

### Discussion Orientation Uses Status Queries
**Decision**: Use `display-stage` for orientation and `progress-map` to confirm completion when the display stage is `review-pr:done` or `review-pr:skipped`.
**Why**: The display query surfaces parked failures. Its last resolved stage can be `review-pr` while an earlier stage is pending, so completion requires the full progress map.
**Rejected**: `current-stage` for orientation because it routes work and can omit a parked failure. Deriving the display stage from the manifest because that duplicates the CLI's ordering rules.
*Introduced by*: 261204-y6k7-prose-sweep-intake-git-skills

### Pipeline Skills Load the Dispatch Procedure and Follow CLI Reference Pointers
**Decision**: Pipeline sequencers load `_dispatch` and follow its pointers to `_cli-fab-pane.md` for command details.
**Why**: Sequencers need the stage procedure, while the CLI reference is needed only for specific command contracts. A pointer keeps runtime facts in the CLI reference and limits the material loaded for native dispatch.
**Rejected**: Declaring the entire CLI reference as a pipeline helper, which adds it to every run.
*Introduced by*: 260910-si4k-operator-rk-mandatory-helper-split

### Dispatch Sections Keep Their Heading Names
**Decision**: The sections extracted into `_dispatch.md` retain their heading text.
**Why**: Stable headings let consumers change the file name in section references while preserving their targets.
**Rejected**: Renaming sections during extraction, which would require changing both file names and section references.
*Introduced by*: 261204-1tz5-dispatch-helper-extraction

### The CLI Adapter Observes by Blocking Wait, Run at the Harness's Notify-on-Exit Seam
**Decision**: The `dispatch:`-present arm observes its worker with a single blocking `fab dispatch wait <change> <stage> --timeout 300`, **preferably launched as a background command** so the harness re-invokes the sequencer when it exits (in Claude Code, Bash `run_in_background`); a harness with no such seam runs the identical command as a plain **foreground blocking call**. A `running` return means the bound expired and IS the peek-on-suspicion moment; every other state routes into the unchanged five-state handling.
**Why**: The native Agent-tool adapter was already push — the harness wakes the sequencer when a background sub-agent finishes — so the turn cost was specific to the CLI path, where `fab dispatch` sits outside the harness. Converting that path back to push needed no new channel, only the existing background-command seam plus a verb that blocks instead of returning immediately: one blocking call collapses what used to be hundreds of `fab dispatch status` turns into one wake-up when something actually happens. Bounding it at 300s reproduces the former "peek every 10th poll at 30s" cadence **exactly**, so the recovery policy's timing is preserved while the turns that used to count it are gone. Documenting the foreground fallback keeps `docs/specs/harness-adapters.md` honest as a cross-harness contract — it must not assume a Claude-Code-only seam — and even degraded it is a 10× turn reduction.
**Rejected**: A worker-initiated push into the sequencer's pane via tmux `send-keys` — delivery is documented-flaky (the printed-prompt trap), it would fork the cross-adapter contract (a native worker has no such channel), and it inverts the pipeline's own never-send-keys rule, which forbids typing at a worker for the same reasons in the other direction. An unbounded `wait` (drops peek-on-suspicion entirely — a worker parked at an error banner reads `running` forever). A shorter bound (reintroduces turn cost for no policy benefit). Leaving the poll loop in place (its cost scales with stage duration, and pane dispatch — the adapter that exists for long watchable stages — paid it worst).
*Introduced by*: 260806-mkfj-dispatch-wait-event-driven

### The Descent Ladder Preserves the `dispatch:` Key-Presence Branch
**Decision**: `fab dispatch resolve` and `fab dispatch start|restart` share one preference-bounded adapter selection rule. Native omits `dispatch:`; pane and headless include the corresponding labelled rung and CLI command. Skills keep the same two-way key-presence branch, observation loop, recovery policy, and prompt obligations.
**Why**: The resolver value is visibility, not an executable handoff: `fab dispatch start` re-resolves against current tmux reachability. Keeping the transport detail behind the existing presence seam adds pane/native/headless selection without multiplying branches across every driver skill.
**Rejected**: A third resolver line, skill-side config interpretation, executing the resolver's value directly, or separate ladders for resolution and process launch.
*Introduced by*: 260808-yilt-dispatch-mode-descent-ladder

### Tier 2's Recovery Verb Is Restart, Never a Nudge
**Decision**: The sequencer→worker tier (tier 2) recovers a stuck or dead stage worker by `fab dispatch restart` — bounded at exactly one restart per stage dispatch, held in the sequencer's own context — and by nothing else. The pipeline's verb set is exactly **peek** (read-only), **kill**, **restart**, **notify**, **stop**; it never sends keystrokes to a worker. Peek-on-suspicion classifies a still-`running` result-less worker three ways, and only the parked/dead-ended class is killed — a worker awaiting genuine human input is notified about, never answered and never killed.
**Why**: The operator→session tier (tier 1) nudges because a *session* carries irreplaceable conversational state. A *stage dispatch* is the inverse: fab checkpoints stage state into artifacts (`plan.md` task checkboxes, the result-file contract, idempotent stages), so a relaunched worker resumes from the last `[x]` and restart is deterministic and nearly lossless. Send-keys delivery is separately documented-flaky (the printed-prompt trap, the probe-then-retype choreography), and a pipeline nudge channel would fork the cross-adapter contract, since a native Agent-tool worker has no such channel at all. Boundedness is what keeps recovery from becoming liveness-at-all-costs: an unbounded loop against a provider that is 5xx-ing platform-wide only burns tokens. Context-local budgeting limits retries without adding a persisted recovery counter. Losing context can permit one extra restart.
**Rejected**: A sequencer→worker send-keys/nudge channel (fragile TUI delivery, a cross-adapter contract fork, and a duplicate of the operator's job). A supervisor daemon, timer, or background sweep (the only clock is the one inside a foreground `fab dispatch wait` the sequencer itself invoked — fab's no-magic-background-work posture). An on-disk recovery counter would require reset semantics. Reading the event log to reconstruct the budget would make best-effort telemetry part of recovery policy. Auto-answering a worker's prompt (steering stays human).
*Introduced by*: 260806-mnri-dispatch-worker-lifecycle-supervision

### `failed` Recovery Is Sequencer Judgment; `orphaned` Is a Rule
**Decision**: `orphaned` spends the single restart budget **automatically**. `failed` gets **no automatic** restart, but the sequencer MAY read the `fab dispatch logs --tail N` output and spend that **same** budget on a signature it can positively read as transient (provider 5xx / overload / rate-limit exhaustion); anything else stops. `failed (no-result)` always escalates and never restarts.
**Why**: The two states carry different information. `orphaned` means no exit code was ever recorded — a death (reboot, `kill -9`, a closed tmux window), transient by nature, so a rule is safe. `failed` carries a real exit code and is usually deterministic (bad config, a genuine test failure, a `124` timeout), so any automatic rule either loops on deterministic failures or under-recovers on transient ones. Because the sequencer is an agent rather than a script, it can read a log tail — so encoding judgment at that seam beats encoding a rule that must be wrong in one direction. `failed (no-result)` is a contract violation (clean exit, no result file), which needs eyes rather than retries. Recovery composes **over** the existing states: none is added, renamed, or re-tabled, and the result-file contract and prompt obligations are untouched.
**Rejected**: Auto-restarting `failed` too (loops on deterministic failures). A provider-5xx pattern matcher in Go (fab would own a rotting per-CLI signature list — and the classification seam already sits in an agent that can just read the text). Treating `failed (no-result)` as recoverable (a contract violation looped is a contract violation hidden).
*Introduced by*: 260806-mnri-dispatch-worker-lifecycle-supervision

### `model_alias` — Deterministic Go-Side id→alias Translation at the Agent-Tool Seam
**Decision**: The Agent-tool model half reads `model_alias` from `fab dispatch resolve <stage> -o yaml`, which emits the Claude-Code short alias (`opus`/`sonnet`/`haiku`/`fable`) alongside the resolved `model`. CLI-dispatched commands compose the resolved model verbatim (the `claude` CLI takes versioned IDs and aliases alike), while the **Agent tool's `model` param** is a hard JSON-schema enum (`["sonnet","opus","haiku","fable"]`) that rejects versioned IDs. The mapping lives in `agent.ModelAlias` (`internal/agent`, alongside the role tables + resolution): prefix-matched (`claude-opus-` → `opus`, etc.) so dated variants (`claude-haiku-4-5-20251001` → `haiku`) resolve, and a model that already is an alias — the built-in fills — is carried through as itself (`agent.IsModelAlias`); an empty/non-Claude alias means no native model seam, and the resolver therefore never selects the native rung for a non-empty model with an empty alias (`agent.HasNativeModel`). The deprecated line projection retains `--alias` as its frozen compatibility adapter.
**Why**: This **replaces the prompt-side hand-mapping of PR #413** (m3d4) — the prose instruction "the sequencer maps the resolved id → alias at the dispatch seam," which told every dispatching agent to translate the id by hand on each dispatch. The live failure this fixes *was* an agent fumbling exactly that hand-map (it passed `claude-opus-4-8` verbatim into the Agent tool's `model` param, hitting "Invalid tool parameters"). Encoding the map in Go at the harness-adapter boundary `stage-models.md` already names makes the failure mode impossible to reproduce. The shipped Claude fills are themselves aliases (see [runtime/clis-and-profiles.md](/runtime/clis-and-profiles.md) § `fab agent` (the `model_alias` rule)); `model_alias` is what keeps a user's versioned-ID pin dispatchable natively.
**Rejected**: (a) Keeping the #413 prompt-only hand-mapping (brittle; the failure mode that prompted this change). (b) Threading a bool into `formatAgentProfile` (couples the formatter to a flag it doesn't need — the empty-model branch already does the right thing because `ModelAlias("")` → `""`). (c) Making `--alias` a Claude-only validator that errors on non-Claude IDs (would break the CLI-neutral pass-through).
*Introduced by*: 260613-yky7-resolve-agent-alias-flag; *Updated by*: 261117-vyrt-claude-fills-opus-sonnet-aliases

### The Preamble Points to Opt-In Rules
**Decision**: `_preamble.md` points to `_srad.md` for autonomy, `_cli-fab.md` for score mechanics, and `fab-clarify.md` for bulk confirmation. Skills declare helper and context overrides in their own files. `/fab-clarify` is interactive, with no invocation protocol to load.
**Why**: Putting rules where their consumers load them reduces repeated context and keeps one owner for each rule. The machine-readable clarification mode had no callers.
**Rejected**: Keeping a dormant machine-readable mode and prefix for future use. Maintaining a fixed list of exceptions in the preamble.
*Introduced by*: 260611-zc9m-preamble-context-diet. *Updated by*: 261204-hq51-skill-correctness-drift-fixes.

### Exception Set Rule-Derived, Never Enumerated in the Preamble
**Decision**: `_preamble.md` §1 never names the exception skills. The authoritative source for any always-load override is the skill file itself — its `## Context Loading` section or an explicit context note near its header.
**Why**: An enumerated exception list drifts: the preamble's list named four skips while the shipped override set was larger (`/fab-help`, `/fab-archive`, `/docs-hydrate-specs`, `/docs-reorg-memory`, `/docs-reorg-specs`, and `/fab-proceed` all declare their own context behavior). A rule keyed on the skill file is self-maintaining — a new self-exempting skill needs no preamble edit. Every exception skill carries its own override for the rule to key on (`/docs-hydrate-memory` carries an explicit `## Context Loading` section for exactly this reason).
**Rejected**: Keeping the preamble enumeration in sync by hand — it had already drifted once when the rule replaced it.
*Introduced by*: 260612-d9rs-docs-reality-sweep

### A Live Consumer-Set Enumeration Is Swept as a CLASS, Not as a File List
**Decision**: Adding a consumer to a shared helper obliges a sweep whose unit is the **class of prose constructs the addition invalidates**, not the set of files a reviewer named. The class is defined **behaviorally**: a file enumerates a consumer set whenever it lists *which skills do a thing the new consumer does* — not merely when it lists `helpers:` declarations. It spans name lists, **count words** ("all six declaring skills", "the remaining two"), **coverage notes** that assert a subset is accounted for by other means, **parallel twin tables** (the phase-symmetry table above exists byte-parallel in [memory-docs/templates.md](/memory-docs/templates.md) — every row moves together, including rows for helpers other than the one that prompted the edit), and **ASCII flow diagrams** (a diagram line is live prose and drifts identically). The binding procedure is enumerate-the-class-first, adjudicate every hit with explicit reasoning, sweep the parallel restatement of every line edited, then self-verify by re-running the greps. Append-only `log.md`/`log.seed.md` and dated finding archives are frozen historical records and are excluded. (4v91)
**Why**: A coverage-note omission is a live *functional* defect, not a stale count — a skill using `_srad` that finds no posture, interruption budget, or escape valve for itself in `_srad.md` has an actual behavioral hole, and a skill reading that it places no `<!-- assumed: -->` artifact markers leaves its own Tentative rows invisible to `/fab-clarify`'s scan. One canonical sentence commonly has five or six live homes across `src/kit/skills/`, `docs/specs/`, and `docs/memory/`, each in different wording, so the sweep must grep the **claim** and not the phrase — the score-persister claim alone appears as "persist the intake score" / "Computation" / "Computed by" / "who scores, when" / "writes the intake score". A file-tracking sweep cannot terminate, because the defect is a property of the construct class rather than of any file.
**Rejected**: Fixing the reported site list and shipping — three consecutive attempts did exactly that and the identical defect survived one hop out each time (name lists → count words → a byte-parallel spec copy). Name-matching rather than behavioral membership — it wrongly edits near-miss enumerations (an ID-collision set a natural-language-input consumer never joins; a change-creation inventory keyed on activation behavior).
*Introduced by*: 260728-4v91-add-fab-dedupe-skill

### External Sub-Domain Addressing (Up-to-3-Hop Selective Load)
**Decision**: When an over-wide domain is split into sub-domains, the sub-domain file is addressed **externally** — the Affected Memory contract, the always-load layer, and selective loading all gain a `{domain}/{sub-domain}/{file}` form. Selective domain loading becomes an up-to-3-hop walk: domain index → (only if the entry is sub-domained) sub-domain index → file. A flat domain stays the degenerate 2-hop case (no sub-domain index hop, byte-identical to pre-change behavior).
**Why**: External addressing makes sub-domains first-class and navigable — there is no "find-the-file-anywhere-under-the-domain" resolver ambiguity (the failure mode of the Internal/duplicate-truth-file alternative). loom's historical External-style index churn was the *hand-edited-index* problem, eliminated by generated sub-domain indexes (`fab docs-index docs/memory` writes them too) (tciy), so External's only historical downside is moot; its upside (explicit, navigable addressing) stands.
**Rejected**: Internal addressing (sub-domain files resolved by search under the domain) — re-introduces resolver ambiguity and a duplicate-truth-file failure mode. A flat-only model (never sub-dividing) — leaves over-wide domains (e.g. `fab-workflow` at 20 files > ~12) with no structural escape valve.
*Introduced by*: 260607-sx7a-reorg-memory-shape-rebalance

### Smart Loading for All Skills on Active Changes
**Decision**: Expanded "Memory Lookup" from spec-writing-only to all skills operating on an active change.
**Why**: Agents need domain awareness for planning, implementation, and review — not just spec writing.
**Rejected**: Per-skill opt-in — too much maintenance overhead and easy to miss new skills.
*Introduced by*: 260207-q7m3-separate-hydrate-smart-context

### Always Load docs/specs/index.md
**Decision**: Added `docs/specs/index.md` to the "Always Load" layer as a 4th baseline file.
**Why**: Gives every skill awareness of the specifications landscape (pre-implementation design intent) alongside the documentation landscape. The index is lightweight and human-curated, so context cost is minimal.
**Rejected**: Loading design index only when relevant — same inconsistency risk as with memory/index.md.
*Introduced by*: 260207-bb1q-add-specs-index

### Always Load docs/memory/index.md
**Decision**: Added `docs/memory/index.md` to the "Always Load" layer alongside config.yaml and constitution.md.
**Why**: Gives every skill baseline awareness of the documentation landscape. The index is lightweight (a table of domains), so the context cost is minimal.
**Rejected**: Loading only when needed — would require each skill to independently decide, leading to inconsistency.
*Introduced by*: 260207-q7m3-separate-hydrate-smart-context

### Flatten Helper Include Tree
**Decision**: `_preamble` is the sole universal helper. Consumers declare additional partials or read them at explicit points of use.
**Why**: Direct loads make each skill's context visible and keep unrelated procedures out of the universal layer. The preamble carries common commands and native dispatch essentials, so unrelated skills can use those rules without loading pipeline-stage machinery.
**Rejected**: Transitive helper includes, which obscure what the consumer needs and are easier to skip. Prompt caching, which cannot make a skipped instruction available.
*Introduced by*: 260418-or0o-flatten-skill-helpers

### Standard Subagent Context as Centralized Template
**Decision**: `_preamble.md` § Subagent Dispatch (core) owns the standard five-file project context. Stage prompts use that list through `_dispatch.md` § Standard Subagent Context.
**Why**: Each skill that dispatched subagents maintained its own context list, creating silent quality gaps (forgotten files) and drift risk (new files not propagated). Centralizing in `_preamble.md` ensures all subagents — at any nesting depth — inherit project principles automatically.
**Rejected**: Including `docs/memory/index.md` and `docs/specs/index.md` in subagent context — these are navigation aids for the parent agent, not project principles needed by subagents.
*Introduced by*: 260318-dzze-standard-subagent-context

### Deployed Skills Own Their Rules Across the Deploy Boundary
**Decision**: Within `src/kit/`, the owner-or-pointer convention is bounded by the deploy boundary — a deployed file may point only at something that also deploys (kit skills, `fab` commands, `fab/project/` files, `$(fab kit-path)/…` assets, host convention paths). When the genuine owner is a fab-kit-only doc, the skill restates the operative rule and becomes the owner for deployed purposes; the doc points back at the skill.
**Why**: Following owner-or-pointer in good faith produced thirteen dead pointers across four PRs, because inside fab-kit every path resolves. The rule that prevents drift had no notion of where the file would be read.
**Rejected**: Shipping the specs into customer repos (Constitution V: the kit content tree is never copied); an attribution marker allowing bare external paths (a bare relative path is equally dead in a customer repo, and the customer report flagged exactly such an attributed path).
*Introduced by*: 260910-d5tk-deployed-skills-no-fabkit-paths
