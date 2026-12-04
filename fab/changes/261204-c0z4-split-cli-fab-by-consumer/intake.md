# Intake: Split `_cli-fab.md` by consumer

**Change**: 261204-c0z4-split-cli-fab-by-consumer
**Created**: 2026-12-04

## Origin

> Execute step L3 (Split `_cli-fab.md` by consumer (constitution amendment, approved 2026-12-03)) of the plan at fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole plan first (Decisions and Rules bind you), then implement only the L3 Brief.
>
> After /fab-new creates the change, run `fab status set-base-branch <new-change> 261204-1tz5-dispatch-helper-extraction`.

One-shot `/fab-new` run against step **L3** of the skill-optimization plan (`fab/plans/sahil/26-12-03-skill-optimization.md`). The plan's **Decisions** table and **Rules for the operator** bind this change. The L3 Brief, verbatim:

> **Amendment approved by the user (2026-12-03).** The constitution's Additional Constraints name `_cli-fab.md` (core) and `_cli-fab-pane.md` as the owners of command signatures. Amend that constraint in this change to name the new files (minor version bump; dated HTML comment like the existing ones).
>
> - Proposed split: `_cli-fab.md` core (~18 KB: calling convention, exit codes, `<change>`, change, status, score, preflight, log, resolve, error messages) · `_cli-fab-docs.md` (~3 KB, docs-index) · `_cli-fab-pr.md` (~3 KB, pr-meta, pr-sync, impact) · `_cli-fab-lifecycle.md` (~8 KB, workspace commands, config, doctor, migrations-status, setup, kit-path). `batch`, `shell-init`, `skill`, `help-dump`, `fab-help` become one line each with "see `--help`" (no skill runs them).
> - Keep the "router dispatching workspace commands (…)" sentence (`_cli-fab.md:44`) intact: Go tests parse it (`src/go/fab-kit/cmd/fab/clifab_doc_test.go`, `src/go/fab/cmd/fab/lifecycle_collision_test.go`). `config_retired_test.go` fails if "fab agent" appears anywhere in `src/kit/skills`.
> - Retarget every "see `_cli-fab` § X" pointer (git-pr, git-pr-review, `_pipeline`, docs-*, `_preamble`). Fix the header claim "Loaded selectively via a skill's `helpers: [_cli-fab]`" (no skill does that).
> - Update `fab/project/code-quality.md` and `fab/project/code-review.md` restatements of the ownership rule.

The change is stacked on L1 (`261204-1tz5-dispatch-helper-extraction`, already on this branch's history): the operator asked that the base branch be recorded as `261204-1tz5-dispatch-helper-extraction`. L2 (`_generation.md` split) is declared parallel-safe with L3 — they touch different files.

Binding plan decisions that apply here: **Owner-or-pointer holds** (every moved rule keeps exactly one owner; everything else points at it), **Deployed content cites no fab-kit-only path** (Constitution V), **Load-structure first, prose second** (L3 moves text; the prose sweep of the CLI references is S2's, which depends on this step). Rule 5: edit `src/kit/skills/` only, and sweep the memory files and aggregate specs up front. Rule 6: prose-only steps must not change behaviour; a sentence of uncertain load-bearing status is kept and noted in the PR body.

## Why

`_cli-fab.md` is ~99 KB (99,419 bytes at this branch's HEAD) and is read **whole** whenever an agent follows a "see `_cli-fab` § X" pointer, to use 2–6 KB of it. Its consumers are disjoint by command family:

- the **docs skills** (`docs-hydrate-memory`, `docs-hydrate-specs`, `docs-reorg-memory`, `docs-reorg-specs`, `docs-distill-memory`, `fab-continue` hydrate) only need `fab docs-index` (~7.8 KB section);
- the **PR path** (`git-pr`, `_pipeline.md` § PR Boundary Procedure, `fab-adopt`) only needs `fab pr-meta` / `fab pr-sync` (~6.4 KB, plus `fab impact` ~2.8 KB which feeds the Meta block);
- **`/fab-setup`** alone uses `fab config` (26 KB), `fab doctor`, `fab migrations-status`, `fab setup` and the workspace-command exit semantics;
- the **pipeline core** (`_preamble`, `_review`, `fab-new`, `git-branch`, `git-pr`, `git-pr-review`, `fab-adopt`) needs change/status/score/preflight/log/resolve and the resolve error strings.

Today a docs skill following one docs-index pointer pays for the 26 KB config essay and the 6 KB batch section it never uses. Splitting by consumer means each pointer loads only its family. This is a load-structure step (plan Decision "Load-structure first, prose second"): it moves text, it does not rewrite it. The later S2 sweep then trims each file to the caller-facing contract (targets: `_cli-fab` total ~38 KB).

The constitution names the CLI reference files that a Go CLI change must update; without amending it, the new family files would have no constitutional standing and the `code-quality.md` / `code-review.md` rule restatements would point at a stale owner set. The user approved the amendment on 2026-12-03.

Rejected alternatives (from the plan and the existing memory Design Decision "The CLI Reference Is Split by Command Family"): section-addressable reads inside one big `_cli-fab.md` (the helper model is file-based; a § pointer still loads the whole file); keeping the split at two files (the 2026-09 decision deferred a finer split "until pipeline skills ever declare a family helper" — the measured cost of whole-file reads via pointers now justifies it independent of declarations).

## What Changes

### 1. New file layout under `src/kit/skills/`

All moved text moves **verbatim** (S2 does the prose sweep). Only headers, the Contents lists, cross-file pointers and the five one-liner commands change. Section → file map:

| Current `_cli-fab.md` section (bytes) | Destination |
|---|---|
| `## Calling Convention` intro paragraph (router sentence — **verbatim, Go-parsed**), `fab -h`/`--version` paragraph | `_cli-fab.md` (core) |
| `### Exit-Code Convention (fab-go commands)` | `_cli-fab.md` (core) |
| `### Workspace Command Exit Semantics` (table + `--shim`/`--project`/`--skip-brew-update` bullets + auto-download paragraph) | `_cli-fab-lifecycle.md` |
| `### upgrade-repo Version Resolution` | `_cli-fab-lifecycle.md` |
| `### <change> Argument`, `### Commands covered in _preamble Common fab Commands` | `_cli-fab.md` (core) |
| `## fab change` (3,950), `## fab status` incl. `### stage_hooks` (10,070), `## fab score` (3,673), `## fab preflight` (720), `## fab log` (1,245), `## fab resolve` (3,385) | `_cli-fab.md` (core) |
| `## fab config` (26,220) | `_cli-fab-lifecycle.md` |
| `## fab doctor` (807), `## fab migrations-status` (2,028), `## fab kit-path` (784), `## fab setup` (3,802) | `_cli-fab-lifecycle.md` |
| `## fab impact` (2,757), `## fab pr-meta` (4,490), `## fab pr-sync` (1,889) | `_cli-fab-pr.md` |
| `## fab docs-index` (7,848) | `_cli-fab-docs.md` |
| `## fab shell-init`, `## fab skill`, `## fab fab-help`, `## fab help-dump` | one line each in core, "see `fab <cmd> --help`" |
| `## fab batch` (6,132) | short entry in core (see §3) |
| `## Common Error Messages` (resolve errors) | `_cli-fab.md` (core) |

Each new file gets the same frontmatter shape as `_cli-fab.md` / `_cli-fab-pane.md`:

```yaml
---
name: _cli-fab-docs          # / _cli-fab-pr / _cli-fab-lifecycle
description: "Fab CLI reference — `fab docs-index` …"
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
```

plus an H1, a one-line scope header (which family it owns, who reaches it — by pointer), and a `## Contents` list (structural-health convention: TOC on files over 100 lines).

**Size note.** The plan's per-file sizes (core ~18 KB, lifecycle ~8 KB) are post-S2 targets; the lifecycle file is ~42 KB after a verbatim move because `fab config` alone is 26 KB. Config still belongs in lifecycle: its only skill consumer is `/fab-setup`, the same consumer as doctor/migrations-status/setup. Report measured bytes for every file in the PR body.

### 2. Core `_cli-fab.md` header and routing

- Replace the header claim `> Loaded selectively via a skill's helpers: [_cli-fab] frontmatter. …` (false — no skill declares it) with an accurate statement: the file is reached by `§` pointers from skills; `_preamble.md` § Common fab Commands carries the headline.
- Replace the existing family-routing paragraph (currently names only `_cli-fab-pane.md`) with a short routing table naming every family file: `_cli-fab-lifecycle.md` (workspace commands `init`/`upgrade-repo`/`sync`/`update`, `fab config`, `fab doctor`, `fab migrations-status`, `fab setup`, `fab kit-path`), `_cli-fab-pr.md` (`fab impact`, `fab pr-meta`, `fab pr-sync`), `_cli-fab-docs.md` (`fab docs-index`), `_cli-fab-pane.md` (`fab pane`, `fab dispatch`, incl. `fab dispatch resolve`). Keep the existing sentence that agents themselves are gig's.
- The `## Calling Convention` intro paragraph that starts "`fab <command> <subcommand> [args...]`. `fab` is a router dispatching workspace commands (`init`, `upgrade-repo`, `sync`, `update`, `doctor`, `migrations-status`) to `fab-kit` …" stays **byte-identical** in `_cli-fab.md`: `clifab_doc_test.go` and `lifecycle_collision_test.go` parse that router allowlist out of `src/kit/skills/_cli-fab.md`. After moving the Workspace Command Exit Semantics subsection, add a one-line pointer in core's Calling Convention: "Workspace-command exit semantics and `upgrade-repo` version resolution: `_cli-fab-lifecycle.md`."
- The Exit-Code Convention stays in core; its mentions of the pane family and `fab docs-index --check` exit `2` stay as-is (they are the exit-code convention's own coexistence rule).
- Never write the string `fab agent` anywhere in `src/kit/skills` (`config_retired_test.go`).

### 3. Commands no skill runs

In core, a `## Other commands` section (name to be chosen at apply) replaces the five full sections:

```markdown
| Command | One line |
|---|---|
| `fab shell-init <bash\|zsh\|fish>` | Emits the shell-completion script; human setup only. See `fab shell-init --help`. |
| `fab skill [topics]` | Prints fab's static agent skill bundle (shll `skill` standard); unrelated to the kit's `/fab-*` skills. See `fab skill --help`. |
| `fab fab-help` | Renders the grouped skill/command overview that `/fab-help` shows. See `fab fab-help --help`. |
| `fab help-dump` | Hidden; emits the shll.ai command-reference JSON (`schema_version: 1`). See `fab help-dump --help`. |
```

`fab batch` gets a **short entry, not one line**: a source-built `fab batch … --help` (checked at intake) does not carry the refusals, and the plan's S2 Brief says "batch: keep the agent form and refusals". The entry keeps: the call form `fab batch <new|switch|archive>`; the agent invocation `fab batch archive --quiet --yes`; the refusals (launch path requires `$TMUX` then `wt`; non-TTY stdin without `--yes` refuses; `--dry-run` and `--yes` are mutually exclusive; empty archivable set is a benign exit-0 no-op); "see `fab batch <sub> --help`" for flags. Flag this reconciliation in the PR body (Rule 6).

Exact wording of the one-liners is decided at apply; each must stay true against the source-built `--help`.

### 4. Retarget every `_cli-fab` § pointer in `src/kit/`

Pointers into sections that **move** (verified by grep at intake):

| File | Current target | New target |
|---|---|---|
| `docs-distill-memory.md` (9 sites incl. "version-skew fallback" mentions at :299) | `_cli-fab` § fab docs-index | `_cli-fab-docs.md` § fab docs-index |
| `docs-hydrate-memory.md` (3) | same | same |
| `docs-hydrate-specs.md` (1) | same | same |
| `docs-reorg-memory.md` (5 incl. :309 "version-skew fallback") | same | same |
| `docs-reorg-specs.md` (2) | same | same |
| `fab-continue.md` (2) | same | same |
| `git-pr.md` (pr-meta, pr-sync) | `_cli-fab.md` § fab pr-meta / § fab pr-sync | `_cli-fab-pr.md` § … |
| `_pipeline.md` (pr-sync) | `_cli-fab.md` § fab pr-sync | `_cli-fab-pr.md` § fab pr-sync |

Pointers into sections that **stay** in core need no retarget but must be re-verified: `_preamble.md` (§ fab resolve, § fab score, § fab status `set-change-type`), `_review.md`, `fab-adopt.md`, `fab-new.md`, `git-branch.md` (§ fab resolve), `git-pr.md` (§ fab resolve, § fab change), `git-pr-review.md` (§ fab change), `internal-skill-optimize.md` (§ fab score).

Also:

- `_preamble.md` § Common fab Commands: "See `_cli-fab` for the full reference (argument formats, every subcommand, flag details)" → name core plus the family files (one clause); "Key behaviors to remember without loading `_cli-fab`" stays.
- `_preamble.md` § Skill Helper Declaration allow-list: add `_cli-fab-lifecycle`, `_cli-fab-pr`, `_cli-fab-docs` (the list is closed; the existing `_cli-*` entries are allowed though undeclared, and the new family files are the same kind).
- `fab-incognito.md` lazy-load catalogue: "the four CLI reference partials `_cli-fab`, `_cli-fab-pane`, `_cli-agents`, `_cli-external`" → seven, listing the new three.
- `internal-skill-optimize.md:29` example "a 700+ line `_cli-fab.md`" — no longer true after the split; replace with a neutral example (e.g. "a 700+ line CLI reference partial").
- Sweep `_cli-fab-pane.md`, `_cli-agents.md`, `_cli-external.md`, `_dispatch.md`, `fab-setup.md`, `src/kit/templates/` for any `_cli-fab` § pointer into a moved section (none found at intake; re-grep at apply).
- Intra-file pointers inside moved text (e.g. the workspace table's "see the `sync` row and the `fab migrations-status` section"; pr-sync's "Consumers: `_pipeline.md` § PR Boundary Procedure") must still resolve after the move — re-check each § reference in the moved sections.

### 5. Constitution amendment (`fab/project/constitution.md`)

Additional Constraints bullet, current:

> Changes to the `fab` CLI (Go binary) MUST include corresponding test updates and MUST update the CLI reference partial that owns the command's family — `src/kit/skills/_cli-fab.md` (core) and `_cli-fab-pane.md` (`fab pane`, `fab dispatch`) — with any new or changed command signatures

New (wording finalized at apply, family lists must match the routing table in §2):

> … MUST update the CLI reference partial that owns the command's family — `src/kit/skills/_cli-fab.md` (core: `change`, `status`, `score`, `preflight`, `log`, `resolve`, and commands no skill runs), `_cli-fab-lifecycle.md` (workspace commands, `fab config`, `doctor`, `migrations-status`, `setup`, `kit-path`), `_cli-fab-pr.md` (`fab impact`, `fab pr-meta`, `fab pr-sync`), `_cli-fab-docs.md` (`fab docs-index`), and `_cli-fab-pane.md` (`fab pane`, `fab dispatch`) — with any new or changed command signatures

- Version: **1.8.0 → 1.9.0** (minor, per the approved Brief); **Last Amended: 2026-12-04**.
- Append a dated HTML comment in the existing style, e.g. `<!-- 2026-12-04 (261204-c0z4): Split the CLI reference by consumer … user-approved 2026-12-03 … minor version bump 1.8.0 → 1.9.0. -->`, stating the bump follows the user's approval in the plan (the si4k/8ixj precedent treated the two-file naming as wording-only; this amendment is bumped as the user directed).
- Principle V's example citation (`_cli-fab-pane.md` § fab dispatch) is unaffected.

### 6. Rule restatements in `fab/project/`

- `fab/project/code-quality.md` § Anti-Patterns (project-specific) bullet "Changing a CLI command without updating the CLI reference + tests" — same owner list as the constitution.
- `fab/project/code-review.md` § Project-Specific Review Rules "CLI ⇒ docs + tests" — same owner list.

### 7. Go

No Go source change. Run the Go tests that read kit skills to prove nothing broke: `go test ./cmd/fab/ -run 'Lifecycle|Collision|Retired|Doc'` in both `src/go/fab` and `src/go/fab-kit` (and the Constitution V deployed-content guard in `src/go/fab-kit/cmd/fab/`). Comments in `src/go/fab-kit/internal/lifecycle.go:18`, `src/go/fab-kit/cmd/fab/main_test.go:13` and `src/go/fab/cmd/fab/lifecycle_collision_test.go` name "the `_cli-fab.md` router line" — still true; leave them.

### Non-goals

- Rewording, trimming or de-narrating moved text (S2), including the `internal/…` path citations inside moved sections.
- Adding any `helpers:` declaration to a skill (consumers keep reaching CLI references by pointer).
- Touching `_cli-fab-pane.md`, `_cli-agents.md`, `_cli-external.md` content beyond pointer retargets.
- Editing `.agents/skills/` or `.claude/skills/` (deployed copies).

## Affected Memory

- `distribution/kit-architecture`: (modify) rewrite the Design Decision "The CLI Reference Is Split by Command Family" to present truth — split by consumer into five files, with the plan's whole-file-read cost as **Why** and the two-file layout moved to **Rejected**; update the source-tree listing (line ~25), the Underscore File Ecosystem table (add three rows, fix `_cli-fab.md`'s "Selective (via `helpers: [_cli-fab]`)" load-strategy claim), the "Skill Invocation Convention (`_cli-fab.md`)" subsection, and the `§ fab docs-index` / `§ fab skill` pointers (~301, ~304)
- `_shared/context-loading`: (modify) helper allow-list grows by `_cli-fab-lifecycle`, `_cli-fab-pr`, `_cli-fab-docs`
- `_shared/configuration`: (modify) only if a `_cli-fab.md` § fab config pointer exists — retarget to `_cli-fab-lifecycle.md` (the `§ stage_hooks` pointer stays core)
- `memory-docs/docs-index`: (modify) retarget `_cli-fab.md` § fab docs-index → `_cli-fab-docs.md` (lines ~11, ~74, ~185)
- `memory-docs/templates`: (modify) retarget docs-index pointers (~138, ~167)
- `memory-docs/distill`: (modify) retarget docs-index pointers (~29, ~38, ~100, ~104)
- `pipeline/schemas`: (modify) retarget docs-index pointers (~208, ~225, ~236, ~248) and the "full CLI reference" sentence (~81) to name the family files
- `pipeline/change-lifecycle`: (modify) retarget docs-index pointer (~144)
- `pipeline/execution-skills`: (modify) retarget any `_cli-fab.md` § pr-meta / pr-sync pointer (re-grep at apply)
- `distribution/distribution`: (modify) `_cli-fab.md` § fab skill (~422) — now a one-liner in core; reword the pointer accordingly

## Impact

- **Skill files (`src/kit/skills/`)**: `_cli-fab.md` (shrinks from ~99 KB to ~30 KB pre-S2), new `_cli-fab-lifecycle.md`, `_cli-fab-pr.md`, `_cli-fab-docs.md`; pointer edits in `_preamble.md`, `_pipeline.md`, `git-pr.md`, `fab-continue.md`, the five `docs-*` skills, `fab-incognito.md`, `internal-skill-optimize.md`.
- **Project files**: `fab/project/constitution.md` (amendment + version), `code-quality.md`, `code-review.md`.
- **Specs (aggregate sweep, Rule 5)**: `docs/specs/skills.md` (allow-list "Allowed values (10)" → 13 at ~24 and ~222; pure-reference partial list at ~62; docs-index pointers at ~1164, ~1279), `docs/specs/config.md` (~346 § fab config → lifecycle), `docs/specs/templates.md` (~397 docs-index pointer), `docs/specs/architecture.md` and `docs/specs/glossary.md` (check for `_cli-fab` file-list claims; `architecture.md:270` § stage_hooks stays core). `docs/specs/srad-scoring-rationale-v1-to-v2.md` is a historical rationale doc — leave.
- **Deploy**: `fab sync` deploys every `src/kit/skills/*.md`; no Go enumeration of partials exists (checked), so the new files deploy automatically.
- **Go tests**: unchanged; they must still pass (router line stays in `_cli-fab.md`).
- **Downstream**: S2 (prose sweep of CLI references) depends on this step and will operate on the new file set.

## Open Questions

- None blocking. Exact section title for the one-liner block and final constitution wording are apply-time choices bounded by §3 and §5.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Four files: `_cli-fab.md` core, `_cli-fab-docs.md`, `_cli-fab-pr.md`, `_cli-fab-lifecycle.md`, with the plan's family assignment | L3 Brief names the split; user-approved plan | S:95 R:75 A:90 D:90 |
| 2 | Certain | Router sentence stays byte-identical in `_cli-fab.md`; no "fab agent" string introduced | Go tests parse it from that exact path (`clifab_doc_test.go`, `lifecycle_collision_test.go`, `config_retired_test.go`) | S:95 R:90 A:95 D:95 |
| 3 | Certain | Constitution amended with minor bump 1.8.0 → 1.9.0, Last Amended 2026-12-04, dated HTML comment | Brief says "minor version bump; dated HTML comment"; user approved 2026-12-03 even though si4k/8ixj precedent treated file-naming as wording-only | S:90 R:85 A:85 D:85 |
| 4 | Certain | Moved text moves verbatim; trimming is S2's | Plan Decision "Load-structure first, prose second"; Rule 6; S2 depends on L3 | S:90 R:85 A:90 D:85 |
| 5 | Confident | `fab config` goes to `_cli-fab-lifecycle.md` although that makes it ~42 KB, not ~8 KB | Plan lists config under lifecycle; its only skill consumer is `/fab-setup`, same as doctor/migrations-status/setup; ~8 KB reads as a post-S2 target | S:70 R:80 A:75 D:65 |
| 6 | Confident | Workspace Command Exit Semantics and `upgrade-repo` Version Resolution move to lifecycle; Exit-Code Convention, `<change>`, router paragraph stay core | Brief lists "workspace commands" under lifecycle and "calling convention, exit codes, `<change>`" under core | S:75 R:85 A:80 D:70 |
| 7 | Confident | `fab batch` keeps a short entry (agent form `archive --quiet --yes` + refusals) instead of one line | L3 says one line; S2 says "batch: keep the agent form and refusals"; source-built `--help` lacks the refusals, so one line would lose contract (Rule 6). Flag in PR | S:60 R:85 A:65 D:55 |
| 8 | Confident | Add `_cli-fab-lifecycle`, `_cli-fab-pr`, `_cli-fab-docs` to the closed `helpers:` allow-list without declaring them anywhere | Existing `_cli-*` partials are allow-listed though undeclared; keeps the allow-list the complete partial catalogue | S:60 R:90 A:75 D:70 |
| 9 | Certain | Consumers keep reaching the family files by § pointer; no skill gains a `helpers:` declaration | Brief only asks to retarget pointers; declaring would add unconditional loads | S:70 R:90 A:80 D:75 |
| 10 | Certain | `shell-init`, `skill`, `fab-help`, `help-dump` become one table row each in core pointing at `--help` | Brief: "one line each with 'see `--help`' (no skill runs them)"; grep confirms no skill invokes them | S:85 R:90 A:85 D:75 |
| 11 | Certain | No Go change; Go comments naming "the `_cli-fab.md` router line" stay | Router line stays in `_cli-fab.md`, so the comments remain true | S:80 R:90 A:90 D:85 |
| 12 | Certain | Base branch recorded as `261204-1tz5-dispatch-helper-extraction` | Operator instruction; this change stacks on L1 | S:95 R:90 A:95 D:95 |

12 assumptions (8 certain, 4 confident, 0 tentative, 0 unresolved).
