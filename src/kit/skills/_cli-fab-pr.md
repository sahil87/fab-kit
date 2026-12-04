---
name: _cli-fab-pr
description: "Fab CLI reference for `fab impact`, `fab pr-meta`, and `fab pr-sync`."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Fab CLI Reference — pull requests

> The PR workflow reaches this file by section pointer for impact calculation and PR Meta rendering and synchronization.

## Contents

- fab impact
- fab pr-meta
- fab pr-sync

---

## fab impact

```
fab impact <base> <head>
```

Computes `git diff --shortstat <base>...<head>` line counts and emits a YAML document on stdout matching the `.status.yaml` `true_impact` block schema (minus `computed_at_stage`):

```yaml
added: 142
deleted: 38
net: 104
excluding:
    added: 87
    deleted: 38
    net: 49
tests:
    added: 40
    deleted: 0
    net: 40
computed_at: "2026-05-07T14:32:00Z"
```

The `excluding` sub-block is emitted only when `fab/project/config.yaml`'s top-level `true_impact_exclude` list is non-empty; the subcommand applies each entry as a `:(exclude)<pattern>` pathspec when running the second `git diff --shortstat` pass.

The `tests` sub-block is emitted only when `fab/project/config.yaml`'s top-level `test_paths` list is non-empty. It is computed by a third `git diff --shortstat` pass whose pathspec combines the `test_paths` includes with the same `:(exclude)<pattern>` arguments as the `excluding` pass — so test lines are counted *within the scaffolding-excluded universe* (a test fixture under an excluded path is not double-counted). Each include is applied as a `:(glob)<pattern>` magic pathspec so wildcards behave like `.gitignore`-style globs — notably `**` matches across directory boundaries (so `**/*_test.go` matches both `foo_test.go` and `pkg/foo_test.go`). When `true_impact_exclude` is empty, the test pass runs with the includes alone (tests are then attributed within the raw universe). No `impl` field is emitted: the implementation residual (`impl = max(0, total − tests)`, per component) is derived at render time by consumers — the YAML stores only the measured passes. Emitted after `excluding`, before `computed_at`.

Three-dot range semantics (`<base>...<head>`) — "changes on this branch only".

Exit codes:
- `0` — success; YAML document on stdout.
- non-zero — `<base>` is empty/invalid or `git diff` failed; actionable message on stderr (e.g., `base ref is empty`). The subcommand does not run `git merge-base` itself — callers must resolve the merge-base upstream and pass the result. The caller decides whether to abort or skip.

Consumers: `fab pr-meta` (which renders the PR body `**Impact**` line via the same `internal/impact` package) and the apply-finish, hydrate-finish, and ship-finish hooks (write the result into `.status.yaml` `true_impact`; ship-finish is the authoritative write in the standard pipeline — the earlier writes see `HEAD == merge-base` until commits exist). Both resolve the diff base through the shared helper in that order: the change's recorded `base_branch` (`origin/<base_branch>`, when set and resolvable), else `origin/HEAD`'s target, else `origin/main`, else `origin/master`. `/git-pr` delegates the whole `## Meta` block to `fab pr-meta`.

---

## fab pr-meta

```
fab pr-meta <change> --type <type> [--issues "DEV-1 DEV-2"]
```

Renders the complete, byte-stable `## Meta` block of a fab-generated PR as final markdown on stdout.

Arguments and flags:
- `<change>` — 4-char ID, folder substring, or full folder name (resolved via the same `resolve` package as every other subcommand).
- `--type <type>` — **required**. The resolved PR type (`feat|fix|refactor|docs|test|ci|chore`). `/git-pr` resolves type via its Step 0b chain (which depends on the user's argument and the diff) and passes it in; the binary does not re-derive it.
- `--issues "<space-joined IDs>"` — optional. When non-empty, renders the `**Issues**` line. When absent/empty, the line is omitted.

Self-contained data sourcing — the command reads everything else itself:
- `.status.yaml` (via the `statusfile` package): `id`, `confidence.score`, `plan.acceptance_count`/`acceptance_completed`, `progress.*`, `stage_metrics.review.iterations`.
- `plan.md`: parses the `## Tasks` checkboxes (`- [x]` vs `- [ ]`) for the `{done}/{total} tasks` count. Legacy `tasks.md` fallback for pre-1.9.0 changes.
- `fab/project/config.yaml`: `true_impact_exclude`, `test_paths`, and `project.linear_workspace`.
- Impact math: reuses `internal/impact` (`ComputeForRepo`) against the merge-base of HEAD vs the change's recorded `base_branch` (`origin/<base_branch>`, when set and resolvable), else `origin/HEAD`'s target, else `origin/main`, else `origin/master`, computed internally.
- Git/`gh` context: branch (`git branch --show-current`) and owner/repo (`gh repo view --json nameWithOwner`) for blob URLs.

Output — the exact `## Meta` block markdown, wrapped in the `<!-- fab pr-meta:start -->` / `<!-- fab pr-meta:end -->` marker lines (part of the rendered output — they are what `fab pr-sync` splices between on refresh), in element order **table → Impact → optional Issues → Pipeline** (each block blank-line separated so GitHub renders them as distinct elements):
- The 5-column table (`Change ID | Type | Confidence | Plan | Review`) with `—` fallbacks, the `Change ID` value backtick-wrapped when present (the bare `—` fallback is not), a ` ✓` Plan completion suffix when both task and acceptance pairs are complete, and a `✓/✗ {N} cycle{s}` Review cell.
- Impact: one normalized `Impact | +/− | Net` table (right-aligned numeric columns, Net retained) followed by a `<sub>` provenance caption; there is no `**Impact**:` lead-in. The table drops rows but never reshapes:

  | Row | Shown when | Contract |
  |-----|------------|----------|
  | `raw` | Excludes are configured | `raw = true + excluded`, even when its values equal `true` |
  | `**true**` | Always when the block exists | Post-exclude diff; `true = impl + tests` |
  | `└ impl` | A tests pair exists | Per-component `max(0, true − tests)` residual; Unicode minus `−`, clamp-annotated when net-negative |
  | `└ tests` | A tests pair exists | Test-path component |
  | `excluded` | Excludes are configured | Excluded-path component; makes `raw = true + excluded` checkable |

  The caption is `<sub>excludes \`…\` · generated by fab-kit vX.Y.Z</sub>` with actual `true_impact_exclude` values individually backtick-wrapped; omit the excludes clause when none apply. Version comes from the running binary (`fab-kit vdev` for a dev build). Omit the whole block for `+0/−0` `true`, missing merge-base, or impact failure. Only **bold** emphasizes rows; `<sub>` is GitHub-allowed HTML.
- `**Issues**` (only when `--issues` is non-empty): Linear-linked when `project.linear_workspace` is set, bare comma-joined IDs otherwise; positioned between Impact and Pipeline.
- `**Pipeline:**` (colon inside the bold span): the six stages in fixed order with ` ✓` per `done` stage; `intake`/`apply` labels hyperlink to blob URLs when the artifact exists and owner/repo resolved. Rendered LAST in the block.

Exit codes:
- `0` — success; the `## Meta` block on stdout.
- non-zero — no fab context (change unresolved or `.status.yaml` absent); nothing on stdout. `/git-pr` treats this (or empty stdout) as "omit the Meta block", matching the legacy `{has_fab} = false` path.

Graceful degradation: an unreachable `gh` leaves owner/repo empty so Pipeline stages render as plain-text labels (never a hard error); a missing/failed merge-base drops only the Impact block.

Consumers: `/git-pr` Step 3c (renders the PR body `## Meta` block, pasted verbatim) and `fab pr-sync` (same render, spliced into an existing PR body).

---

## fab pr-sync

```
fab pr-sync <change> --type <type> [--issues "DEV-1 DEV-2"]
```

Refreshes the marker-delimited `## Meta` block of the current branch's open PR. Renders the block (the same `internal/prmeta` inputs as `fab pr-meta`), reads the PR's current body via `gh pr view --json body`, splices the fresh block in, compares, and applies via `gh pr edit --body-file -` **only when the body changed** — a second run with unchanged inputs is a no-op and issues no edit.

Arguments and flags: identical to `fab pr-meta` (`<change>` resolution, required `--type`, optional `--issues`).

Splice contract (the pure `prmeta.Splice` function — no I/O, no network):
- **Markers present** — everything from `<!-- fab pr-meta:start -->` through `<!-- fab pr-meta:end -->` is replaced; every other byte (`## Summary`, `## Changes`, human edits) is preserved exactly. Those sections are authored once at PR create and never refreshed.
- **Bare `## Meta` heading, no markers** (a pre-marker PR body) — the whole unmarked section (heading through the next top-level `## ` heading, or end of body) is adopted: replaced in place by the marker-wrapped block, never duplicated.
- **No `## Meta` at all** — the marker-wrapped block is prepended ahead of the existing body.
- All three paths are idempotent: splicing twice with unchanged inputs yields a byte-identical body.

Exit codes:
- `0` — the block was refreshed (`PR meta refreshed`) or already current (`PR meta already current — no edit`).
- non-zero — no fab context (change unresolved or `.status.yaml` absent) or no open PR on the branch; no side effects. Mirrors `fab pr-meta`'s graceful-degradation contract.

Consumers: `_pipeline.md` § PR Boundary Procedure (every stage boundary), `/git-pr` Step 3d (ship-stage sync on an existing OPEN PR). Sequencers call it; stage workers never do — dispatch prompts never name `fab pr-sync`.
