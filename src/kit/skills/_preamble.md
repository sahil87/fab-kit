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
- HexoKit Reference
- Common fab Commands
- Next Steps Convention
- Subagent Dispatch (core)
- SRAD Autonomy Framework (pointer)
- Confidence Scoring

---

## Path Convention

Resolve script and file paths relative to the repository root (the agent's working directory). Keep them relative.

---

## Context Loading

Load the relevant layers before generating or validating artifacts.

### 1. Always Load

Read this layer unless the skill overrides it in its Context Loading section or header. Derive exceptions from those declarations and never enumerate the exception set here.

- **`fab/project/config.yaml`** — project identity and workflow configuration
- **`fab/project/constitution.md`** — project principles and constraints (MUST/SHOULD/MUST NOT rules)
- **`fab/project/context.md`** — free-form project context: tech stack, conventions, architecture *(optional — no error if missing)*
- **`fab/project/code-quality.md`** — coding standards for apply/review: principles, anti-patterns, test strategy *(optional — no error if missing)*
- **`fab/project/code-review.md`** — review policy: severity definitions, scope, rework budget *(optional — no error if missing)*
- **`docs/memory/index.md`** — memory landscape (which domains exist; a domain may contain sub-domains — see § Memory File Lookup)
- **`docs/specs/index.md`** — specifications landscape (pre-implementation design intent, human-curated)

When the skill runs preflight (§ 2 below), read the required project files for content. Preflight checks that they exist. For additional helpers, see § Skill Helper Declaration.

### 2. Change Context (when operating on an active change)

Resolve the active change and load its state by running the preflight script:

1. **Run preflight**: Execute `fab preflight [change-name]` via Bash — pass the optional change-name argument if the skill received one
2. **Check exit code**: If the script exits non-zero, STOP and surface the stderr message to the user (it contains the specific error and suggested fix)
3. **Parse stdout YAML**: On success, parse the YAML output for `id`, `name`, `change_dir`, `stage`, `display_stage`, `display_state`, `progress`, `plan`, and `confidence` fields — use these for all subsequent change context instead of re-reading `.status.yaml`. Use `id` (4-char change ID) for script invocations; use `name` for display, path construction, and artifact metadata.
4. **Log command**: Call `fab log command "<skill-name>" "<id>"` where `<skill-name>` is the invoking skill (e.g., `fab-continue`) and `<id>` is the `id` field from the preflight YAML output.
5. Load all completed artifacts in the change folder (`intake.md`, `plan.md`) — read each file that exists so you have full context of what has been decided so far.

> **Change-name override**: An explicit change resolves by case-insensitive substring against active change folders in `fab/changes/`. It accepts full folder names, partial slugs, and four-character IDs, and leaves the active pointer intact.

See `_cli-fab.md` § fab preflight (extended) for validation.

### 3. Memory File Lookup (when operating on an active change)

Use the intake's **Affected Memory** entries (`domain/name` or `domain/sub-domain/name`). Under the memory root, read the domain index, then the sub-domain index if applicable, then each referenced topic file marked new, modify, or remove. Note missing files or domains and continue. Hydrate creates new entries.

### 4. Source Code Loading (during implementation and review)

Read the files touched by the change from the tasks and requirements. For apply's neighboring-code read, see `fab-continue.md` § Pattern Extraction. For review, re-read the touched files and their surroundings to verify consistency.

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

**Allowed values**: `_generation`, `_review`, `_cli-fab`, `_cli-fab-lifecycle`, `_cli-fab-pr`, `_cli-fab-docs`, `_cli-fab-pane`, `_cli-external`, `_cli-agents`, `_srad`, `_pipeline`, `_intake`, `_dispatch`, `_memory-write`.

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

---

## HexoKit Reference

Before any hexokit operation, check `command -v hexokit >/dev/null 2>&1`. If hexokit is absent, skip the operation silently.

See `_cli-external.md` § hexokit (HexoKit) for tool delegation and `_dispatch.md` § HexoKit Reference for pipeline escalation.

---

## Common fab Commands

Command signatures and flags are documented in `_cli-fab.md`, `_cli-fab-lifecycle.md`, `_cli-fab-pr.md`, `_cli-fab-docs.md`, and `_cli-fab-pane.md`.

| Command | Purpose | Canonical form |
|---------|---------|----------------|
| `fab preflight [<change>]` | Validate init + resolve active change; outputs YAML with `id`/`name`/`change_dir`/`stage`/`display_stage`/`display_state`/`progress`/`plan`/`confidence`. Non-zero exit on error. | `fab preflight` |
| `fab score [--check-gate] [--stage intake] <change>` | See § Confidence Scoring. | `fab score --check-gate --stage intake <id>` |
| `fab log command "<skill>" [<change>]` | Best-effort command telemetry — always exits 0 given valid usage (internal failures become a stderr warning, never an error; cobra arg-count errors are usage errors that exit 2 before RunE). No shell guard needed. | `fab log command "fab-continue" "<id>"` |
| `fab change <sub>` | Change lifecycle: `new --slug <slug>`, `switch <name>\|--none`, `resolve [<override>]`, `rename`, `list [--archive] [--show-stats]`, `archive <change>\|--migrate-legacy`, `restore <change> [--switch]`. | `fab resolve --folder` *(note: the query flags live on top-level `fab resolve` only — `fab change resolve` takes a bare `[<override>]`, no flags)* |
| `fab resolve [--id\|--folder\|--dir\|--status\|--pane\|--base-branch\|--default-branch] [--or-none] [<change>]` | Read-only lookup for a change (4-char ID by default) or a branch name. `--or-none` prints exactly `(none)` and exits 0 when the change is missing or bare resolution is ambiguous. Other errors stay non-zero. Use `--default-branch` on its own for the repository default. `fab preflight` is the validation gate. See `_cli-fab.md` § fab resolve. | `fab resolve --folder --or-none` |
| `fab status <sub> <change>` | State machine + metadata. Key subcommands: `finish <stage>`, `advance <stage>`, `start <stage>`, `reset <stage>`, `skip <stage>`, `fail <stage>` (review/review-pr only), `set-change-type <type>`, `set-acceptance <field> <value>` (updates `plan:` block), `add-issue <id>`, `add-pr <url>`. | `fab status finish <id> <stage>` |

**Key behaviors** to remember without loading `_cli-fab`:

- `fab status finish <change> <stage>` auto-activates the next pending stage. Do not start it again. After `ship`, the automatic pipeline ends and only an explicit `start` enters `review-pr`.
- `fab status finish <change> review` auto-logs review `"passed"`; `fab status fail <change> review` auto-logs `"failed"`.
- `<change>` argument everywhere accepts 4-char ID, folder substring, or full folder name.
- **Failure rule**: any fab command that exits non-zero → STOP and surface stderr; resumability handles the re-run. This rule defers to explicit per-command or per-skill handling.

---

## Next Steps Convention

End with a `Next:` line per § Lookup Procedure unless the skill's own output instructions define a different ending.

**Format**: `Next: /fab-command` or `Next: /fab-commandA, /fab-commandB, or /fab-commandC`

At `review-pr (pass)`, print `Pipeline complete.` and omit `Next:`.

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

See `_srad.md` for decision grades, autonomy, artifact markers, and assumption summaries.

---

## Confidence Scoring

Compute intake confidence only through `fab score`. See `_cli-fab.md` § fab score (extended) for scoring, persistence, and the intake gate.
For bulk confirmation of Confident assumptions, see `fab-clarify.md` Step 2 (Suggest Mode).
