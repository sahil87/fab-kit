---
name: _preamble
description: "Shared context preamble loaded by every Fab skill — defines path conventions, context loading, the skill helper model, naming conventions, common fab commands, and the confidence gate."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Shared Context Preamble

> This file defines shared conventions for all Fab skills. Each skill file should begin with:
> ``Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.``

## Contents

- Path Convention
- Context Loading
- Skill Helper Declaration
- Naming Conventions
- HexoKit (rk) Reference
- Common fab Commands
- Next Steps Convention
- Subagent Dispatch (Driver Skills)
- SRAD Autonomy Framework (pointer)
- Confidence Scoring

---

## Path Convention

All script and file paths in skills are **relative to the repo root** (the agent's CWD). Never expand them to absolute paths.

```
# correct
fab preflight

# wrong
bash /home/user/.fab-kit/versions/0.47.0/fab-go preflight
```

---

## Context Loading

Before generating or validating any artifact, load the relevant context layers below. This ensures output is grounded in the actual project state, not assumptions.

### 1. Always Load

This layer applies to every skill **unless the skill's own Context Loading section says otherwise** — the skill file wins. The exception set is **derived, never enumerated here**: consult the skill file itself (its `## Context Loading` section, or an explicit context note near its header) for any override — e.g., `/fab-setup` and `/docs-hydrate-memory` skip the layer entirely, `/fab-incognito` loads a reduced 5-file `fab/project/` set and skips both doc indexes. A skill that declares no override loads the full layer.

Read these files first — they define the project's identity, constraints, and documentation landscape:

- **`fab/project/config.yaml`** — project configuration: identity (name/description), `source_paths`/`test_paths`, true-impact excludes, plan-acceptance extra categories, `dispatch.mode` (the `pane → native → headless` preference ceiling; default `native`), `dispatch.column_width` (the pane-worker column's width), `dispatch.min_cols`/`dispatch.min_rows` (the split geometry floor; defaults `50`/`18` — a below-floor split opens a manually-sized window instead) and `dispatch.reap_done` (reclaim a done pane worker's pane; default `true`), optional `stage_hooks`
- **`fab/project/constitution.md`** — project principles and constraints (MUST/SHOULD/MUST NOT rules)
- **`fab/project/context.md`** — free-form project context: tech stack, conventions, architecture *(optional — no error if missing)*
- **`fab/project/code-quality.md`** — coding standards for apply/review: principles, anti-patterns, test strategy *(optional — no error if missing)*
- **`fab/project/code-review.md`** — review policy: severity definitions, scope, rework budget *(optional — no error if missing)*
- **`docs/memory/index.md`** — memory landscape (which domains exist; a domain may contain sub-domains — see § Memory File Lookup)
- **`docs/specs/index.md`** — specifications landscape (pre-implementation design intent, human-curated)

> **Note**: If the skill runs `fab preflight` (Section 2 above), the init check (config.yaml and constitution.md existence) is already covered by the script. Skills using preflight don't need separate existence checks for these files — they only need to read them for content.

Additional helpers beyond this preamble are declared by each skill in its frontmatter `helpers:` list (see **Skill Helper Declaration** below). `_preamble` loads nothing extra by default.

### 2. Change Context (when operating on an active change)

Resolve the active change and load its state by running the preflight script:

1. **Run preflight**: Execute `fab preflight [change-name]` via Bash — pass the optional change-name argument if the skill received one
2. **Check exit code**: If the script exits non-zero, STOP and surface the stderr message to the user (it contains the specific error and suggested fix)
3. **Parse stdout YAML**: On success, parse the YAML output for `id`, `name`, `change_dir`, `stage`, `display_stage`, `display_state`, `progress`, `plan`, and `confidence` fields — use these for all subsequent change context instead of re-reading `.status.yaml`. Use `id` (4-char change ID) for script invocations; use `name` for display, path construction, and artifact metadata.
4. **Log command**: Call `fab log command "<skill-name>" "<id>"` where `<skill-name>` is the invoking skill (e.g., `fab-continue`) and `<id>` is the `id` field from the preflight YAML output.
5. Load all completed artifacts in the change folder (`intake.md`, `plan.md`) — read each file that exists so you have full context of what has been decided so far.

> **Change-name override**: When a `[change-name]` argument is passed to the preflight script, it resolves the change using case-insensitive substring matching against `fab/changes/` folder names (excluding `archive/`) instead of reading the `.fab-status.yaml` symlink. The override is **transient** — `.fab-status.yaml` is never modified. This enables parallel workflows where multiple tabs target different changes concurrently. Supports full folder names, partial slugs, or 4-char IDs (e.g., `r3m7`).

> **What the script validates internally** (for reference — agents do not need to duplicate these checks):
> 1. `fab/project/config.yaml` and `fab/project/constitution.md` exist (project initialized)
> 2. `.fab-status.yaml` symlink exists (active change set) — OR `$1` override resolves to a valid change
> 3. Change directory `fab/changes/{name}/` exists
> 4. `.status.yaml` exists within the change directory

### 3. Memory File Lookup (when operating on an active change)

Selectively load relevant memory files based on the change's scope. An Affected Memory entry is either flat (`{domain}/{name}`) or sub-domained (`{domain}/{sub-domain}/{name}` — used after a domain has been split). Load via an **up-to-3-hop walk**:

1. Read the intake's **Affected Memory** section to identify which domains (and sub-domains) are relevant
2. **Domain index**: for each referenced domain, read `docs/memory/{domain}/index.md` to understand the domain's memory files and any sub-domains it lists
3. **Sub-domain index (only if the entry is sub-domained)**: if the referenced file lives in a sub-domain (3-part `{domain}/{sub-domain}/{name}` form), read `docs/memory/{domain}/{sub-domain}/index.md` next
4. **File**: read the specific memory file referenced by each Affected Memory entry (those marked `(new)`, `(modify)`, or `(remove)`) — `docs/memory/{domain}/{name}.md` for a flat entry, or `docs/memory/{domain}/{sub-domain}/{name}.md` for a sub-domained entry — for each listed file that exists
5. If a referenced file, sub-domain, or domain does not exist yet (e.g., listed as `(new)`), note this and proceed without error — it will be created during hydrate (via `/fab-continue` or `/fab-ff`)
6. Use this context to ground all artifact generation (plan, reviews) in the real current state, not assumptions

### 4. Source Code Loading (during implementation and review)

Load only the source files relevant to the current work:

1. Read the relevant source files referenced in the task descriptions or the plan's `## Requirements` affected areas
2. Scope to files actually touched by the change — do not load the entire codebase
3. This applies primarily to apply and review behavior in `/fab-continue`
4. **Apply stage**: Also read neighboring files in the same directories to extract pattern context (naming conventions, error handling style, typical structure, reusable utilities). This supports Pattern Extraction in `/fab-continue` Apply Behavior
5. **Review stage**: Re-read all files modified during apply, plus their surrounding code in the same directories, to validate consistency with codebase patterns

---

## Skill Helper Declaration

A skill MAY declare additional helper files it needs to load via frontmatter:

```yaml
---
name: fab-ff
description: ...
helpers: [_generation, _review, _srad, _pipeline]
---
```

**Allowed values**: `_generation`, `_review`, `_cli-fab`, `_cli-fab-pane`, `_cli-external`, `_cli-agents`, `_srad`, `_pipeline`, `_intake`.

**Not allowed** (inlined into this preamble): `_naming`, `_cli-rk`.

**Implicit** (never list): `_preamble` itself is loaded universally.

**Semantics**: After reading `_preamble` and before executing the skill body, the agent MUST read `.agents/skills/{helper}/SKILL.md` for each declared helper. Skills that declare no `helpers:` list (or an empty list) load only `_preamble`.

**Stage-conditional loading**: A skill MAY instead load a helper at its point of use via an explicit in-body read instruction (e.g., "read `.agents/skills/_review/SKILL.md` before entering Review Behavior"). Frontmatter `helpers:` declares unconditional pre-body loads; in-body read instructions declare conditional ones — a helper loaded this way is intentionally absent from the frontmatter list. `/fab-continue` uses this for `_generation` (apply entry / intake regeneration) and `_review` (review stage).

---

## Naming Conventions

> Defines naming patterns shared across the workflow.

### Change Folder

| Field | Value |
|-------|-------|
| **Pattern** | `{YYMMDD}-{XXXX}-{slug}` |
| **Example** | `260226-jq7a-slim-config-decouple-naming` |
| **Generated by** | `fab change new` |

Components:
- `YYMMDD` — date (always today)
- `XXXX` — 4 random lowercase alphanumeric chars (uniqueness guarantee)
- `slug` — 2-6 word kebab-case description (caller-provided via `--slug`)

The `{YYMMDD}-{XXXX}` prefix is immutable. Only the slug can be changed via `fab change rename`.

### Git Branch

| Field | Value |
|-------|-------|
| **Pattern** | `{change-folder-name}` |
| **Example** | `260226-jq7a-slim-config-decouple-naming` |
| **Created by** | `/git-branch` |

The branch name equals the change folder name directly. No prefix. For standalone branches (no matching change), the raw argument is used as-is.

### Worktree Directory

| Field | Value |
|-------|-------|
| **Pattern** | `{adjective}-{noun}` |
| **Example** | `swift-fox` |
| **Generated by** | `wt create` |

Random adjective-noun combo from predefined word lists. Overridable via `--worktree-name`. Worktrees are created at `$(dirname {repo_root})/{repo_name}.worktrees/`.

---

## HexoKit (rk) Reference

> All rk usage MUST fail silently if rk is not installed — check `command -v rk` before any rk operation. Do not surface errors or warnings to the user when rk is absent.

### Detection (universal rule)

Before using any rk capability, check availability:

```sh
command -v rk >/dev/null 2>&1 || return  # in functions
command -v rk >/dev/null 2>&1            # in conditionals
```

### Command Reference (delegated to `rk skill`; fab-owned usage in `_cli-external.md`)

The `rk` command surface — `rk context` (server-URL discovery, iframe windows, the proxy pattern, the Visual Display Recipe) and the `rk notify` contract — is **tool-owned**: read it at use-time via `command -v rk >/dev/null 2>&1 && rk skill` (gated, fail-silent). An installed `rk` may predate its `skill` subcommand, so **capability-probe** it — `rk skill` failing (non-zero exit or no output) is the probe — and fall back **silently** to the shll.ai bundle-page pointer `https://shll.ai/rk/skill` (present-but-old → the pointer; absent → the `command -v` gate skips entirely). The **fab-owned** rk usage is indexed in **`_cli-external.md` § rk (HexoKit)** (not the always-load layer), including the pipeline escalation `rk notify` send (message/title template). The detection/fail-silent rule plus this `rk skill` delegation (with its version-skew fallback) is the only rk content every skill carries inline — the command surface itself is not.

---

## Common fab Commands

These command families cover ~90% of skill usage. See `_cli-fab` for the full reference (argument formats, every subcommand, flag details).

| Command | Purpose | Canonical form |
|---------|---------|----------------|
| `fab preflight [<change>]` | Validate init + resolve active change; outputs YAML with `id`/`name`/`change_dir`/`stage`/`display_stage`/`display_state`/`progress`/`plan`/`confidence`. Non-zero exit on error. | `fab preflight` |
| `fab score [--check-gate] [--stage intake] <change>` | Compute SRAD confidence from `intake.md` (the sole scoring source). `--check-gate` returns non-zero below the single intake gate (flat 3.0 for all types). `--stage` defaults to `intake`. | `fab score --check-gate --stage intake <id>` |
| `fab log command "<skill>" [<change>]` | Best-effort command telemetry — always exits 0 given valid usage (internal failures become a stderr warning, never an error; cobra arg-count errors are usage errors that exit 2 before RunE). No shell guard needed. | `fab log command "fab-continue" "<id>"` |
| `fab change <sub>` | Change lifecycle: `new --slug <slug>`, `switch <name>\|--none`, `resolve [<override>]`, `rename`, `list [--archive] [--show-stats]`, `archive <change>`, `restore <change> [--switch]`. | `fab resolve --folder` *(note: the query flags live on top-level `fab resolve` only — `fab change resolve` takes a bare `[<override>]`, no flags)* |
| `fab resolve [--id\|--folder\|--dir\|--status\|--pane\|--base-branch\|--default-branch] [--or-none] [<change>]` | Read-only lookup for a change (4-char ID by default) or a branch name. `--or-none` prints exactly `(none)` and exits 0 when the change is missing or bare resolution is ambiguous. Other errors stay non-zero. Use `--default-branch` on its own for the repository default. `fab preflight` is the validation gate. See `_cli-fab.md` § fab resolve. | `fab resolve --folder --or-none` |
| `fab status <sub> <change>` | State machine + metadata. Key subcommands: `finish <stage>` (auto-activates next, except after `ship` — the automatic pipeline ends there and `review-pr` is entered only by an explicit `start`), `advance <stage>`, `start <stage>`, `reset <stage>`, `skip <stage>`, `fail <stage>` (review/review-pr only), `set-change-type <type>`, `set-acceptance <field> <value>` (updates `plan:` block), `add-issue <id>`, `add-pr <url>`. | `fab status finish <id> <stage>` |

**Key behaviors** to remember without loading `_cli-fab`:

- `fab status finish <change> <stage>` auto-activates the next pending stage — never call `start` after `finish`.
- `fab status finish <change> review` auto-logs review `"passed"`; `fab status fail <change> review` auto-logs `"failed"`.
- `<change>` argument everywhere accepts 4-char ID, folder substring, or full folder name.
- **Failure rule**: any fab command that exits non-zero → STOP and surface stderr; resumability handles the re-run. This rule defers to explicit per-command or per-skill handling.

---

## Next Steps Convention

Skills MUST end their output with a `Next:` line derived from the State Table below, unless the skill's own Output or Key Properties section defines a different ending (e.g., `/fab-discuss`'s and `/fab-incognito`'s ready signals, the `/git-*` skills' own completion output) — the skill file wins, mirroring the §1 context-loading contract. Look up the state reached (not the skill name) and list the available commands. The default command SHOULD be listed first.

**Format**: `Next: /fab-command` or `Next: /fab-commandA, /fab-commandB, or /fab-commandC`

**No-command terminal state**: when the state reached has no available commands (the `review-pr (pass)` row), omit the `Next:` line and print `Pipeline complete.` instead. This does not change `/fab-ff`'s and `/fab-fff`'s existing `Pipeline complete.` + `Next: {per state table}` rendering — their terminal states (`hydrate` and `ship` respectively) still carry a command.

### State Table

| State | Available commands | Default |
|-------|-------------------|---------|
| (none) | /fab-setup | /fab-setup |
| initialized | /fab-new, /fab-proceed, /docs-hydrate-memory | /fab-new |
| intake | /fab-continue, /fab-ff, /fab-fff, /fab-proceed, /fab-clarify | /fab-continue |
| apply | /fab-continue | /fab-continue |
| review (pass) | /fab-continue | /fab-continue |
| review (fail) | *(rework menu)* | — |
| hydrate | /git-pr | /git-pr |
| ship | /git-pr-review | /git-pr-review |
| review-pr (pass) | — | — |
| review-pr (fail) | /git-pr-review | /git-pr-review |

**State derivation**:
- **(none)**: `fab/project/config.yaml` does not exist
- **initialized**: `fab/project/config.yaml` exists AND no active change (`.fab-status.yaml` symlink is absent)
- **intake** / **apply**: Derived from the active change's `.status.yaml` progress map (the stage with `active` or `ready` state)
- **review (pass)**: `progress.review == done`
- **review (fail)**: `progress.review == failed`
- **hydrate**: `progress.hydrate == done`
- **ship**: `progress.ship == done` AND `progress."review-pr" == pending`
- **review-pr (pass)**: `progress."review-pr" == done`
- **review-pr (fail)**: `progress."review-pr" == failed`

Precedence: an `active`/`ready` stage is caught by the generic intake/apply rule before any `done`-state row; among the `done`-state rows, later rows supersede earlier ones — so a finished manual triage run (`review-pr` `done`/`failed`) outranks the ship row, and `ship: done` with `review-pr: pending` (the automatic pipeline complete, manual triage not started) deterministically selects `/git-pr-review`.

### Lookup Procedure

1. Determine the state reached after the skill's action
2. Look up that state in the State Table
3. Output `Next:` with the default command listed first, followed by other available commands

### Activation Preamble

When a skill creates or restores a change without activating it (no `.fab-status.yaml` symlink created), the `Next:` line SHALL include a switch instruction followed by the state-derived commands:

```
Next: /fab-switch {name} to make it active, then {default}, {other commands}
```

This applies to `/fab-draft` (always) and `/fab-archive restore` (without `--switch`). `/fab-new` auto-activates and does not need the activation preamble.

---

## Subagent Dispatch (Driver Skills)

Driver skills (`/fab-ff`, `/fab-fff`, and the prefix-step entry skill `/fab-proceed`) invoke other skills as sub-operations — `/fab-ff`/`/fab-fff` run multi-stage pipelines; `/fab-proceed` runs prefix steps (`/fab-new`, `/fab-switch`, `/git-branch`) before delegating. To preserve the sequencer's pipeline context, sub-skills are dispatched as **subagents** using the Agent tool (`subagent_type: "general-purpose"`) — never the Skill tool except for a terminal hand-off such as `/fab-proceed` → `/fab-fff`.

**Why not the Skill tool?** The Skill tool expands the sub-skill's prompt into the sequencer's execution context. After the sub-skill completes, the pipeline context is lost and execution halts. The Agent tool runs the sub-skill in a **separate context** and returns a structured result, keeping the pipeline intact.

**Dispatch pattern** — each subagent prompt includes:

1. The skill file to read (deployed to `.agents/skills/{skill}/SKILL.md`)
2. The specific behavior section to follow (e.g., "Apply Behavior", "Review Behavior")
3. The change ID for resolution
4. The expected return format
5. The standard subagent context files (see below)

### Standard Subagent Context

Every subagent **dispatch** prompt MUST instruct the subagent to read the following project files **before** executing its task. This ensures subagents operate with full awareness of project principles, constraints, and conventions — regardless of nesting depth. For continuation prompts, follow § Worker Continuation.

**Required** (subagent reports error if missing):
- `fab/project/config.yaml`
- `fab/project/constitution.md`

**Optional** (skip gracefully if missing):
- `fab/project/context.md`
- `fab/project/code-quality.md`
- `fab/project/code-review.md`

**Nested dispatch**: When a subagent dispatches its own sub-subagent, the inner prompt MUST also include the standard subagent context instruction. The same 5 files are loaded at every nesting level.

`general-purpose` subagents have full tool access (Read, Edit, Write, Bash, Agent) and can execute any skill behavior including file modifications and nested subagent dispatch.

### Per-Stage Model Resolution

Immediately before dispatching a pipeline-stage sub-agent, the dispatching skill runs:

```sh
fab dispatch resolve <stage> -o yaml
```

The structured output carries `selector`, `kind`, `role` (the gig role the stage maps to), gig's own answer under `result` (the schema-1 keys fab knows) (`result.cli`, `result.model`, `result.effort`, `result.command`, `result.can`, `result.skill_prefix`), `model_alias`, and an optional `dispatch:` mapping. `model_alias` is the native Agent-tool alias for recognized Claude model IDs and is empty for non-Claude IDs; `dispatch:` is absent exactly when the native rung resolves and otherwise carries the labelled `rung` plus the composed `command`, with `reason` listing the causes when selection descended. gig chooses the agent — the stage → gig role map and the YAML schema live in `_cli-fab-pane.md` § fab dispatch resolve; which agent plays a role is changed with `gig preset`, never fab config. Resolved strings pass through verbatim — fab validates no effort enum and corrects no incompatible pair.

| Profile half | Native Agent-tool seam | Empty value | Constraint |
|--------------|------------------------|-------------|------------|
| Model | Agent tool `model` parameter, using the YAML `model_alias` | Omit the parameter for an empty resolved model; inherit the sequencer/session model. A non-empty model with no alias never resolves native: the resolver descends and `dispatch.reason` says why | The parameter accepts the Claude aliases `opus`/`sonnet`/`haiku`/`fable` |
| Effort | Imperative prompt instruction, e.g. ``Operate at `high` reasoning effort for this task.`` | Omit the instruction | Advisory on the native arm because session effort dominates (GitHub #64033/#39220); binding only when `--effort` rides a composed CLI command |

User-directed overrides are per invocation and ride the same single `fab dispatch resolve <stage> -o yaml` call (`--cli`, `--model` and `--effort` are forwarded to gig only when supplied):

| Override kind | Binds where | Executable path |
|---------------|-------------|-----------------|
| Within-Claude `--model` / `--effort` | Native Agent-tool arm when the model is empty or aliasable | Use the two native seams above; an alias-less `--model` can produce a query-only `dispatch:` mapping because launch re-asks gig |
| Cross-CLI `--cli` | Native arm only; it **CANNOT move a stage onto CLI dispatch** because `fab dispatch start` takes no override flags and re-asks gig for the stage's role | A `dispatch:` mapping caused only by the override is not actionable; a non-Claude model has no native Agent-tool seam |
| gig setting (`gig preset`, a repo `gig.yaml`, a context hook) | gig, and so `fab dispatch resolve` and `fab dispatch start` alike | The cross-CLI lever, and the only one that reaches `fab dispatch start`; gig re-derives the model and effort from the new CLI's own fills, while a CLI with no fills resolves empty/inherit unless the preset also pins them |

Every dispatch site MUST surface the resolved YAML — at minimum `result.cli`, `result.model`, `model_alias`, `result.effort`, and `dispatch:` presence; an all-empty resolution is a signal to flag, not a reason to dispatch blind. The YAML supplies the Agent-tool-valid alias directly in `model_alias`.

Every post-intake stage uses this resolution before its dispatched sub-agent, including plain `/fab-continue` (the one by-design no-dispatch exception: the `/fab-ff`/`/fab-fff` light lane runs non-review stages inline — `_pipeline.md` § Light Lane); intake remains in the main session. A stage skill genuinely run without dispatch MAY report the configured profile but MUST NOT attempt to switch the session model.

### Worker Continuation (native and pane arms)

An auto-rework-capable driver continues its **apply** and **review** workers across rework cycles when reachable. In the full lane it also hands hydrate to the apply worker. See `_pipeline.md` § Auto-Rework Loop and Step 3.

The native arm reaches the worker by its named handle in the current sequencer session. The pane arm reaches the worker through its still-live tmux pane (§ Pane-arm continuation). Both arms use the same prompt rules, fallback, and profile fixity.

- **Naming.** On a native dispatch from an auto-rework-capable driver (`/fab-ff`, `/fab-fff`, and `/fab-adopt` when it consumes the loop), pass `name: "apply-{id}"` for apply in the full lane and `name: "review-{id}"` for review in both lanes. `{id}` is the 4-char change ID (e.g. `apply-tv3g`, `review-tv3g`).
- **Continuation.** On the native arm, use SendMessage to send the new instructions to the named worker. Build the prompt for the receiving stage and follow § Native worker history with `--kind continuation`.
  - **Apply.** Carry the **triaged findings** and the chosen **rework action**. Instruct the worker to re-read from disk every artifact the sequencer edited at that item, including `plan.md` each time, since its in-context copies predate the edits.
  - **Review.** Use the `pass: re-review` prompt inputs from `_pipeline.md` § Auto-Rework Loop item 4 and direct the worker to `_review.md` § Re-Review Pass.
  - **Hydrate (in the apply worker).** Target `apply-{id}` on the native arm. Instruct the worker to run `/fab-continue` Hydrate Behavior for this change and re-read `plan.md` and every memory file it will edit from disk.
  - **Every continuation prompt** carries § Dispatch-Prompt Obligations 1 and 3 (the native return value or the new stage's result file, `.fab-dispatch/{id}/hydrate-result.yaml` for a hydrate pane, and terminal `fab status refresh <change>`). Restate the block contract (return results only and run no `fab status` transition command). For native continuations and same-stage pane rework, omit the standard context files already held by the worker. A hydrate pane handoff carries all three obligations so the persisted prompt also works for a fresh worker on restart.
- **Fallback rule (load-bearing).** Continuation is an **optimization, never a correctness dependency**. On the native arm, attempt the send directly. A failed send is the unreachable signal. Dispatch fresh per the ordinary Stage Dispatch Procedure, including the full § Dispatch-Prompt Obligations, whenever the stage's worker is unreachable:

  | Unreachable because | Consequence |
  |---------------------|-------------|
  | The sequencer session was resumed or restarted (handles do not survive) | Fresh dispatch |
  | The harness has no named-agent / SendMessage capability | Fresh dispatch |
  | The send errors | Fresh dispatch |
  | The worker was never named (e.g. the stage went through the CLI adapter) | Fresh dispatch |

  For a fresh apply or review dispatch, re-establish the name wherever the native branch and naming capability exist so subsequent work can continue it. For a fresh re-review, include the same item-4 prompt inputs, including the previous findings and both tree OIDs, so the worker can run the same pass without prior context.
- **Profile fixity.** A continued worker keeps its original model and effort. Run and surface `fab dispatch resolve <stage> -o yaml` only on fresh dispatches, including fresh hydrate. Continued hydrate inherits the apply profile. Both stages map to the gig role `worker`.
- **Scope guard.** Apply continuation covers full-lane rework and hydrate. Review continuation covers rework in both lanes. Manual `/fab-continue` names and continues no worker. Dispatched ship and review-pr start fresh, and headless workers are non-resumable.

#### Pane-arm continuation (the `dispatch:`-present branch)

A pane worker writes its result and sits at its prompt after completion. Use verified delivery directly for continuation.

1. **Apply or review rework.** Write `.fab-dispatch/{id}/<stage>-continuation.md` using the continuation rules above. Run `fab dispatch deliver <change> <stage> --prompt-file .fab-dispatch/{id}/<stage>-continuation.md`. Verified delivery clears the previous cycle's result. A failed delivery leaves that result in place for the existing-record check.
2. **Hydrate.** Before the pane handoff, run the Existing-record check for `hydrate` in § CLI-Adapter Dispatch. Use its normal rows for an absent record or a record for a different worker. For a hydrate record sharing the apply pane, preserve that pane during the check. Compare the recorded pane and socket, and use `pane_pid` to distinguish a restart alias when both records carry it.
   - For a terminal shared record, proceed to the stage-progress check without reaping it. The handoff replaces that record.
   - For a running shared record, hold the replacement and continue observing hydrate. If the record is undelivered and read-only capture clearly shows its prompt was never submitted, use the persisted prompt to finish the existing handoff. Skip kill and reap during this check.
   - Run the stage-progress check for `hydrate` before replacing the record or delivering the unsubmitted prompt. If hydrate is already `done`, return its completion. For a new handoff, pipe the complete prompt into `fab dispatch open <change> hydrate --reuse-pane apply`. On successful open or when finishing an unsubmitted handoff, run `fab dispatch deliver <change> hydrate` directly against the persisted `hydrate-prompt.md`. Skip the sequencer's `ready` loop and judgment rounds.
3. After verified delivery, wait for and handle the result under the receiving stage per § CLI-Adapter Dispatch steps 2 and 3, including its restart budget. If a continued review qualifies for an automatic restart, use the fresh re-review fallback from § Worker Continuation within that budget. `fab dispatch restart` replays the launch prompt, which may describe an earlier pass.
4. **Fallback.** A reuse refusal or failed delivery is an unreachable signal and overrides the standing Failure rule. When falling back after reuse created the hydrate record, first run `fab dispatch kill <change> hydrate` to end the abandoned worker and unblock a fresh launch. Then follow the existing-record check and dispatch fresh with the full obligations, including the normal readiness gate on a pane landing.

### CLI-Adapter Dispatch

This is the canonical cross-harness dispatch procedure. Dispatch sites (`_pipeline.md`, `fab-continue.md`, `fab-fff.md`, `fab-adopt.md`) reference it instead of restating the machine. `_cli-fab-pane.md` § fab dispatch owns runtime details.

Branch once, at the single surfaced `fab dispatch resolve <stage> -o yaml` result:

| `dispatch:` key | Branch | Profile handling |
|-----------------|--------|------------------|
| Absent | Native Agent-tool dispatch; the resolver selected the native rung | Use the model/effort seams above |
| Present | CLI adapter (`fab dispatch`); stages may mix adapters | The mapping carries the selected pane/headless `command` with the resolved model verbatim and substituted effort, so do not apply the native seams, execute the value, or resolve again |

`dispatch.mode` is a preference ceiling over `pane → native → headless`. The resolver starts at that rung and descends only, using the capabilities gig reports for the resolved CLI (a `start` command, `can.native`, `can.run`), the resolved model, and `$TMUX`; native additionally requires an empty model or one with a native Agent-tool alias. Command presence describes how a rung runs and never selects policy by itself. The result still has only the two branches above: the `dispatch:` key is absent iff native resolved and present with the already-substituted pane/headless command otherwise, with `dispatch.reason` carrying the semicolon-joined causes of any descent. Dispatch sites branch only on key presence and never execute `dispatch.command`; `_cli-fab-pane.md` § fab dispatch resolve owns the ladder and no-rung errors.

**Existing-record check.** Every sequencer (`/fab-ff`, `/fab-fff`, `/fab-adopt`, and manual `/fab-continue`) runs this check before any fresh launch for any stage on either branch (native Agent call, headless `start`, or pane `open`), regardless of reap timing. Check for `.fab-dispatch/{id}/<stage>.yaml`. If it exists, read its state with `fab dispatch status <change> <stage> --json`.

| Existing `<stage>` record | Before the fresh launch |
|--------------------------|-------------------------|
| None (no `.fab-dispatch/{id}/<stage>.yaml`) | Proceed to the stage-progress check below. |
| `running` with `delivered: false` | See `_cli-fab-pane.md` § deliver for marker semantics. Inspect the pane read-only with `fab pane capture [-L <server>] <pane>`, using `pane` and the optional `server` from the status JSON. If the screen clearly shows no work was submitted (still booting, at a first-run wall, or at an idle prompt with nothing submitted), run `fab dispatch kill <change> <stage>`, then launch. If it shows submitted work, the evidence is ambiguous, or capture fails, follow the live-worker row below. Never send keys to the pane during this check. |
| `running` otherwise | Hold the fresh launch. Observe the dispatch with step 2's `wait`, following the recovery policy below for timeout classification and the one-restart budget. A second worker for the same stage could edit `plan.md` and return a conflicting result. When the dispatch leaves `running`, re-read its status and follow the matching row. |
| `done`, `failed`, `failed (no-result)`, or `orphaned` | Run `fab dispatch reap <change> <stage>` before any replacement launch. The Go guard reaps a live `done` pane when `dispatch.reap_done` is true. It reports a no-op and exits 0 for other cases, including a headless record, a pane already gone, or `dispatch.reap_done: false`. A CLI launch overwrites the record, so reap while it still identifies the old pane. |

On hydrate takeover, check the existing hydrate record before releasing a deferred apply pane. The two records can address the same pane. Follow § Pane-arm continuation if this sequencer opened a reused record and delivery failed.

Immediately before any fresh launch, re-read the stage's progress (`fab status progress-map <change> --json`). If the stage is `done`, return stage completion. Ship and review-pr workers finish their own stage. Otherwise, proceed and use only the result from the worker this sequencer prompts for that launch.

#### Native worker history

When `dispatch:` is absent, wrap every native Agent-tool dispatch and native SendMessage continuation in `fab log dispatch` calls. Immediately before calling the tool, run:

```sh
fab log dispatch <change> <stage> start --rung native --kind <kind> [--cli <cli>] [--model <model>] [--effort <effort>]
```

When the worker returns its stage result or the tool call fails, run:

```sh
fab log dispatch <change> <stage> end --rung native --state <state>
```

Use `fresh` for a new dispatch and `continuation` for SendMessage. Use the receiving stage and take the start's `--cli`, `--model`, and `--effort` from the surfaced `result.cli`, `result.model`, and `result.effort` in `fab dispatch resolve <stage> -o yaml`. Omit flags with empty values. A continuation uses the original worker's resolved values under § Worker Continuation's profile fixity. Use `--state done` whenever the tool returns a worker result, including `verdict: fail` or `status: failure`. Use `--state failed` when the tool call itself errors.

A SendMessage acknowledgement leaves the continuation open. Wait for the receiving worker's stage result before logging `end`, so the duration includes the continuation's work.

#### Publish history after dispatched ship and review-pr

After a dispatched worker returns and its `end` is recorded, check the worker's stage result. Publish on either dispatch arm only for these outcomes:

- `ship` returns `status: success` with a nonempty `pr_url`.
- `review-pr` returns `outcome: success` or `outcome: no-reviews`.

For any other outcome, leave the end in local history. Inline ship skips this procedure.

For an eligible result, run `git branch --show-current` in the sequencer worktree. Proceed only when the branch equals `{name}` or contains `{name}` as a literal substring, matching the `/git-pr` branch guard. An empty or mismatched branch leaves the end local.

On the matching branch, check `git status --porcelain -- "fab/changes/{name}/.history.jsonl"`. A clean file ends the procedure. If it changed, run `git add -- "fab/changes/{name}/.history.jsonl"`, then `git commit --only -m "Record {stage} dispatch end" -- "fab/changes/{name}/.history.jsonl"`. After the commit succeeds, run plain `git push`. Report a check, commit, or push failure as a warning and preserve the worker's outcome.

#### CLI adapter

When `dispatch:` is present, `fab dispatch` records both history events automatically. The sequencer needs no `fab log dispatch` call.

1. **Launch, by rung.** The two modes have different entries, because a pane worker is spawned and delivered to in separate steps; the surfaced YAML names the selected entry at `dispatch.rung`, so **branch on that label directly**. Defense-in-depth, not discovery: a mislabelled or stale-environment landing cannot launch wrong — `fab dispatch start` refuses a pane landing cleanly, naming `open` — and `_cli-fab-pane.md` § fab dispatch owns that refusal's mechanics.
   - **`rung: headless` — `fab dispatch start`.** Send the full stage prompt on stdin to `fab dispatch start <change> <stage>`. Pass no `--timeout` by default: `start`/`restart --timeout` bounds and KILLS the headless worker; `wait --timeout` in step 2 bounds only the OBSERVER. Use a start timeout only on explicit direction.
   - **`rung: pane` — `fab dispatch open`.** Run § The pane readiness gate below — `open` → gate → `deliver` — then continue at step 2. **Remember the landing for this stage** for step 3's deferred reaps.
2. **Wait (push, not poll).** Run blocking `fab dispatch wait <change> <stage> --timeout 300`, preferably as a background command through the harness notify-on-exit seam; use the same call in the foreground when that seam is unavailable. `wait` re-derives state on its internal ~2s tick, returns immediately on a terminal state, and prints `running` when its five-minute peek bound expires. Timeout expiry exits **0**; only real errors are non-zero. Never replace it with a `sleep`/`status` poll loop, and change the peek cadence only on explicit direction. A pane-mode no-progress timeout-return is the **stall guard**'s case — § The pane readiness gate owns it.
3. **Handle the printed state.** Use the table below. On `done`, read the result and follow the stage's reap timing. Deferred reaps keep panes available for continuation.

   | Stage | Reap `fab dispatch reap <change> <stage>` |
   |-------|-------------------------------------------|
   | apply | Defer until **hydrate is done** or the run stops or escalates for good |
   | review, sequencer with an auto-rework loop | Defer until **review passes**, the loop exhausts, or the run stops for good |
   | review, sequencer with no rework loop (manual `/fab-continue`) | Immediately after reading its `done` result |
   | every other stage | immediately after reading its `done` result, as before |

   At **done-read** the call needs no mode or config check: you are inside the `dispatch:`-present branch that just wrote this stage's record, so the record is there and the Go-side guard settles the rest (pane + `done` + `dispatch.reap_done`), reporting every no-op and exiting 0.

   The sequencer advancing past review takes any deferred **review** reap still due. The sequencer finishing hydrate takes the deferred **apply** reap. Manual `/fab-continue` takes any still-due apply reap before launching hydrate fresh, after the existing-record check.

   **Shared pane.** When hydrate reuses the apply pane, the hydrate record's reap at done-read satisfies the deferred apply reap. Never reap the apply record while hydrate occupies the pane, including during takeover or a stop with hydrate still running. On replay, reap a completed shared pane through the hydrate record if its reap is still due.

   **Arm gate.** For either deferred reap, call `fab dispatch reap <change> <stage>` only for a pane launch. If the landing is no longer in context, require an existing `.fab-dispatch/{id}/<stage>.yaml` with `pane:` for that launch. The Go guard handles state and config, and a replay against a pane already gone is a no-op. See `_cli-fab-pane.md` § reap for the runtime contract.

4. **Keep state after `done`.** `.fab-dispatch/` has no automatic GC: archive-time deletion and explicit `fab dispatch clean` are its cleanup paths. Reap is pane hygiene and removes no files; the record, result, prompt, and log survive, so a reaped dispatch still reads `done`.

| State | Meaning | Action |
|-------|---------|--------|
| `running` | Worker is live, or the wait bound expired | On timeout, take the read-only peek below, classify, and re-arm `wait` |
| `done` | Result exists; review `verdict: fail` remains a review outcome | Read `.fab-dispatch/{4-char-change-id}/{stage}-result.yaml`, reap per step 3's stage-aware timing, then take the normal sequencer transition |
| `failed` | Worker/infrastructure exited non-zero, including `124`; not a review verdict | Surface `fab dispatch logs <change> <stage> --tail N`; restart only for a clearly transient signature and within budget |
| `failed (no-result)` | Clean exit without the required result; contract violation | Never treat as done and never restart; surface logs and escalate |
| `orphaned` | Worker died without a recorded exit | Spend the one automatic restart if available, then re-arm `wait`; otherwise escalate |

**Recovery policy — bounded, and the sequencer's alone.** A restarted stage resumes from artifact checkpoints and the persisted `{stage}-prompt.md`. For continued review, see § Pane-arm continuation step 3. `fab dispatch restart` re-derives mode from the current environment.

| State/event | Automatic restart? | Budget |
|-------------|--------------------|--------|
| `orphaned` | Yes | Spend the single restart, then re-arm `wait` |
| `failed` | No | MAY spend that same restart only when the log tail is clearly transient (provider 5xx, overload, or rate-limit exhaustion) |
| `failed (no-result)` | Never | Escalate; a contract violation needs eyes |
| Parked/dead-ended `running` worker | Kill, then restart | Spend the same single restart |

The budget is exactly ONE restart per stage dispatch, tracked in the sequencer's context. After context loss, at worst one extra restart occurs.

On every timeout-return of `fab dispatch wait`, take a read-only peek (`fab dispatch logs <change> <stage> --tail 40` for headless; the pane command below for pane mode) and classify:

| Classification | Action |
|----------------|--------|
| (a) Visibly progressing | Re-arm `wait`; peek again on its next timeout-return |
| (b) Parked at an error banner / dead-ended | `fab dispatch kill <change> <stage>`, then restart within the same budget; escalate if spent |
| (c) Waiting on genuine human input | Escalate without killing; a human may answer |
| (d) Delivered but silent — no result file, screen unchanged against the previous round | Follow the **stall guard** in § The pane readiness gate |

Escalation surfaces per-mode evidence, sends `rk notify` only behind the fail-silent `command -v rk` gate, and stops on the existing failure path; it creates no state or transition. **The pipeline NEVER sends keys to a WORKER.** Its verb set against one is exactly **peek** (read-only), **kill**, **restart**, **notify**, **stop**, **reap**. Nudging and answering a delivered worker remain operator/user actions. The single carve-out is the **pre-delivery pane** — see § The pane readiness gate, where a pane that has not yet been delivered to is not yet a worker. Use `kill` for ungated recovery. Reap checks the addressed record and the config knob. Step 3 above owns the shared-pane rule.

**Pane mode is an option inside the `dispatch:`-present branch, never a third branch:**

- Automatic mode passes no flag: `fab dispatch` re-resolves the configured `dispatch.mode` against current capabilities and environment. Force `--pane` or `--headless` on `restart` only for a one-shot override; the flags are mutually exclusive and forced prerequisites hard-error. Fresh `fab dispatch open` selects pane explicitly and fails if its launch prerequisites are missing. Automatic selection descends softly, never ascends, and surfaces `mode: <rung> (preferred)` or `mode: <rung> (descended: <reason>[; <reason>])`. Reasons are exactly `pane unavailable: no tmux`, `pane unavailable: tmux unreachable`, `pane unavailable: no interactive_command` (gig gave no `start` command), `native unavailable`, and `native unavailable: model has no native alias`; combinations preserve ladder order. If re-resolution lands on native, `fab dispatch` errors before writing state and tells the caller to re-run `fab dispatch resolve <stage> -o yaml` and use native dispatch when `dispatch:` is absent; if it lands on pane, `start` errors the same way and names `open`.
- Pane mode reaches only `running` / `done` / `orphaned`; `failed` and `failed (no-result)` are unreachable without an exit-code channel. It inherits the same prompt, wait, recovery, and one-restart budget. Step 3 owns its immediate and deferred reaps.
- Pane output is tmux scrollback, not `{stage}.log`. Use `fab pane capture [-L <server>] <pane>` for peek/escalation — the socket rides `fab dispatch status <change> <stage> --json` (the `server` key) and the exact socket-included command is printed by `fab dispatch logs <change> <stage>`. A non-`ready` `fab dispatch ready` report carries the pane and its socket inline, so the gate needs no separate lookup.
- Steering is contract-neutral: the worker still owes `{stage}-result.yaml` and terminal `fab status refresh <change>`, runs no transition command, and the sequencer owns all transitions (ship/review-pr workers excepted — they self-manage their own stage's transitions; § Dispatch-Prompt Obligations). Pane placement, column/sibling mechanics, identities, fallbacks, and the `opened …` / `delivered …` output forms live only in `_cli-fab-pane.md` § fab dispatch.

#### The pane readiness gate

Step 1's pane branch is **open → gate → deliver**, and only then step 2's `wait`. It exists because a freshly spawned agent TUI is not necessarily ready to be typed at: it may still be booting, or parked behind a trust dialog, a survey, or a login wall. Classifying that screen is mechanical (the runtime's job — delegated to `rk mux await --ready` when a sentinel-capable rk is on PATH, fail-open to fab's own raw-tmux probe; mechanics owned by `_cli-fab-pane.md` § fab dispatch ready); deciding what it wants is judgment (yours).

1. **`fab dispatch open <change> <stage>`** with the full stage prompt on stdin. The pane opens; nothing is delivered.
2. **Loop `fab dispatch ready <change> <stage>`** and branch on the reported word. Every non-`ready` report carries the pane, its socket, and a capture snippet, so you never need a second capture call.

   | Report | Do |
   |--------|-----|
   | `ready` | proceed to step 3 |
   | `booting` | wait briefly and re-probe. Boot re-probes do **NOT** consume judgment rounds; after **5 consecutive** `booting` reports treat the pane as `parked` and enter the rounds, so a TUI that never finishes starting cannot spin the loop forever |
   | `parked` | spend a **judgment round** (below) |

3. **`fab dispatch deliver <change> <stage>`**, then continue at step 2 of the numbered procedure (`wait`).

**Judgment rounds — the carve-out, and its bounds.** A freshly opened pane holds no stage context before successful delivery. In that window you MAY answer the wall yourself with raw `tmux [-L <server>] send-keys -t <pane> …`, reading the snippet to decide what it wants (raw sends first clear any pane mode — `_cli-agents.md` § Pre-Send Validation step 3 owns that guard). A reused pane holds stage context and must receive input only through verified delivery. If delivery fails, follow § Pane-arm continuation.

- **Budget: at most 2 rounds per gate.** Re-probe after each. Still not `ready` after the second ⇒ escalate.
- **Login and credential walls escalate IMMEDIATELY and are never answered** — no round is spent, whatever the budget's state.
- **Escalate, do not descend.** Gate exhaustion surfaces the capture evidence, sends `rk notify` behind the fail-silent `command -v rk` gate, and stops on the existing failure path, leaving the pane **alive** for a human. It does NOT fall back to headless: descent is a pre-launch capability decision, and re-making it here would silently change which adapter ran the stage.
- A wall that appears mid-stage escalates. When delivery was falsely verified, judgment rounds may resume only for a freshly opened pane that never received its prompt. A reused pane retains the apply context even if the hydrate prompt never landed. Follow the fresh-worker fallback in § Pane-arm continuation for that pane.

**Stall guard for a delivered-but-silent worker.** Apply this guard when the `wait` bound expires with `running`, the result file is absent, and the captured screen is unchanged from the previous round. Diagnose the stall from the capture before choosing an action. Readiness probes can type into a possibly live worker and must not be used for this check.

- If hydrate reused the apply pane, follow the fresh-worker fallback in § Pane-arm continuation. On resume, the shared pane identity in the apply and hydrate records identifies this case.
- For a freshly opened pane, a first-run wall or a bare shell prompt indicates that delivery never landed. Follow the judgment-round rules above. For any other screen, re-arm `wait`.

The gate **amortizes**: first-run walls are mostly workspace-scoped (trust is per-worktree-path), so the first gate pass in a checkout clears them for every later pane worker there and subsequent gates read `ready` on the first probe. It MAY also be run ahead of apply as a warm-up — same three steps, no special casing.

### Dispatch-Prompt Obligations (bind ALL THREE adapters)

**Whatever adapter dispatches a stage** — native Agent-tool, headless CLI, or interactive pane — the prompt handed to the worker MUST:

1. **Instruct the worker to produce `{stage}-result.yaml`** — for **both `fab dispatch` modes** a real file at `.fab-dispatch/{4-char-change-id}/{stage}-result.yaml`; for the **native adapter** the structural equivalent (the returned result). The result is the contract's success token — its **presence** is required for `done` (a clean exit without it is `failed (no-result)`). On the **pane** mode the result file is the *sole* completion signal (an interactive worker never exits on completion), so the obligation is load-bearing there rather than merely contractual. Minimal schema (3d):

   ```yaml
   # apply (mirrors "returns completion status or failure with task ID and reason")
   stage: apply
   status: success            # success | failure  — the WORKER/infra outcome
   summary: "12/12 tasks complete, tests green"
   # on failure only:
   failed_task: T007
   reason: "tests failing in internal/x after 3 attempts"
   ```

   ```yaml
   # review (mirrors "merged prioritized findings + pass/fail verdict")
   stage: review
   status: success            # the review RAN to completion (infra outcome)
   verdict: fail              # pass | fail  — the REVIEW outcome (distinct from status)
   findings:
     must_fix:
       - "basis: failing test — go test ./src fails TestSave at src/save_test.go:41"
     should_fix:
       - "src/x.md:41 — stale claim Y"
     nice_to_have: []
   summary: "1 must-fix, 1 should-fix, verdict fail"
   ```

   ```yaml
   # hydrate (mirrors "returns completion status")
   stage: hydrate
   status: success
   summary: "updated docs/memory/{domain}/{file}.md, regenerated indexes"
   ```

   ```yaml
   # ship (mirrors "returns PR URL or error")
   stage: ship
   status: success            # success | failure — the WORKER/infra outcome
   pr_url: "https://github.com/{owner}/{repo}/pull/{N}"
   summary: "committed, pushed, draft PR created"
   # on failure only:
   reason: "push rejected: …"
   ```

   ```yaml
   # review-pr (mirrors git-pr-review's three-class Step 6 outcome)
   stage: review-pr
   status: success            # the WORKER/infra outcome
   outcome: success           # success | failure | no-reviews — the Step 6 outcome class
   summary: "3 comments triaged: 2 fixed, 1 deferred"
   # on outcome: failure only:
   reason: "no PR found on this branch"
   ```

   The **`status` vs `verdict` split is load-bearing**: a completed review with `verdict: fail` is dispatch-state `done` (result present) — the sequencer then takes the normal review-fail path. Dispatch-state `failed` is reserved for worker/infrastructure failure. **A review result with `status: failure` carries no verdict** — the review could not run (e.g. `_review.md`'s diff-base preparation failed). The rule applies once the dispatch has reported `done` (a `failed` dispatch never reaches it — the recovery table in § CLI-Adapter Dispatch handles that). Every sequencer checks `status` before reading `verdict`: on `failure`, surface the result's `reason` and STOP with review left `active` for retry — run no `fail`, `reset` or `finish`, and count no rework cycle. Only a `status: success` result reaches the pass/fail branches. The review-pr **`status` vs `outcome` split mirrors it**: `outcome: failure` is dispatch-state `done` (result present), never dispatch-state `failed`; `outcome: no-reviews` is a successful no-op — `/git-pr-review` is a manual triage skill and never requests a review.
2. **Carry the standard subagent context files** — `fab/project/config.yaml`, `fab/project/constitution.md`, and (optional) `context.md` / `code-quality.md` / `code-review.md` (§ Standard Subagent Context). Already true for native prompts; the CLI prompt content MUST carry the same instruction — a worker on a fresh harness has no other awareness of project principles. **This obligation binds every dispatch** on all adapters. For continuation prompts, follow § Worker Continuation.
3. **End with a terminal `fab status refresh <change>` epilogue** (the worker substitutes the 4-char change ID it was dispatched with) so the worker recomputes state from artifacts after finishing (the 3a pull-based recompute). This is the sole `fab status` command a dispatched block runs — see the block-contract carve-out below.

**Delivery mechanism varies; the obligations do not.** *How* the prompt reaches the worker is adapter-specific — the dispatched prompt itself (native), the command's **stdin** (headless CLI), or a **prompt file** plus a one-line **pointer** to it that `fab dispatch deliver` types into the interactive worker after `open` (pane). Compose the **dispatch** prompt content **identically in every case**: the pane worker that follows its pointer is reading the same block prompt, with the same three obligations above. Nothing about the prompt is written differently for the pane arm; only `fab dispatch` chooses how it is handed over. (A continuation message is not a dispatch — see obligation 2's carve-out.)

**Block-contract carve-out.** The universal block-contract line the dispatch sites carry — "do NOT run `fab status` commands; return results only" — is refined to prohibit `fab status` **transition** commands (`start`/`advance`/`finish`/`reset`/`fail`/`skip`) while **REQUIRING** the terminal `fab status refresh <change>`: refresh is a pull-based recompute, not a transition, so it does not violate the invariant that **the sequencer owns all transitions**. Every adapter's block prompt carries this carve-out — including a pane dispatch, where a user may converse with the worker mid-stage: **steering is contract-neutral**, so a steered worker still owes its result file and its terminal refresh, and still never runs a transition command.

**Self-managing stages (ship/review-pr).** Dispatched **ship** and **review-pr** workers (`/fab-fff` Step 4, `/fab-continue`'s ship/review-pr rows) are exempt from the transition prohibition above: they self-manage their **own** stage's `fab status` start/finish/fail exactly as the standalone `/git-pr` / `/git-pr-review` skills do, on every adapter — their prompts carry obligations 1–3 but NOT the prohibition. The sequencer still owns sequencing and never runs a transition for a stage whose worker owns it; the dispatching rows' only-if-still-active guards are the reconciliation seam. Steering stays contract-neutral for these workers too — a steered ship/review-pr pane worker still owes its result file and terminal refresh.

---

## SRAD Autonomy Framework (pointer)

SRAD is the decision framework planning skills use to score decision points (Signal, Reversibility, Agent Competence, Disambiguation → Certain/Confident/Tentative/Unresolved) and decide when to ask vs. assume. The full framework — scoring dimensions, grade thresholds, Critical Rule, artifact markers, and the Assumptions Summary block — lives in the `_srad` helper, loaded by skills that declare `_srad` in their `helpers:` list.

---

## Confidence Scoring

`fab score` computes confidence from `intake.md`; agents never compute it. `_cli-fab.md` § fab score owns the `.status.yaml` schema, formula, and template details.

### Gate Threshold

| Gates | Stage/source | Threshold | Checked by | Bypass / future change |
|-------|--------------|-----------|------------|------------------------|
| One | Intake / `intake.md` | Flat **3.0** for all seven change types | `/fab-ff` and `/fab-fff` via `fab score --check-gate --stage intake` | `--force` bypasses; `getGateThreshold(changeType)` makes future per-type divergence data-only |

A failed gate prevents the automated bracket from entering apply. Apply has no Unresolved-to-intake bounce; the SRAD Critical Rule is enforced by intake-time skills (`/fab-new`, `/fab-clarify`).

The seven change-type names are enumerated in `_cli-fab.md` § fab status (`set-change-type`); `fab status set-change-type` sets the type on a change.

### Invocation

- `/fab-new` and `/fab-draft` persist the intake score through `_intake.md` Step 7.
- `/fab-clarify` re-persists it after resolving assumptions.
- `/fab-ff` and `/fab-fff` check the one intake gate before the automated bracket.
- `/fab-continue` never scores at apply entry or later; intake is authoritative.

### Bulk Confirm (pointer)

`/fab-clarify` offers a bulk-confirm flow for Confident assumptions — defined in `fab-clarify.md` (Step 2, Suggest Mode), the sole authority for its trigger and semantics.
