# Per-Stage Model Selection — fab maps stages to gig roles

> **Status:** Design intent, implemented. Which agent CLI, model and effort plays a role is
> **gig's** decision (`gig who <role> --json`; presets, hooks and a repo `gig.yaml` are gig's levers).
> fab keeps exactly three things: the fixed **stage → gig role** map, the **dispatch decision**
> (which rung — pane, native or headless — hands a stage to its worker), and the
> **query** that reports both, `fab dispatch resolve <stage|role> [-o yaml]`. The fab-side `clis:`
> table, the two depth knobs (`agent.session` / `agent.workers`), `agent.profiles`, `agent.preset`,
> `agent_presets`, the six fab roles (`default`, `operator`, `doing`, `review`, `hydrate`, `fast`)
> and `fab agent` / `fab resolve-agent` were removed in 261202-8ixj (gig took over in 261202-6lnw).
> Earlier designs of this document (260613-l3ja, 260806-j9nh) are superseded.

Fab runs a six-stage pipeline (`intake → apply → review → hydrate → ship → review-pr`). Without
per-stage selection every stage runs on whatever model the session was launched with. With it, a
user can run judgment-heavy stages (review) on a high-end model and effort while a mechanical stage
(ship) runs cheaper — by choosing a **gig preset**, never by editing fab config.

---

## Vocabulary

| Term | Meaning |
|------|---------|
| **role** | One of the four gig roles fab uses — `session` (who you talk to), `worker` (who does the work), `review` (who checks the work), `quick` (who does the small stuff). gig ships others and lets tools register more; fab asks for none of them. A role is *what an agent is for*. |
| **answer** | gig's `result` for a role: `{cli, model, effort, command{start,run,prompt}, env, can{run,effort,resume,native}, skill_prefix}`. What a role resolves *to*. |
| **stage** | A pipeline stage. fab maps each to one gig role (below). |
| **rung** | How a stage is handed to its worker: `pane` (tmux pane, `fab dispatch open → ready → deliver`), `native` (the harness's Agent tool) or `headless` (detached `fab dispatch start`). Chosen by fab, from `dispatch.mode` and the answer's capabilities. |

---

## The fixed stage → gig role map (fab-owned, NOT overridable)

| stage | gig role |
|-------|----------|
| intake | session |
| apply | worker |
| review | review |
| hydrate | worker |
| ship | quick |
| review-pr | worker |

fab uses gig's `session`, `worker`, `review` and `quick` roles; it does not use gig's `orchestrator` role, and the session that sequences a pipeline is an ordinary `session`.

This is Go policy (`internal/agent/gigroles.go`), not user data: the user's lever is `gig preset`,
which changes what a role resolves to. Those four roles also resolve as themselves
(`fab dispatch resolve session`), which is how `/fab-proceed`'s prefix steps ask — `session` for the
`_intake` create-intake dispatch, `quick` for `/fab-switch` and `/git-branch`. fab's former role
names (`default`, `operator`, `doing`, `fast`) and `hydrate` *as a role* are gone: `hydrate` is a
stage (→ `worker`), and anything that is neither a stage nor a shipped role is a usage error.

Review runs on its own `review` role so the author (`worker`) and the critic can differ; gig's
shipped presets give them different models where the user chooses so. The single review sub-agent
works in a context separate from the apply author and judges the diff on its own merits. A different
model is a cost choice.

---

## The query — `fab dispatch resolve`

A pure query (no side effects, no `.fab-dispatch/` state, no change argument), run by every
dispatch site immediately before it dispatches a stage. It asks `gig who <role> --json` in the
current directory and returns the stage's role, gig's schema-1 answer (the `result` keys fab knows), and fab's dispatch
decision:

```yaml
selector: review          # what was typed
kind: stage               # stage | role
role: review              # the gig role asked for
result:                   # gig's schema-1 `result` object (the keys fab knows)
  role: review
  registered: true
  preset: claude-codex
  cli: codex
  model: gpt-5.6-sol
  effort: xhigh
  command: { start: [...], run: [...], prompt: stdin }
  env: {}
  can: { run: true, effort: [low, medium, high, xhigh], resume: false, native: false }
  skill_prefix: $
model_alias: ""           # fab-derived: the native Agent-tool alias for a Claude model, else ""
dispatch:                 # ABSENT exactly when the native rung resolves
  rung: headless          # pane | headless
  command: codex exec ...
  reason: "pane unavailable: no tmux; native unavailable"
```

- `--cli`, `--model` and `--effort` are forwarded to gig **only when supplied** (so `--model=`
  clears). `-o yaml` is the only accepted output format. The human form is `key: value` lines.
- The pipeline skills surface at minimum `result.cli`, `result.model`, `model_alias`,
  `result.effort` and `dispatch:` presence at every dispatch site, so a skipped or mis-resolved
  dispatch is visible in output rather than silent. They branch **only on `dispatch:` key presence**:
  absent ⇒ native Agent-tool dispatch; present ⇒ the CLI adapter (`fab dispatch`), and the value is
  never executed by the skill. The deployed owners of the wiring are `_preamble.md` § Per-Stage
  Model Resolution and `_cli-fab-pane.md` § fab dispatch resolve.
- With gig not installed, `result` is a built-in Claude Code fallback (no model, no effort,
  `can.native: true`) after one notice; a gig error surfaces as fab's error carrying gig's message.
- It runs outside a fab project too: `dispatch.mode` degrades to the project-free cascade
  (environment > system `~/.config/fab-kit/config.yaml` > built-in).

### Dispatch preference — `dispatch.mode`

`dispatch.mode` is a `pane | native | headless` preference ceiling (**default `native`**, **scope
`both`** — settable once machine-wide). Resolution starts at that rung and descends only through
`pane → native → headless`, selecting the first possible adapter, using the capabilities **gig
reports for the resolved CLI**:

- **Pane** requires tmux (`$TMUX` at the resolver seam; a real probe at `fab dispatch open`) and a
  `result.command.start`.
- **Native** requires `result.can.native` and a resolved model that is empty (session-model
  inherit) or maps to an Agent-tool alias. A non-empty alias-less model descends with
  `native unavailable: model has no native alias`.
- **Headless** requires `result.can.run` (a `run` command).
- Missing prerequisites skip rungs; no selection ever ascends. Capability presence says how a rung
  runs, never which one to prefer. A CLI with no reachable rung is an actionable error pointing at
  its gig definition (`gig clis show <cli>`).
- **Aliasing is arm-specific:** `model_alias` supplies the native seam; `dispatch.command` always
  embeds the resolved model verbatim — CLI dispatch never aliases.
- `fab dispatch start` re-resolves from gig itself (it takes no override flags). If that lands on
  native, it errors before writing state and tells the caller to re-run
  `fab dispatch resolve <stage> -o yaml`.

---

## No validation — verbatim pass-through (CLI-neutral)

fab does **not** validate the model or effort against any CLI's accepted set. It echoes gig's
strings verbatim, whatever they are. **Rationale (Constitution Principle I — CLI neutrality):**
validating against Claude's effort enum would hard-code Claude into the resolver and bolt the door
on other agents. The safety net lives in gig's definitions and the harness: a misconfigured pair
(for example Claude Sonnet with `xhigh`, which Sonnet rejects with a 400) is not corrected by fab
— it surfaces as a dispatch-time error. fab does not "degrade gracefully", drop an incompatible
effort, or warn on one.

**For reference only** (NOT enforced by fab) — Claude's effort validity:

| Model family | Accepts effort? | Valid values |
|--------------|-----------------|--------------|
| Opus / Fable | Yes | `low`, `medium`, `high`, `xhigh`, `max` |
| Sonnet | Yes | `low`, `medium`, `high`, `max` (no `xhigh` — Opus-family only) |
| Haiku | **No** | — (effort param returns HTTP 400) |

gig's shipped definitions leave Haiku out of the defaults for that reason — an exclusion from the
defaults, not a prohibition.

---

## Skill wiring — dispatch sites consume `fab dispatch resolve -o yaml`

The sequencing skills (`/fab-ff`, `/fab-fff`, `/fab-proceed`, `/fab-adopt`) and `/fab-continue`'s
sub-agent dispatch call `fab dispatch resolve <stage> -o yaml` immediately before dispatching each
stage's sub-agent, surface the resolved YAML, and apply the resolved **model AND effort** through
two seams:

- **Model → the Agent tool's `model` param.** The param is a hard enum of short aliases
  (`opus`/`sonnet`/`haiku`/`fable`) that rejects full IDs, so the native arm reads `model_alias`.
  An empty alias for an empty resolved model means omit the parameter and inherit. A non-empty
  model with no alias never reaches this arm: resolution descends to a CLI rung and records why in
  `dispatch.reason`.
- **Effort → an explicit instruction in the subagent prompt.** The Agent tool has no `effort`
  param, so `result.effort` is injected as an imperative line (``Operate at `high` reasoning effort
  for this task.``). Empty effort → omit the instruction.

### Effort asymmetry — the two arms are not equally reliable

**Model differentiation works on both dispatch arms. Effort differentiation does not.**

- On the **native Agent-tool arm**, effort rides an instruction in the prompt. It is **not reliably
  honored**: the session-level reasoning effort dominates (a known Claude Code limitation, GitHub
  issues #64033 and #39220), and fab has no other seam to reach.
- On the **CLI arms** — `fab dispatch` headless and pane — effort rides the CLI's own flag in
  gig's resolved `start` or `run` argv, which fab uses to compose `dispatch.command`.

Treat a per-role `effort` as **advisory on the native arm and binding on the CLI arms**. A project
that needs a cheaper-thinking stage should choose a cheaper *model* (a gig preset), or run that
stage through `fab dispatch`, rather than a lower effort on a natively-dispatched stage. The clean
fix — a first-class per-sub-agent `effort` parameter on the Agent tool — is a harness ask outside
fab's control.

### User-directed overrides

When the user directs a CLI/model for specific stages ("run review on codex"), the dispatch site
adds the override flags to its **existing single** `fab dispatch resolve <stage> -o yaml` call.
Nothing else changes — one resolve per stage, the same two seams, the same branch on `dispatch:`
presence, the same compliance-visibility obligation. An override is per invocation and stores
nothing. The load-bearing caveat: **an invocation-time override binds the native Agent-tool arm
only.** `fab dispatch start` takes no override flags — it re-asks gig for the stage's role — so an
overridden profile never reaches either `fab dispatch` mode, and a `dispatch:` mapping that appears
*only* because of a `--cli` swap is **not actionable**. A within-Claude `--model`/`--effort`
override is executable on the native arm (empty or aliasable model); a cross-CLI `--cli` override
is not — the executable lever for a cross-CLI choice is gig (`gig preset`, a repo `gig.yaml`, a
context hook), which `fab dispatch start`'s own re-resolution sees. See
[`harness-adapters.md`](harness-adapters.md) § Relationship to `stage-models.md`.

### Caller-invariant resolution — every dispatched seam resolves a role

A stage (or dispatched step) resolves the same role regardless of which caller drives it —
`/fab-continue`, `/fab-ff`, `/fab-fff`, `/fab-adopt`, or `/fab-proceed`.

- **`/fab-continue`'s ship and review-pr rows** resolve `fab dispatch resolve ship -o yaml` /
  `review-pr -o yaml` before dispatching `/git-pr` / `/git-pr-review`, surfacing the required keys
  and branching on `dispatch:` presence exactly like every other dispatch site, mirroring
  `/fab-fff`'s full-lane ship step. (In the light lane those steps run inline with no resolution.)
  `/git-pr` and `/git-pr-review` self-manage their own `fab status` transitions on every arm
  (owned by [`harness-adapters.md`](harness-adapters.md) § Dispatch-prompt obligations).
- **`/fab-adopt`'s ship step** follows the same resolution and dispatch rules via `_preamble.md` § Per-Stage Model Resolution and § CLI-Adapter Dispatch.
- **`/fab-proceed`'s prefix steps** resolve a role by name: `/fab-switch` and `/git-branch` run
  `fab dispatch resolve quick -o yaml`, the `_intake` create-intake dispatch runs
  `fab dispatch resolve session -o yaml`. Both dispatch through the two native seams (empty ⇒
  omit); a resolved `dispatch:` mapping is visible but not taken, because gig role names are not
  pipeline stages `fab dispatch start` accepts.

`_cli-fab-pane.md` § fab dispatch resolve documents the schema (Constitution constraint: CLI
changes MUST update the CLI reference partial that owns the command's family).

### Harness-adapter boundary (the only Claude-Code-specific layer)

Per-stage selection is **CLI-neutral by construction**, not Claude-locked:

- *Portable layers (no CLI knowledge):* the stage → role map, and the whole of
  `fab dispatch resolve`'s projection of gig's answer. fab echoes strings verbatim, so pointing a
  role at another CLI (in gig) needs nothing in fab.
- *Harness-specific layer (the adapter):* injecting the resolved model and effort into the actual
  sub-agent dispatch is harness behavior, with **two seams** in Claude Code. The model rides the
  Agent tool's `model` parameter — a short-alias enum — so the model half reads `model_alias`, the
  deterministic Go-side translation (prefix-matched, so dated variants like
  `claude-haiku-4-5-20251001` resolve to `haiku`; a model that already is an alias passes through
  as itself; an empty model stays the inherit signal; a non-Claude ID leaves `model_alias` empty and
  resolution descends instead of selecting the native rung). The effort rides a prompt instruction
  (§ Effort asymmetry). This coupling is not introduced by this feature — fab's subagent-dispatch
  design (`_preamble.md` § Subagent Dispatch) is already Claude-Code-shaped.
- *Cross-harness stage dispatch (the optional `dispatch:` mapping):* `dispatch.mode` plus gig's
  capabilities is the seam for handing one stage to a native Agent-tool, pane or headless CLI
  adapter. Pane and headless resolutions emit `dispatch.rung` and the shell command fab composes
  as `dispatch.command`, with `dispatch.reason` when selection descends. Native omits the mapping.
  For pane dispatch, fab uses gig's `result.command.start` argv. For headless dispatch, gig supplies
  the `result.command.run` argv and `result.command.prompt` mode. fab composes the headless command
  for that mode, for example `kimi -p "$(cat)"` for `flag:-p`. Both CLI rungs carry the resolved model
  verbatim. The native adapter is one of *three* dispatch adapters catalogued in
  [`harness-adapters.md`](harness-adapters.md) — the two `fab dispatch` modes are the others —
  which fixes the cross-adapter protocol (dispatch-prompt obligations, the five-state machine,
  hooks-enhance-never-own); the skill wiring lives in `_preamble.md` § CLI-Adapter Dispatch.
  **Mode resolution is shared:** `fab dispatch resolve` and the `fab dispatch` launch verbs consume
  the same pure selector. Explicit flags precede automatic `dispatch.mode` descent, a missing
  capability skips its rung and never ascends, the pane path performs a real tmux probe (under
  `restart`'s automatic selection a failed probe re-descends on `tmux unreachable`, while `open` —
  where pane is explicit — hard-errors), and landing on native yields re-resolution guidance before
  state writes.
- *v1 scope is architecture-neutral + documented — NOT shipped/tested against a non-Claude
  harness.* The acceptance proof is "a non-Claude project can point a role elsewhere (in gig) and
  nothing in fab rejects it."

---

## apply↔review coupling

The apply stage produces the diff the review stage critiques, so the two are **economically
coupled**: if `apply` runs on a cheaper model than `review`, a sharper reviewer bounces the cheaper
executor's work more often, driving **more rework cycles** (capped at 3 per `code-review.md`). gig's
shipped CLI definitions take the cheaper-author side (a Sonnet `worker` under an Opus `review`),
accepting the coupling risk; whether that actually raises must-fix findings is **unmeasured**. A
project that sees elevated rework pins `worker` to the stronger model in a gig preset.

---

## Foreground limitation (advisory only)

A sub-agent's model is set at dispatch time by the sequencer. Plain `/fab-continue` resolves
`fab dispatch resolve <stage> -o yaml` and dispatches the post-intake stage's block. The pipeline
drivers run light-lane apply and hydrate inline, and `/fab-fff` also runs light-lane ship inline.
Review runs in a worker in both lanes. A continued reviewer keeps its dispatch profile. Intake
runs in the main session and resolves no role. The advisory-only case is a stage skill genuinely run
with **no dispatch at all** — fab cannot switch the session model mid-run, so the configured
profile is advisory: the skill MAY note "this stage is configured for X; you're on Y" but MUST NOT
attempt to switch models. The lone residual ask is a first-class per-sub-agent `effort` parameter
on the Agent tool — a harness feature outside fab's control, deliberately not built here.

---

## Drift guard

The stage → gig role table above is a verified mirror of `gigStageRoles` in
`src/go/fab/internal/agent/gigroles.go`; the code side is canonical, and a test parses the table
from this doc and fails if either disagrees (same pattern as `TestDocTablesMatchScoringMaps` for
`docs/specs/change-types.md`). `src/go/fab/defaults.yaml` now holds only the `dispatch:` block, the
single value source for the built-in `dispatch.*` defaults.

---

## Out of scope (deferred)

- **Which model each role gets, per-CLI fills, presets, model discovery** — gig's (`gig preset`,
  `gig clis`, `gig models`). fab neither stores nor validates them, and no agent setting is imported
  from the retired fab keys.
- **Per-invocation `--model-<stage>` flags** on the driver skills — still deferred as a
  *driver* surface. The equivalent capability exists one level down, on the query itself:
  `fab dispatch resolve <stage> -o yaml [--cli] [--model] [--effort]`.
- **Cost/latency telemetry** per role — out of scope; this is selection only.
- **Shipped/tested multi-CLI support in fab** — out of scope; v1 proves architecture-neutrality only.
