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
- fab change (extended subcommand details)
- fab status (extended subcommand details)
- fab score (extended)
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
| `_cli-fab-pane.md` | `fab pane`, `fab dispatch` (including `fab dispatch resolve`, the structured which-agent/which-rung query) |

Agents themselves — which CLI, model and effort plays a role, and starting one — are **gig's** (`gig who`, `gig start`, `gig run`, `gig preset`, `gig models`); fab has no agent launcher.

---

## Calling Convention

`fab <command> <subcommand> [args...]`. `fab` is a router dispatching workspace commands (`init`, `upgrade-repo`, `sync`, `update`, `doctor`, `migrations-status`) to `fab-kit` and everything else to the per-version `fab-go` binary resolved from the pinned version in `fab/.fab-version` (a one-line plain-text sibling of `fab/.kit-migration-version`; the sole version source — a stale `fab_version:` key left in `fab/project/config.yaml` is no longer read). `--version`/`-v`/`--help`/`-h`/`help` are handled inline. `fab-go` auto-fetches from GitHub releases on cache miss.

`fab -h` composes help from both binaries. `fab --version` prints the system binary version; inside a fab repo a second line shows the project-pinned version.

See `_cli-fab-lifecycle.md` for workspace command exit semantics and `upgrade-repo` version resolution.

### Exit-Code Convention (`fab-go` commands)

The `fab-go` binary (everything the router does not dispatch to `fab-kit`) follows the toolkit convention: **`0` success / `1` operational failure / `2` usage error**. A **usage error** is a malformed invocation caught at parse/validation time — an unknown/malformed flag (`fab score --nope`), an arg-count violation (`fab score` with no args), an unknown subcommand (`fab nonsense`), or a mutually-exclusive flags-group conflict (`fab resolve --status --folder`). An **operational failure** is a syntactically valid invocation that fails on a runtime/data condition (a missing change, a failed preflight, a below-gate `--check-gate`, a tmux/gh/filesystem error). Success is `0`.

Classification follows execution phase, never message text: cobra failures before `RunE` exit `2`; errors from inside `RunE` exit `1`. The testable `run()` helper records whether execution began, and no path inspects stderr to classify.

**Coexistence with in-handler domain schemes (no renumbering)**: the pane family (`2` = pane missing, `3` = other tmux failure) and `fab docs-index --check` (`0`/`1`/`2`, `2` = destructive loss) set their non-1 codes via `os.Exit` *inside* the handler, which bypasses `main()`'s usage/operational mapping entirely — their codes are unchanged. For those subcommands exit `2` is therefore intentionally ambiguous between "usage error" (at parse time) and the domain meaning (in-handler); this is documented per subcommand (see `_cli-fab-pane.md` § fab pane and `_cli-fab-docs.md` § fab docs-index), which principle №4 sanctions, rather than renumbered (renumbering would break the pinned pane test and downstream consumers). A usage error is a static caller bug fixable at authoring time, not a runtime condition scripts branch on, and stderr wording disambiguates.

### `<change>` Argument

All commands accept the unified `<change>`: 4-char ID (`yobi`), folder substring (`fix-kit`), or full folder name (`260227-yobi-fix-kit-scripts`). Bare directory paths and `.status.yaml` paths are NOT accepted.

### Commands covered in `_preamble` Common fab Commands

`fab preflight`, `fab score`, `fab log command`, `fab change`, `fab resolve`, `fab status` — headline coverage lives there. The sections below give extended flag details for these commands. The table above identifies the other command families.

---

## fab change (extended subcommand details)

See `_preamble.md` § Common fab Commands for the headline. Full subcommand table:

| Subcommand | Usage | Purpose |
|------------|-------|---------|
| `new` | `new --slug <slug> [--change-id <4char>] [--skill <name>] [--log-args <desc>]` | Create new change — `<slug>` must be 2-6 lowercase kebab-case words. `--skill` names the creating skill for the intake driver and command-log entry (default `fab-new`). |
| `rename` | `rename --folder <current-folder> --slug <new-slug>` | Rename slug (prefix immutable) — `<new-slug>` must be 2-6 lowercase kebab-case words |
| `resolve` | `resolve [<override>]` | Thin wrapper over `fab resolve --folder` — the same shared implementation, identical output and error strings |
| `switch` | `switch <name> \| --none` | Switch active change (writes `.fab-status.yaml` symlink) |
| `list` | `list [--archive] [--show-stats]` | List changes with stage info; `--show-stats` appends the `true_impact` net column |
| `archive` | `archive <change> [--description "..."] [--report]` | Move to `archive/`, delete the change's `.fab-dispatch/{id}/` dispatch state (transient comms, not history — not recreated on restore; best-effort), update index, mark backlog item done, clear pointer. `--description` is optional — defaults to the intake title (humanized-slug fallback). Re-archiving an already-archived change is a soft skip (exit 0) that still re-attempts the backlog mark (idempotent — recovers a previously-failed mark; silent, the plain soft-skip line is unchanged). |
| `restore` | `restore <change> [--switch] [--report]` | Move from `archive/`, remove index entry, optionally activate |
| `archive-list` | `archive-list` | List archived folder names |

`archive` and `restore` print structured YAML to stdout by default — the form scripts parse. The `archive` YAML adds a `backlog: {marked|already|not_found}` field alongside `action`, `name`, `move`, `index`, and `pointer`. **`--report`** prints a human-readable report in place of the YAML: an `Archive: {name}` / `Restore: {name}` header, then one `✓` (done) / `—` (nothing to do) / `✗` (failed) line per step — Moved, Index, Backlog (archive only), Pointer — and a closing `Archive complete.` / `Restore complete.` line that appears only when the command exits 0. The flag changes rendering only: the soft-skip line, every exit code, and stderr are identical in both forms. The report is display-only (`/fab-archive` prints it verbatim) — parse the YAML, never the report. **Exception**: on the soft-skip path (re-archiving an already-archived change), `archive` prints a plain `already archived: {change}` line instead of YAML or a report and exits 0 — callers reading stdout must handle this case (the `/fab-archive` skill treats it as a clean no-op). The soft skip covers both the half-completed case (archive destination already exists) and the genuinely-archived case (the change folder is gone from `fab/changes/` but matches an archive entry). **Partial failure**: when the archive move succeeds but the backlog mark fails (e.g., unreadable `fab/backlog.md`), `archive` prints its report — YAML, or the `--report` form without the closing line — (so the completed move is visible) AND exits non-zero with the backlog error on stderr — the folder is already archived at that point; re-running soft-skips. An `archive/index.md` write failure follows the same print-then-error pattern on both commands: the output reports `index: failed` (a `✗` Index line under `--report`) AND the command exits non-zero with the index error on stderr (for `archive` the move already succeeded; for `restore` the folder is already back in `fab/changes/`). `restore --switch` reports `pointer: {switched|failed}` — `failed` means the restore completed but activation could not create the `.fab-status.yaml` symlink (run `/fab-switch {name}` manually); `pointer: skipped` strictly means `--switch` was not requested.

---

## fab status (extended subcommand details)

Full subcommand table (headline in `_preamble` § Common fab Commands):

| Subcommand | Usage | Notes |
|------------|-------|-------|
| `finish` | `finish <change> <stage> [driver]` | Done + auto-activate next. Review auto-logs `passed` |
| `start` | `start <change> <stage> [driver] [from] [reason]` | pending/failed → active |
| `advance` | `advance <change> <stage> [driver]` | active → ready. Rejected (non-zero, no write) for `ship`/`review-pr` — `ready` is not in those stages' allowed states |
| `reset` | `reset <change> <stage> [driver] [from] [reason]` | done/ready/skipped → active (cascades downstream to pending; `stage_metrics` entries with a non-zero `iterations` keep that counter — only timing fields are cleared) |
| `skip` | `skip <change> <stage> [driver]` | {pending,active} → skipped (cascades pending→skipped downstream). Rejected (non-zero, no write) for `intake` — `skipped` is not allowed for intake |
| `fail` | `fail <change> <stage> [driver] [rework]` | active → failed (review/review-pr only). Auto-logs `failed` |
| `refresh` | `refresh [<change>]` | Recompute the artifact-derived fields — `change_type` + `confidence` (from `intake.md`) and `plan.generated`/`task_count`/`acceptance_count`/`acceptance_completed` (from `plan.md`) — from on-disk artifacts, under the status flock (single load-mutate-save). The change argument is optional: omitted, it resolves the active change via the `.fab-status.yaml` symlink (same resolution as bare `fab preflight`); with no active change the resolution errors non-zero. The pull-based successor to the removed `artifact-write` hook: heals a hook-bypassing edit (sed, direct write) or a non-Claude agent's artifact write. Respects `change_type_source: explicit` (keeps an explicitly-set type). A missing artifact is a safe no-op; exits non-zero only on a genuine failure (unresolvable change, unreadable `.status.yaml`). Self-healed automatically at `advance`/`finish`/`preflight`, so skills need not call it directly |
| `set-change-type` | `set-change-type <change> <type>` | Accepts `feat`, `fix`, `refactor`, `docs`, `test`, `ci`, and `chore`. Sets `change_type` AND marks `change_type_source: explicit`, so `fab status refresh` (and the self-healing transitions that run it) stops re-inferring/overwriting it — it only re-infers when the source is absent or `inferred` |
| `set-summary` / `get-summary` | `set-summary <change> <text>` / `get-summary <change> [--json]` | Per-change one-line log summary (`.status.yaml` `summary:` field — the FKF C-lite `log.md` source, §6.3). `set-summary` writes it (the conflict-free write path — each change touches only its own `.status.yaml`); `get-summary` prints it (empty line when absent — the generator then falls back to the change slug). `omitempty`: an empty summary round-trips to absent. No stage auto-populates it. `get-summary --json` → `{"summary":"…"}` (object-wrapped so fields can be added additively; empty summary → `{"summary":""}`) |
| `set-base-branch` / `get-base-branch` | `set-base-branch <change> <branch>` / `get-base-branch <change> [--json]` | Per-change base branch (`.status.yaml` `base_branch:` field — a plain branch name such as `main` or a stacked parent, never a remote-tracking ref). `set-base-branch` writes it under the status flock; a non-empty branch is required and remote existence is NOT validated (a dependency branch may not be pushed yet). `get-base-branch` prints it (empty line when absent — callers then fall back to the resolved default branch). `omitempty`: an empty base round-trips to absent. No stage auto-populates it — the branch-creation skills (`/git-branch` Step 4, `/fab-new` Step 11) write it at branch creation, and HexoKit's `stacked-prs` mode writes the dependency branch. `get-base-branch --json` → `{"base_branch":"…"}` (object-wrapped; absent → `{"base_branch":""}`) |
| `set-acceptance` | `set-acceptance <change> <field> <value>` | Updates `plan:` block. Valid fields: `generated` (bool), `task_count`, `acceptance_count`, `acceptance_completed` (int) |
| `set-checklist` | `set-checklist [args...]` | **Removed** — exits 1 with `"set-checklist" is now "set-acceptance" — run fab status set-acceptance instead.` Use `set-acceptance` |
| `set-confidence` | `set-confidence <change> <counts...> <score> [--indicative]` | Basic confidence block. `--indicative` is an accepted-but-ignored no-op |
| `set-confidence-fuzzy` | `set-confidence-fuzzy <change> <counts...> <score> <dims...> [--indicative]` | With SRAD dimensions. `--indicative` is a deprecated no-op (see above) |
| `add-issue` / `get-issues` | `<change> <id>` / `<change> [--json]` | Issue ID array — idempotent / one per line. `get-issues --json` → `["DEV-988"]` (empty → `[]`, never `null`) |
| `add-pr` / `get-prs` | `<change> <url>` / `<change> [--json]` | PR URL array — idempotent / one per line. `get-prs --json` → `["https://…/pull/42"]` (empty → `[]`, never `null`) |
| `progress-line` | `progress-line <change>` | Single-line visual progress. *(No `--json` — visual decoration, not programmatic data.)* |
| `current-stage` | `current-stage <change> [--json]` | Detect active stage. `--json` → `{"stage":"apply"}` |
| `all-stages` | `all-stages [--json]` | List all stage IDs in order (no `<change>` argument). `--json` → `["intake","apply","review","hydrate","ship","review-pr"]` |
| `progress-map` | `progress-map <change> [--json]` | Extract `stage:state` pairs, one per line. `--json` → `[{"stage":"intake","state":"done"},…]` (an ordered array — a Go map would alphabetize and lose stage order) |
| `display-stage` | `display-stage <change> [--json]` | Display stage as `stage:state`. `--json` → `{"stage":"apply","state":"active"}` |
| `plan` | `plan <change> [--json]` | Extract `plan:` fields — `generated`, `task_count`, `acceptance_count`, `acceptance_completed` (one `key:value` per line). `--json` → `{"generated":true,"task_count":12,"acceptance_count":10,"acceptance_completed":3}` (same live-acceptance read path as the text output) |
| `confidence` | `confidence <change> [--json]` | Extract `confidence:` fields — `certain`, `confident`, `tentative`, `unresolved`, `score` (one `key:value` per line). `--json` → `{"certain":2,"confident":3,"tentative":1,"unresolved":0,"score":4.2}` |
| `validate-status-file` | `validate-status-file <change>` | Validate `.status.yaml` against the schema; non-zero exit on violation. *(No `--json` — its contract is the exit code; it emits no data.)* |

**`--json` on the read-only query surface**: the ten read-only query subcommands above (`confidence`, `plan`, `progress-map`, `get-issues`, `get-prs`, `get-summary`, `get-base-branch`, `current-stage`, `display-stage`, `all-stages`) accept a `--json` flag (`Output as JSON`) emitting a stable object/array schema, following the `fab dispatch status --json` precedent (indented `json.NewEncoder`, snake_case keys matching the `.status.yaml` fields). Keys evolve additively (new fields optional) — there is no `schema_version` field. The default (no-flag) text output is byte-identical to before. The two non-data query subcommands are deliberately excluded: `progress-line` (visual decoration) and `validate-status-file` (exit-code contract only).

**Target-state validation**: every event command validates the resolved target state against the stage's allowed states — a schema-forbidden combination (e.g., `advance ship`, `advance review-pr`, `skip intake`) exits non-zero with `Cannot {event} stage '{stage}' — target state '{state}' is not allowed for this stage` and writes nothing, instead of bricking `fab preflight` with a permanently invalid `.status.yaml`.

**Side effects of `finish`**: `intake→apply`, `apply→review`, `review→hydrate` (+auto-log `passed`), `hydrate→ship`. `ship` is the terminal stage — `finish ship` auto-activates nothing; `review-pr` stays `pending` and is entered only via an explicit `start` (the manual `/git-pr-review` path). Never call `start` after `finish`. Legacy `tasks` event invocations exit 1 with `"tasks" stage was removed — run "fab status <event> <change> apply" instead. plan.md is now generated at apply entry.` Legacy `spec` event invocations exit 1 with `"spec" stage was removed — spec.md is now generated at apply entry. Use "apply".`

**Auto-logs**: `finish review|review-pr`→`passed`; `fail review|review-pr`→`failed`; every `active` transition is best-effort logged. Skills do NOT manually call `fab log review` or `fab log transition`.

### stage_hooks (project-config pre/post stage commands)

`fab status start` and `fab status finish` honor an optional `stage_hooks` map in `fab/project/config.yaml` (not seeded by the scaffold — add the key by hand). This is a pipeline-transition mechanism, unrelated to Claude Code settings hooks (the `fab hook` command family was removed in 2.14.0):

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

See `_preamble.md` § Common fab Commands. Modes:

| Mode | Usage | Behavior |
|------|-------|----------|
| Normal | `fab score <change>` | Parse `intake.md` (the sole scoring source; `--stage` defaults to `intake`), compute, write `.status.yaml`. No `indicative` key is written. Exits non-zero (error on stderr) when `.status.yaml` fails to load, the confidence write-back or `.history.jsonl` confidence-log append fails, or `intake.md` cannot be read — no silent partial success; the YAML report appears on stdout only when scoring *and* persistence succeed |
| Gate | `fab score --check-gate [--stage intake] <change>` | Read-only threshold compare; non-zero below the flat 3.0 intake gate (the single gate — `--stage` defaults to `intake`, so the flag is optional). An `intake.md` read failure also exits non-zero (distinguishable on stderr from a gate fail) rather than gating on a partial Assumptions table |

### Schema (in `.status.yaml`)

```yaml
confidence:
  certain: 12      # count of Certain-graded SRAD decisions (grade DERIVED from composite)
  confident: 3     # count of Confident-graded decisions
  tentative: 2     # count of Tentative-graded decisions
  unresolved: 0    # count of Unresolved-graded decisions
  score: 2.1       # derived score (see formula below), computed from intake.md
```

> The grade counts are **derived** from each row's composite (the 80/50/20 bands), not read from the hand-written Grade column, and are informational — only `score` gates the pipeline.

> `confidence.indicative` is not written. An `indicative: true` key on disk is tolerated on read and dropped on the next save.

### Formula

Demerit model — the score starts at a perfect 5.0 and each decision subtracts a **penalty** keyed on its composite. Strong decisions cost nothing; weak ones cost, and the cost cannot be refunded by surrounding strong rows (so a single risky decision stays visible, never averaged away):

```
for each Assumptions row with parseable dimensions:
  composite = 0.20 * S + 0.30 * R + 0.30 * A + 0.20 * D            # 0–100; R and A up-weighted

  penalty(c) =  0                            if c >= 80            # Certain  → free
                (80 - c) / 30 * 0.50         if 50 <= c < 80       # Confident → ≤ 0.5
                0.50 + (50 - c)/50 * 2.50    if c < 50             # Tentative / Unresolved

score = clamp(5.0 - Σ penalty(composite), 0.0, 5.0)               # sum over parseable rows
```

There are **no hard-fail short-circuits** — no `Unresolved → 0.0` and no `R<25 ∧ A<25` Critical Rule. Blocking is emergent from the curve: a `composite < 20` row penalizes ≥ 2.0, which alone drops a change to the 3.0 gate or below. Reversibility is carried by its 0.30 weight in the composite (low-R decisions land in a worse band and are penalized harder), not by a separate rule. There is **no coverage factor and no minimum-decision requirement** — a thin-but-strong intake (two well-resolved decisions) genuinely scores 5.0; quality is measured per decision, so row count is not a proxy for it. The grade (Certain/Confident/Tentative/Unresolved) is **derived from the composite** (bands 80/50/20) and is indicative only — never read by the formula. Range: 0.0 to 5.0. `expected_min` is documentation-only and not part of the score path.

### Template

The `status.yaml` template (in the kit cache at `$(fab kit-path)/templates/status.yaml`) includes the confidence block initialized to zero counts and score 0.0. `/fab-new` and `/fab-draft` write the intake score after intake generation (both via the shared `_intake` Step 7); `/fab-clarify` re-writes it after resolving intake assumptions.

---

## fab preflight (extended)

`fab preflight [<change-name>]` — validates config.yaml, constitution.md, active change resolution, `.status.yaml` existence. Outputs YAML with `id`, `name`, `change_dir`, `stage`, `display_stage`, `display_state`, `progress`, `plan`, `confidence`. Non-zero exit on failure (error on stderr). Validation plus a **best-effort state refresh**: preflight is the **orient seam**, so before reading it runs the artifact-derived recompute under the status flock and persists `change_type`/`confidence`/plan counts when they are dirty. Every refresh failure is swallowed — preflight must still orient when the recompute cannot run. It moves **no stage pointers** and performs no transitions.

---

## fab log (extended)

Append-only JSON logging to `.history.jsonl`.

```
fab log command <cmd> [change] [args]
fab log confidence <change> <score> <delta> <trigger>
fab log review <change> <result> [rework]
fab log transition <change> <stage> <action> [from] [reason] [driver]
fab log dispatch <change> <stage> start [--rung native] [--kind <fresh|continuation>] [--cli <cli>] [--model <model>] [--effort <effort>]
fab log dispatch <change> <stage> end [--rung native] --state <done|failed>
```

`command` is pure telemetry and **always exits 0** (given valid usage — cobra arg-count errors are usage errors that exit `2` before RunE) — it owns its best-effort contract. On any internal failure (no fab root, an explicit `[change]` that doesn't resolve, unwritable `.history.jsonl`) it prints a one-line `Warning: fab log command: …` to stderr and still exits 0, so call sites need no `2>/dev/null || true` guard and a telemetry hiccup can never become a pipeline failure mode. When `[change]` is omitted, the active change resolves from `.fab-status.yaml` (silent no-op if absent/dangling). `review`/`confidence`/`transition` keep fail-loud non-zero exits (they are auto-logged by `fab status`/`fab score` — skills never call them directly).

`dispatch` records native worker runs. The rung defaults to `native` and the start kind defaults to `fresh`. The end targets the stage's latest native start. A repeat end leaves earlier starts open. End calls ignore `--kind`, `--cli`, `--model`, and `--effort` and copy those values from the matched start.

Both events carry `event: dispatch`, an RFC3339 UTC `ts`, `stage`, `action` (`start` or `end`), `rung`, `kind`, and `run` (an 8-character lowercase hex token). Empty `cli`, `model`, and `effort` fields are omitted. The end keeps the start's token and adds `state` and `duration_s` (elapsed whole seconds, clamped at zero).

`dispatch` always exits 0 with valid Cobra usage. An unknown stage, action, or start kind, a rung other than `native`, a missing or invalid end state, an end with no matching open start, or an internal failure produces one `Warning: fab log dispatch: …` line on stderr and appends nothing. Cobra usage errors exit 2.

**Common callers** — skills log invocations per `_preamble.md` § Context Loading. `finish` and `fail` log review outcomes, `score` logs confidence, and `change new` / `change rename` log change activity. Pipeline skills call `fab log dispatch` only on the native arm per `_dispatch.md` § Worker Run History.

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

### fab batch

`fab batch <new|switch|archive> [flags] [targets...]` operates on multiple targets. Launching worktrees with `new` or `switch` requires `$TMUX`, then `wt`. Their list paths need neither.

Use `fab batch archive --quiet --yes` to archive all eligible changes non-interactively. `--quiet` suppresses progress and preserves the summary footer and stderr.

- An empty archivable set exits 0 before the prompt or TTY check.
- With a nonempty set, archive-all prompts on a TTY with a default of No. If archive-all would prompt on non-TTY stdin, it refuses and asks callers to pass `--yes`. `--dry-run` lists the set without prompting. The `--dry-run` and `--yes` flags are mutually exclusive.
- Explicitly named targets skip the prompt and TTY check. If none resolves to an active or archived change, the command exits 1.

See `fab batch <sub> --help` for flags.

---

## Common Error Messages

All strings below match `internal/resolve/resolve.go` verbatim (placeholders shown as `{arg}`):

| Error | Cause | Fix |
|-------|-------|-----|
| `No change matches "{arg}".` | An override was given but matches no folder in `fab/changes/` (exact match tried first, then substring — both case-insensitive) | Check `fab change list` |
| `Multiple changes match "{arg}": {list}.` | Ambiguous substring matched multiple folders | Use a more specific identifier (4-char ID or full folder name) |
| `No active changes found.` | An override was given but `fab/changes/` contains no change folders at all | Run `/fab-new` or `/fab-draft` |
| `No active change. Run /fab-new <description> to start one, or /fab-switch to activate an existing one.` | No override, `.fab-status.yaml` symlink absent **or dangling** (its target `.status.yaml` no longer exists — e.g. change archived/deleted underneath), and zero candidate changes (a single candidate would auto-resolve) | Follow the message — `/fab-new` or `/fab-switch` |
| `No active change (multiple changes exist — use /fab-switch).` | No override, symlink absent **or dangling**, and multiple changes exist (no single-change guess possible) | Run `/fab-switch` |
| `fab/changes/ not found.` | The `fab/changes/` directory is missing | Run `fab init` or check the CWD is the repo root |

> **Typed resolution errors**: the `No change matches` / `No active change` messages are classified `ErrNotFound`, and the `Multiple changes match` / `multiple changes exist` messages are classified `ErrAmbiguous` (the surfaced text is unchanged). Internal callers branch on these with `errors.Is` — e.g. archive soft-skip treats only `ErrNotFound` as "maybe already archived" (idempotent skip) and surfaces `ErrAmbiguous` as a real error instead of conflating the two.
