---
name: _cli-fab
description: "Fab CLI reference for calling conventions, pipeline commands, and common errors."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Fab CLI Reference

> Skills reach this reference by section pointer. `_preamble.md` § Common fab Commands summarizes the most-used pipeline commands.

## Contents

- Calling Convention
  - Exit-Code Convention
  - `<change>` Argument
  - Commands covered in `_preamble` Common fab Commands
- fab change (extended subcommand details)
- fab status (extended subcommand details)
  - stage_hooks
- fab score (extended)
  - Schema
  - Formula
  - Template
- fab preflight (extended)
- fab log (extended)
- fab resolve (extended)
- Other Commands
  - fab batch
- Common Error Messages

| Reference | Commands |
|-----------|----------|
| `_cli-fab-lifecycle.md` | Workspace commands (`init`, `upgrade-repo`, `sync`, `update`), `fab config`, `fab doctor`, `fab migrations-status`, `fab kit-path`, `fab setup` |
| `_cli-fab-pr.md` | `fab impact`, `fab pr-meta`, `fab pr-sync` |
| `_cli-fab-docs.md` | `fab docs-index` |
| `_cli-fab-pane.md` | `fab pane map`, `fab pane open`, `fab dispatch` (including `fab dispatch resolve`, the structured which-agent/which-rung query) |

See `gig skill` for agent selection and launch commands.

---

## Calling Convention

`fab <command> <subcommand> [args...]`. `fab` is a router dispatching workspace commands (`init`, `upgrade-repo`, `sync`, `update`, `doctor`, `migrations-status`) to `fab-kit` and everything else to the per-version `fab-go` binary resolved from the pinned version in `fab/.fab-version` (a one-line plain-text sibling of `fab/.kit-migration-version`; the sole version source — a stale `fab_version:` key left in `fab/project/config.yaml` is no longer read). `--version`/`-v`/`--help`/`-h`/`help` are handled inline. `fab-go` auto-fetches from GitHub releases on cache miss.

`fab -h` composes help from both binaries. `fab --version` prints the system binary version; inside a fab repo a second line shows the project-pinned version.

See `_cli-fab-lifecycle.md` for workspace command exit semantics and `upgrade-repo` version resolution.

### Exit-Code Convention (`fab-go` commands)

`0` indicates success, `1` operational failure, and `2` invalid usage. The argument parser returns `2` for invalid flags, argument counts, commands, and flag combinations it rejects. Command-level refusals, including some flag conflicts, return `1`. See § fab batch and `_cli-fab-pane.md` § restart for examples. See `_cli-fab-pane.md` § fab pane and `_cli-fab-docs.md` § fab docs-index for their domain-specific exits. See § Removed pane verbs in `_cli-fab-pane.md` for the exit-`2` replacement pointers.

### `<change>` Argument

All commands accept the unified `<change>`: a 4-character ID, case-insensitive folder substring, or full folder name. Pass the name without its directory prefix or a `.status.yaml` suffix.

### Commands covered in `_preamble` Common fab Commands

`fab preflight`, `fab score`, `fab log command`, `fab change`, `fab resolve`, `fab status` — headline coverage lives there. The sections below give extended flag details for these commands. The table above identifies the other command families.

---

## fab change (extended subcommand details)

Use `fab change <subcommand> --help` for flags. `new --slug <slug>` and `rename --folder <folder> --slug <slug>` require 2–6 lowercase kebab-case words. New can take an explicit `--change-id <4char>`, `--skill <name>`, and `--log-args <desc>`. Rename preserves the folder's date and ID. See § fab resolve for the flag-free `fab change resolve [<override>]`. `switch <name> | --none` sets or clears the active symlink. `list [--show-stats]` prints stage information and optionally the net true impact.

`fab change archive <change> [--description "<text>"] [--report]` requires a tracked `.status.yaml` in HEAD and a stageable `fab/changes/archive.jsonl`. Archive and legacy migration reject malformed or unmerged ledgers. Archive also refuses an unmerged `fab/backlog.md`. One refusal lists all offending paths grouped by reason, including modified, untracked, ignored, or index-flagged files. The guard permits modifications to the committed `.status.yaml` and Fab's own empty lock files. Archive appends a ledger record and stages the folder deletion and ledger. The record contains `id`, `name`, `title`, `summary`, `prs`, and the repo-relative deletion `path`. The title defaults to the intake heading, then the humanized slug. Archive clears a matching active pointer and removes `.fab-dispatch/{id}/` best-effort.

Archive marks the exact-ID backlog item in the working file. It stages a tracked backlog only when that file equals the current index blob with this one mark applied. Otherwise it reports `backlog: done (not staged — fab/backlog.md has other changes)`. The same comparison on retry lets archive stage a mark written during a previous attempt. A failed `git add` exits non-zero.

`fab change archive --migrate-legacy [--report]` converts the former archive directory to the ledger. It records only folders whose deletion it stages. Folders still on disk are reported with their reasons, including local edits, index flags, ignored files, missing committed status files, or name collisions. The tracked legacy index and marker are removed once every folder holding a `.status.yaml` is gone. Other files and directories remain in place. The command takes no change argument and appends each name only once. Each run stages its records and folder deletions in one atomic index write, then updates the worktree. A file that changed after it was staged for deletion stays on disk and is reported. If an earlier run was interrupted after its index write, the command refuses without changing anything and prints the steps to finish by hand.

`fab change restore <change> [--switch] [--report]` matches the ledger by exact four-character ID, full name, or case-insensitive name substring. It recovers the folder from Git at the recorded path and requires `.status.yaml` at the source revision. It uses HEAD to undo a staged deletion. If a previous restore already returned the active folder to HEAD and the working files and index still match, a retry removes and stages the ledger entry. A legacy source that remains tracked in both HEAD and the index keeps its ledger entry and produces an error. Restore stages the folder and ledger update, optionally activates the change, and leaves dispatch state absent. If the ledger has no match and the folder is active in the worktree, restore reports it as already restored.

Archive, restore, and legacy migration leave changes staged for the caller to commit. `fab change list --archive` and `fab change archive-list` print folder names in ledger order. `--show-stats` applies to active changes.

Default archive output is YAML with `action`, `name`, `delete`, `ledger`, `pointer`, and `backlog`. Successful deletion reports `delete: deleted` and `ledger: appended`. Restore replaces `delete` with `restore` and omits `backlog`. Use `--report` for a human-readable summary ending in `Archive complete.` or `Restore complete.` on success. Parse YAML in scripts.

- An already-archived change prints `already archived: {name}` and exits 0 in either output mode after successful staging. The retry checks for ledger and backlog conflicts, restages the ledger, and applies the same backlog rule. Ambiguous references and staging failures are errors.
- A guard refusal exits 1 before changing tracked files or the ledger and identifies the paths to commit or discard. If a later step fails, the command prints the partial result and exits 1 with the error on stderr.

---

## fab status (extended subcommand details)

Use `fab status <subcommand> --help` for positional forms. Transition refusals leave the stage unchanged.

- A disallowed source state returns `Cannot {event} stage '{stage}' — current state is '{state}', no valid transition`. See § stage_hooks for the failed post-hook case.
- A forbidden target state returns `Cannot {event} stage '{stage}' — target state '{state}' is not allowed for this stage`.
- Starting a stage while another stage is already active returns `Cannot start stage '{stage}' — stage '{other}' is already active` before running any pre hook or writing `.status.yaml`.

| Event | Transition and side effects |
|-------|----------------------------|
| `finish <change> <stage> [driver]` | Marks the stage done and activates the next pending stage through `ship`. `finish ship` leaves `review-pr` pending for manual start. After `finish`, proceed with the stage it activated. |
| `start <change> <stage> [driver] [from] [reason]` | Pending → active. Also accepts failed → active for review and review-pr. Refuses if another stage is already active. |
| `advance <change> <stage> [driver]` | Active → ready. Ship and review-pr refuse this event. |
| `reset <change> <stage> [driver] [from] [reason]` | Done, ready, or skipped → active. Resets downstream stages to pending. Entries with non-zero iterations retain their iteration count, first start, and cumulative active time while clearing the latest pass's timestamps and driver. |
| `skip <change> <stage> [driver]` | Pending or active → skipped and cascades to pending downstream stages. Intake refuses this event. |
| `fail <change> <stage> [driver] [rework]` | Review and review-pr only, active → failed. |

See § fab log (extended) for automatic stage-transition events. Finish and fail on review or review-pr auto-log `passed` and `failed`. Skills leave transition and review logging to those commands.

`fab status refresh [<change>]` recomputes inferred `change_type` and `confidence` from intake and `plan.generated`, `task_count`, `acceptance_count`, and `acceptance_completed` from the plan. Missing artifacts are safe. Without a change argument it uses normal active-change resolution. Unresolvable changes and unreadable status files fail. `advance`, `finish`, and `preflight` also refresh artifact-derived fields.

| Metadata subcommand | Caller contract |
|---------------------|-----------------|
| `set-change-type <change> <type>` | Accepts `feat`, `fix`, `refactor`, `docs`, `test`, `ci`, and `chore`. Marks the source as `explicit` so refresh preserves it. Sources absent or set to `inferred` can be recomputed. |
| `set-summary <change> <text>` | Writes the one-line `.status.yaml` `summary:` consumed by FKF logs. An empty summary is omitted from status. Stages do not auto-populate it. |
| `set-base-branch <change> <branch>` | Requires a non-empty plain branch name. An unpushed dependency branch is accepted. Branch-creation callers set this field. |
| `set-acceptance <change> <field> <value>` | Updates `plan:` fields `generated` (bool), `task_count`, `acceptance_count`, and `acceptance_completed` (int). |
| `add-issue <change> <id>` / `add-pr <change> <url>` | Append idempotently. |

`set-checklist` exits `1` with `"set-checklist" is now "set-acceptance" — run fab status set-acceptance instead.` Pass `<change> <certain> <confident> <tentative> <unresolved> <score>` to `set-confidence`. `set-confidence-fuzzy` appends `<mean_s> <mean_r> <mean_a> <mean_d>`. Both accept an ignored `--indicative`. Event commands given `tasks` exit `1` with `"tasks" stage was removed — run "fab status <event> <change> apply" instead. plan.md is now generated at apply entry.` The `spec` spelling exits `1` with `"spec" stage was removed — spec.md is now generated at apply entry. Use "apply".`

| Query | Text stdout | `--json` |
|-------|-------------|----------|
| `get-summary <change>` | One line, empty if absent. The FKF log then uses the change slug. | `{"summary":"…"}` (empty string if absent) |
| `get-base-branch <change>` | Plain branch, empty if absent. See § fab resolve for fallback resolution. | `{"base_branch":"…"}` (empty string if absent) |
| `get-issues <change>` / `get-prs <change>` | One item per line | Array of strings (empty `[]`) |
| `current-stage <change>` | Stage ID | `{"stage":"apply"}` |
| `all-stages` | Stage IDs in pipeline order | `["intake","apply","review","hydrate","ship","review-pr"]` |
| `progress-map <change>` | One `stage:state` pair per line | Ordered array of `{stage,state}` |
| `display-stage <change>` | `stage:state` | `{"stage":"apply","state":"active"}` |
| `plan <change>` | One `key:value` pair per line | `{generated,task_count,acceptance_count,acceptance_completed}` with live acceptance counts |
| `confidence <change>` | One `key:value` pair per line | `{certain,confident,tentative,unresolved,score}` |
| `progress-line <change>` | Single display line | Unavailable |
| `validate-status-file <change>` | No stdout. Exit non-zero on schema violations. | Unavailable |

JSON keys evolve additively without a schema version field.

### stage_hooks (project-config pre/post stage commands)

`fab status start` and `fab status finish` honor an optional `stage_hooks` map in `fab/project/config.yaml` (not seeded by the scaffold — add the key by hand). Use this map for pipeline transitions. Claude Code settings hooks are configured separately.

```yaml
stage_hooks:
  apply:
    pre: ./scripts/check-clean-tree.sh   # any sh -c command line
    post: make test
```

| Hook | Fires | On failure (non-zero exit) |
|------|-------|---------------------------|
| `pre` | Before `start`'s transition is applied | **Blocks the stage from starting** — the transition is not applied, the command errors |
| `post` | After `finish`'s transition **is saved** (stage already `done`, next stage already auto-activated) | The command errors, but the saved transition stands |

- **Execution**: `sh -c "<command>"` from the repo root, stdout/stderr passed through. An empty/absent hook (or a missing config file) is a silent no-op.
- **Auto-activation caveat**: pre hooks fire only on an explicit `fab status start` — `finish`'s auto-activation of the next pending stage does NOT run that stage's pre hook.
- **Failing-post-hook re-run trap**: by the time a post hook runs, the stage is already `done` — re-running `fab status finish <change> <stage>` after fixing the hook does NOT re-fire it (`done` is not a valid `finish` source state; the re-run errors). Run the hook command by hand instead, or `reset` the stage first if the transition genuinely needs replaying.

---

## fab score (extended)

`fab score [--stage intake] <change>` reads `intake.md` and persists confidence in `.status.yaml`. The YAML report appears on stdout only after the score write and confidence log append succeed. Stdout contains `confidence` with the counts, `score`, and `delta`, plus `fuzzy` and `dimensions` when parseable SRAD dimensions exist. A failed intake read, status load, write, or log append exits non-zero with stderr.

`fab score --check-gate [--stage intake] <change>` is read-only. It exits non-zero below the flat `3.0` intake gate for every change type. Gate YAML includes `gate` (`pass` or `fail`), `score`, `threshold`, `change_type`, and the four counts. Below threshold, the report still prints and stderr says `intake gate failed: score <score> below threshold <threshold>`. An intake read failure exits non-zero with distinct stderr. Scoring uses intake regardless of the `--stage` spelling.

### Schema (in `.status.yaml`)

```yaml
confidence:
  certain: 12
  confident: 3
  tentative: 2
  unresolved: 0
  score: 2.1
```

Counts are derived from the scored dimensions. Only `score` gates the pipeline. An existing `confidence.indicative` key is tolerated on read and dropped when saved.

### Formula

See `_srad.md` § SRAD Scoring for the composite and grade bands. For each parseable Assumptions row, let `c` be its composite.

```text
penalty(c) = 0                       if c >= 80
             (80 - c) / 30 * 0.50    if 50 <= c < 80
             0.50 + (50 - c)/50*2.50 if c < 50

score = clamp(5.0 − Σ penalty(composite), 0, 5)
```

The gate compares the clamped score rounded to one decimal. A single row with composite `19.6` is Unresolved and still passes with a rounded score of `3.0`. With no parseable rows, the score is `0.0` and the gate fails. There is no hard-fail short-circuit or coverage factor. `expected_min` and hand-written grades do not affect the score.

### Template

`$(fab kit-path)/templates/status.yaml` starts with zero grade counts and score `0.0`. See `_preamble.md` § Confidence Scoring for the callers that persist the intake score.

---

## fab preflight (extended)

`fab preflight [<change-name>]` validates project config, constitution, change resolution, and status. It emits YAML with `id`, `name`, `change_dir`, `stage`, `display_stage`, `display_state`, `progress`, `plan`, and `confidence`. A validation failure exits non-zero with stderr. It attempts the artifact refresh described under § fab status before reporting. Refresh failures do not block preflight and no stage transition runs.

---

## fab log (extended)

```text
fab log command <cmd> [change] [args]
fab log confidence <change> <score> <delta> <trigger>
fab log review <change> <result> [rework]
fab log transition <change> <stage> <action> [from] [reason] [driver]
fab log dispatch <change> <stage> start [--rung native] [--kind <fresh|continuation>] [--cli <cli>] [--model <model>] [--effort <effort>]
fab log dispatch <change> <stage> end [--rung native] --state <done|failed>
fab log task <change> <task-id> done
```

`command` appends telemetry to `.history.jsonl` and exits `0` on valid usage even if the root, explicit change, or log is unavailable. Such failures produce one `Warning: fab log command: …` line on stderr. With no change argument, an absent or dangling active pointer is a silent no-op. Usage errors still exit `2`.

`dispatch` records native worker runs. The rung defaults to `native` and the start kind defaults to `fresh`. The end targets the stage's latest native start. A repeat end leaves earlier starts open. End calls ignore `--kind`, `--cli`, `--model`, and `--effort` and copy those values from the matched start.

Both events carry `event: dispatch`, an RFC3339 UTC `ts`, `stage`, `action` (`start` or `end`), `rung`, `kind`, and `run` (an 8-character lowercase hex token). Empty `cli`, `model`, and `effort` fields are omitted. The end keeps the start's token and adds `state` and `duration_s` (elapsed whole seconds, clamped at zero).

`dispatch` always exits 0 with valid Cobra usage. An unknown stage, action, or start kind, a rung other than `native`, a missing or invalid end state, an end with no matching open start, or an internal failure produces one `Warning: fab log dispatch: …` line on stderr and appends nothing. Cobra usage errors exit 2.

`task` appends a completion event to the resolved change's `.history.jsonl` with `event: task`, an RFC 3339 UTC `ts`, the `task` ID, and `action: done`. Valid Cobra usage exits 0 with empty stdout. Task IDs must match `^T\d{3,}$` and the action must be `done`. Invalid values, resolution failures, and history read or append failures produce one `Warning: fab log task: …` line on stderr without an event. Wrong argument counts exit 2.

Status transitions record their own `stage-transition` events best-effort. When a stage enters `active`, they record `enter` or `re-entry`. When a stage leaves `active`, they record `exit` with the destination `state`, `duration_s` (whole seconds clamped at zero), and the caller's `driver` when supplied. An unavailable start timestamp omits `duration_s`.

`command`, `dispatch`, and `task` use best-effort logging. `confidence`, `review`, and `transition` fail non-zero on errors. Score calls, change creation, and rename log their own events. Pipeline skills call `fab log dispatch` only on the native arm per `_dispatch.md` § Worker Run History.

---

## fab resolve (extended)

Pure query, no side effects.

```
fab resolve [--id|--folder|--dir|--status|--pane|--base-branch|--default-branch] [--or-none] [--server <name>] [<change>]
```

| Flag | Output |
|------|--------|
| `--id` (default) | 4-char change ID |
| `--folder` | Full folder name |
| `--dir` | Directory path (`fab/changes/.../`) |
| `--status` | `.status.yaml` path |
| `--pane` | Tmux pane ID (errors `ERROR: no tmux pane found for change "<folder>"` if no matching pane) |
| `--base-branch` | The change's recorded `base_branch` when `refs/remotes/origin/<base_branch>` resolves, otherwise the default branch of the change's project. Runs from the Fab project root |
| `--default-branch` | The default branch of the current Git worktree, resolved from the working directory. Works in Git worktrees without Fab metadata |
| `--or-none` | Absence-as-data opt-in: maps **state-sentinel** resolution failures to the exact token `(none)` on stdout + exit `0` — not-found always (bare and with an explicit `<change>` override); ambiguous **only bare** ("multiple changes exist, none active" IS the no-active-change state — a named-but-multi-matching override stays a non-zero error). Infrastructure errors (missing `fab/` root, I/O) stay non-zero, flag or no flag |
| `--server <name>` / `-L <name>` | Pane mode only: target tmux socket (`tmux -L <name>`), searched server-wide across all sessions; skips the `$TMUX` requirement. Without it, pane lookup is current-session-only and requires `$TMUX` (`ERROR: not inside a tmux session` otherwise) |

The seven output-mode flags are **mutually exclusive**. Passing two exits `2`. Passing a `<change>` argument or `--or-none` with `--default-branch` also exits `2`. For change-resolving modes, `--or-none` replaces the usual output with `(none)` only on a qualifying change-resolution failure. Later failures, such as a failed pane lookup or an unreadable status file, stay non-zero.

Both branch queries print a plain branch name followed by a newline. Qualify the printed name as `refs/remotes/origin/<name>` for local Git operations. The repository default is the first match in this order.

1. The target of `refs/remotes/origin/HEAD`. Verify the full symbolic target under `refs/remotes/origin/`, then strip that prefix.
2. The non-empty result of `gh repo view --json defaultBranchRef -q .defaultBranchRef.name` on success. A failed command falls through silently. The name can refer to a branch that hasn't been fetched.
3. `main` if `refs/remotes/origin/main` resolves, otherwise literal `master`.

The token is exactly `(none)` — not `none` (a legal 4-char change ID, so it would collide with `--id` output) and not empty output (illegible in transcripts, and hazardous in command substitution: `cd $(fab resolve --dir …)` with empty output cds to `$HOME`). Without the flag, absence stays an error (the hard stop `$(…)` consumers rely on) — absence-as-data is strictly opt-in. Conceptual split: **`fab preflight` is the validation gate (non-zero on a bad state by design); `fab resolve` is the pure query that can answer "none" when asked.**

`fab change resolve` is a thin wrapper over this same implementation with `--folder` mode fixed — and deliberately flag-free (no `--or-none`; the query flags live on top-level `fab resolve` only). Callers needing the probe form use `fab resolve --folder --or-none`.

---

## Other Commands

| Command | Purpose |
|---------|---------|
| `fab shell-init <bash\|zsh\|fish>` | Emits a shell completion script for sourcing. See `fab shell-init --help`. |
| `fab skill [topics]` | Prints the static shll-standard skill bundle as raw Markdown. The reserved `topics` argument lists available topics. See `fab skill --help`. |
| `fab fab-help` | Renders the workflow and grouped command overview shown by `/fab-help`. See `fab fab-help --help`. |
| `fab help-dump` | Hidden command that emits the shll.ai command-reference JSON (`schema_version: 1`). See `fab help-dump --help`. |
| `fab serve --stdio` | Hidden NDJSON v1 stdio worker for persistent IPC clients (`--stdio` required; exit 2 otherwise). |

### fab batch

`fab batch <new|switch|archive> [flags] [targets...]` operates on multiple targets. Launching worktrees with `new` or `switch` requires `$TMUX`, then `wt`. Their list paths need neither.

Use `fab batch archive --quiet --yes` to archive all eligible changes non-interactively.

- Running with both `--dry-run` and `--yes` exits `1` with `ERROR: --dry-run and --yes are mutually exclusive`.
- An empty archivable set exits 0 before the prompt or TTY check.
- With a nonempty set, archive-all prompts on a TTY with a default of No. If archive-all would prompt on non-TTY stdin, it refuses and asks callers to pass `--yes`. `--dry-run` lists the set without prompting.
- Explicitly named targets skip the prompt and TTY check. If none resolves to an active or archived change, the command exits 1. A per-change data-loss guard refusal is reported as a skip while the batch continues.

See `fab batch <sub> --help` for flags.

---

## Common Error Messages

Messages use `{arg}` for the supplied change reference.

| Error | Cause | Fix |
|-------|-------|-----|
| `No change matches "{arg}".` | An override was given but matches no folder in `fab/changes/` (exact match tried first, then substring — both case-insensitive) | Check `fab change list` |
| `Multiple changes match "{arg}": {list}.` | Ambiguous substring matched multiple folders | Use a more specific identifier (4-char ID or full folder name) |
| `No active changes found.` | An override was given but `fab/changes/` contains no change folders at all | Run `/fab-new` or `/fab-draft` |
| `No active change. Run /fab-new <description> to start one, or /fab-switch to activate an existing one.` | No override, `.fab-status.yaml` symlink absent **or dangling** (its target `.status.yaml` no longer exists — e.g. change archived/deleted underneath), and zero candidate changes (a single candidate would auto-resolve) | Follow the message — `/fab-new` or `/fab-switch` |
| `No active change (multiple changes exist — use /fab-switch).` | No override, symlink absent **or dangling**, and multiple changes exist (no single-change guess possible) | Run `/fab-switch` |
| `fab/changes/ not found.` | The `fab/changes/` directory is missing | Run `fab init` or check the CWD is the repo root |

Archive retries an already-archived target only for a not-found resolution. Ambiguity remains an error.
