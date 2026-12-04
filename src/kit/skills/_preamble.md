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
- Subagent Dispatch (core)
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
helpers: [_generation, _review, _srad, _pipeline, _dispatch]
---
```

**Allowed values**: `_generation`, `_review`, `_cli-fab`, `_cli-fab-lifecycle`, `_cli-fab-pr`, `_cli-fab-docs`, `_cli-fab-pane`, `_cli-external`, `_cli-agents`, `_srad`, `_pipeline`, `_intake`, `_dispatch`.

**Not allowed**: `_naming` (see § Naming Conventions), `_cli-rk` (see § HexoKit (rk) Reference for detection and `_dispatch.md` / `_cli-external.md` for usage).

**Implicit** (never list): `_preamble` itself is loaded universally.

**Semantics**: After reading `_preamble` and before executing the skill body, the agent MUST read `.agents/skills/{helper}/SKILL.md` for each declared helper. Skills that declare no `helpers:` list (or an empty list) load only `_preamble` before executing the skill body.

**Stage-conditional loading**: A skill MAY instead load a helper at its point of use via an explicit in-body read instruction (e.g., "read `.agents/skills/_review/SKILL.md` before entering Review Behavior"). Frontmatter `helpers:` declares unconditional pre-body loads; in-body read instructions declare conditional ones — a helper loaded this way is intentionally absent from the frontmatter list. `/fab-continue` uses this for `_intake` and `_srad` (intake regeneration), `_generation` and `_srad` (plan generation), `_review` (review behavior), and `_dispatch` (post-intake stage dispatch in the sequencer).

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

Before any rk operation, check `command -v rk >/dev/null 2>&1`. If rk is absent, skip the operation silently.

See `_cli-external.md` § rk (HexoKit) for tool delegation and `_dispatch.md` § HexoKit (rk) Reference for pipeline escalation.

---

## Common fab Commands

These command families cover ~90% of skill usage. The full reference for command signatures and flags spans `_cli-fab.md`, `_cli-fab-lifecycle.md`, `_cli-fab-pr.md`, `_cli-fab-docs.md`, and `_cli-fab-pane.md`.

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

## Subagent Dispatch (core)

Dispatch sub-skills with the Agent tool (`subagent_type: "general-purpose"`). The Skill tool expands the sub-skill into the caller's context and loses the sequencer's pipeline, so reserve it for a terminal hand-off such as `/fab-proceed` → `/fab-fff`.

A dispatch prompt names the deployed skill file (`.agents/skills/{skill}/SKILL.md`), the specific behavior, the change ID for resolution, and the expected return format. It instructs the worker to read these files before executing its task, at every nesting level:

- Required (report an error if missing): `fab/project/config.yaml` and `fab/project/constitution.md`
- Optional (skip if missing): `fab/project/context.md`, `fab/project/code-quality.md`, and `fab/project/code-review.md`

When the caller assigns a role or stage, run `fab dispatch resolve <role-or-stage> -o yaml` immediately before a fresh dispatch and surface the resolved YAML. Flag an all-empty resolution and stop before dispatching.

For native dispatch, pass a non-empty `model_alias` as the Agent tool's `model` parameter. Omit the parameter when the alias is empty so the worker inherits the session model. Express non-empty `result.effort` as an imperative in the prompt (e.g. ``Operate at `high` reasoning effort for this task.``), and omit it when empty.

See `_dispatch.md` § Stage Dispatch Procedure for pipeline stages, including worker continuation, the CLI adapter, pane readiness, and dispatch-prompt obligations.

---

## SRAD Autonomy Framework (pointer)

SRAD is the decision framework planning skills use to score decision points (Signal, Reversibility, Agent Competence, Disambiguation → Certain/Confident/Tentative/Unresolved) and decide when to ask vs. assume. The full framework — scoring dimensions, grade thresholds, Critical Rule, artifact markers, and the Assumptions Summary block — lives in the `_srad` helper, loaded via `helpers:` or an explicit in-body read.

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
