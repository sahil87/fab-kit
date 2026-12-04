# Intake: Archive Deletes Change Folders From HEAD Into a JSONL Ledger

**Change**: 261204-jmr3-archive-deletes-into-jsonl-ledger
**Created**: 2026-12-04

## Origin

Synthesized from a `/fab-discuss` session on 2026-12-04. The user raised two points about `fab archive`;
every design decision below was settled in that conversation (each recorded as a Certain/Confident
assumption).

User's opening input (verbatim, typos preserved):

> First - archive nudging: Today - agents loaded on fab-kit skills keep reminding you to archive the
> change once its done. IMHO - that's not needed. Once the code is in the git repo, just deleting it
> won't have any gain. The only gain is oragnaizational - moving folders to the fab/changes/archive/ folder.
>
> Second - keeping changes in HEAD. Right now there are repos I know where just fab/cahnges/ (text
> code) has reached 40MB in size! The fact is fab change folders are already in git. Putting them in
> head (even after archive) - adds unnecessary volume to sparse checkouts. Should we make archive do
> the following instead: A) git mv to the fab/changes/archive folder (like today) and then B) also
> delete them and commit. A might not alway make it to git in case both these changes go in as a
> single commit. Should we even have A? Also - if we do this (make fab archive delete the chnage
> folder from HEAD), then are there git commands the allow us to easy get all the change folders?

Follow-up decisions from the user, in order:

1. "keep ledger - yes. stage only. For existing repo (I am not concerned about this repo - the
   solution needs to target all repos using fab-kit) - it should happen via a migration. In the
   migration: 1) Creation of ledger 2) Deletion of fab/changes/archive/..."
2. Ledger location: the agent recommended `fab/changes/archive.md` over `fab/changes/archive/index.md`
   (no one-file directory; the `archive` directory special-case disappears).
3. "ledger entries - list lines. (Have you considered jsonl?)" — the agent recommended JSONL
   (structured, extensible, `.history.jsonl` precedent, a `path` field fixes restore's two-layout
   problem); the user accepted ("yes proceed"). Final ledger path: **`fab/changes/archive.jsonl`**.
4. "Archive is usually done in batches so the gitattributes change isn't needed." — no
   `merge=union` attribute.

## Why

**Problem 1 — archive nudging.** Change `261008-or8g` already removed `/fab-archive` from the
`_preamble.md` Next-Steps state table, but agents keep suggesting archive as the closing step because
residual surfaces still present it as step 3 of the canonical flow:

- `src/go/fab/cmd/fab/fab_help.go:158-159` — `Quick change:  /fab-new → /fab-ff → /fab-archive` and
  `Careful change: /fab-new → /fab-continue (repeat) → /fab-archive`
- `src/go/fab/cmd/fab/fab_help.go:178` — `/fab-new ─→ /fab-continue (or /fab-ff) ─→ /fab-archive`
- `src/kit/skills/fab-continue.md:28` — "Use `/fab-switch --none` to deactivate the change and
  `/fab-archive` to archive it."
- Flow diagrams in `docs/specs/user-flow.md`, `docs/specs/overview.md`, and published
  `docs/site/workflows.md` / `docs/site/skill.md`.

Archiving is optional post-merge housekeeping whose timing fab cannot know; it is never a correct
automatic "next step".

**Problem 2 — archived folders bloat HEAD.** Change folders are committed when their PR merges, so
their content already lives in git history. Keeping them in HEAD after archive (today:
`git mv`-style move to `fab/changes/archive/YYYY/MM/<name>/`) adds working-tree volume, sparse-checkout
volume, and grep/agent-search noise for no retrieval benefit. Measured in fab-kit: `fab/changes/` is
27M, of which `fab/changes/archive/` is 25M (520 archived folders vs 36 active). The user reports other
fab-kit-using repos where `fab/changes/` reached 40MB. (Deleting from HEAD does not shrink the packed
clone — fab-kit's pack is 30MB — but partial clones `--filter=blob:none` and sparse checkouts get the
full saving.)

**If not fixed**: every fab-kit repo grows an unbounded archive tree in HEAD; agents' searches of
`fab/` keep surfacing hundreds of stale intakes/plans; users keep getting nudged to perform a step
that only reorganizes folders.

**Why this approach over alternatives** (all discussed):

- **No intermediate move (step A rejected).** Most PRs are squash-merged (562 commit subjects in
  fab-kit carry `(#N)`), so "move then delete" collapses into a single deletion and the archive path
  never exists in main's history. Even when A survives as its own commit, it makes lookup *worse*: the
  folder is then deleted at `fab/changes/archive/YYYY/MM/<name>` and retrieval needs the bucket.
  Deleting straight from `fab/changes/<name>` keeps the path you already know.
- **Ledger in HEAD (kept).** A small append-only ledger keeps ID resolution, restore, `list --archive`,
  and "what did we ship" greppable without walking git history.
- **JSONL over markdown list lines.** The ledger now carries load-bearing structured data the deleted
  folders used to hold (id, name, title, PRs, deletion path); markdown list lines break when a title
  contains ` — ` or backticks. JSONL matches the existing per-change `.history.jsonl` precedent and
  allows field additions. The `path` field lets restore run `git log --diff-filter=D -- <path>`
  directly for both the legacy `archive/YYYY/MM/<name>` layout and the new `fab/changes/<name>`.
- **`fab/changes/archive.jsonl` over `fab/changes/archive/index.md`.** Avoids a directory holding one
  file; the `archive` directory special-case in the resolver/list/batch scans disappears.
- **Stage only, never commit.** Archive runs post-merge, usually on the default branch, which is
  typically PR-protected (fab-kit's ruleset has a `pull_request` rule); users archive in batches and
  commit via a sweep PR (e.g. fab-kit #690 archived 9 changes). Matches today's dirty-tree disclosure.
- **Rejected**: orphan archive branch (extra branch to push, cross-worktree conflicts, outward-facing);
  `.gitattributes` `merge=union` for the ledger (archives are batched — low conflict risk).

## What Changes

### 1. Ledger: `fab/changes/archive.jsonl`

Replaces `fab/changes/archive/index.md` and the entire `fab/changes/archive/YYYY/MM/` tree.

- One JSON object per line, **stable key order**, compact (no extra whitespace), newline-terminated,
  **appended at the end** (chronological; oldest first).
- Record schema (key order exactly as listed):

  ```json
  {"id":"4p4z","name":"261007-4p4z-retire-review-pr-stage","title":"Retire review-pr as a pipeline stage","summary":"…","prs":["https://github.com/sahil87/fab-kit/pull/689"],"path":"fab/changes/261007-4p4z-retire-review-pr-stage"}
  ```

  | Key | Type | Source |
  |-----|------|--------|
  | `id` | string | 4-char change ID |
  | `name` | string | full `YYMMDD-XXXX-slug` folder name |
  | `title` | string | archive description — today's derivation: `--description`, else intake title, else humanized slug |
  | `summary` | string | `.status.yaml` `summary:` field, `""` when unset (keeps `fab docs-index` log registry parity — see §6) |
  | `prs` | array of strings | `.status.yaml` `prs:` (empty array when none) |
  | `path` | string | repo-relative path of the folder **at the moment it was deleted** (new archives: `fab/changes/<name>`; migrated legacy entries: `fab/changes/archive/YYYY/MM/<name>`) |

- No archived-date field (folder name carries creation date; git carries deletion date).
- Created lazily on first archive (and by the migration). The scaffold no longer creates
  `fab/changes/archive/` or `fab/changes/archive/.gitkeep` (`src/go/fab-kit/internal/scaffold.go:24,42`,
  `src/kit/scaffold/fab/changes/archive`).
- Duplicate guard: if a record with the same `name` already exists, do not append a second one
  (idempotent re-archive).

### 2. `fab change archive <change> [--description "<text>"] [--report]` — new behavior

Owned by `src/go/fab/internal/archive/archive.go` (`Archive`, `ArchiveWithBacklog`). Sequence:

1. **Hydrate guard** stays in the `/fab-archive` skill (`progress.hydrate` must be `done`).
2. **Data-loss guard** (new, in the binary): refuse with a non-zero exit when the change folder
   (a) is not tracked by git (`git ls-files -- fab/changes/<name>` empty), or (b) has untracked files,
   or (c) has modified/staged files **other than `.status.yaml`** (`git status --porcelain -- fab/changes/<name>`
   lines excluding `fab/changes/<name>/.status.yaml`). `.status.yaml` is exempt because preflight
   rewrites `last_updated`; losing that edit is harmless. Error message names the offending paths and
   says to commit (or discard) them first. Not inside a git work tree → refuse (cannot delete safely).
3. **Append ledger record** (§1) — before deletion, since the record reads `.status.yaml`.
4. **`git rm -r -q -- fab/changes/<name>`** (with `--cached`-free semantics: removes from index and
   working tree). If `.status.yaml` was modified, use `git rm -r -f` scoped to the folder after the
   guard has passed (only `.status.yaml` can be dirty at that point). Remove any leftover empty dir.
   **No intermediate move** to `fab/changes/archive/`.
5. **Mark the backlog item done** (exact-ID match — unchanged).
6. **Clear the active pointer** (`.fab-status.yaml`) if it points to this change (unchanged).
7. **Clean `.fab-dispatch/{id}/`** best-effort (unchanged).
8. **Stage** `fab/changes/archive.jsonl` and `fab/backlog.md` (only if tracked) with `git add`.
   **Never commit.**
9. `already archived` soft-skip: when the folder is absent and a ledger record for it exists, print
   `already archived: <name>` and exit 0 (retry the backlog mark, as today).

`--report` output keeps the same shape (title, per-step status lines, `Archive complete.`), with the
"moved to" line replaced by a "deleted (staged)" line and a "ledger" line.

`fab batch archive` (`src/go/fab/cmd/fab/batch_archive.go`) loops the same per-change operation; drop
its `archive` dir skip (`:288`). One guard failure skips that change and is reported, without aborting
the batch.

### 3. `fab change restore <change> [--switch] [--report]` — new behavior

1. Resolve `<change>` by case-insensitive substring match against ledger `name`s (and exact 4-char
   `id`). Multiple/no match → existing error handling.
2. Find the deleting commit: `git log -1 --format=%H --diff-filter=D -- <path>/.status.yaml` (`path`
   from the record).
3. Restore content to the **active location** `fab/changes/<name>`:
   - when `path == fab/changes/<name>`: `git restore --source=<sha>^ --staged --worktree -- <path>`
   - when `path` is a legacy `fab/changes/archive/YYYY/MM/<name>`: extract from `<sha>^:<path>` into
     `fab/changes/<name>` (e.g. `git archive <sha>^ <path> | tar -x` into a temp dir then move, or
     `git read-tree`/`checkout-index` with a prefix) and `git add` it.
4. Remove the record's line from `archive.jsonl`; stage the ledger.
5. `--switch` activates as today. `.fab-dispatch/{id}/` is not recreated (unchanged).
6. Restore no longer has a "folder already in archive dir" check; "already restored" = folder exists
   at `fab/changes/<name>` and no ledger record → soft skip.

### 4. Readers of the old archive tree

Every Go site that special-cases or walks `fab/changes/archive/`:

| File | Today | Change |
|------|-------|--------|
| `src/go/fab/internal/resolve/resolve.go:200,242` | skip `archive` dir when scanning | drop the special-case (keep harmless skip of non-change dirs) |
| `src/go/fab/internal/change/change.go:305,325` | `list --archive` scans `fab/changes/archive` | `list --archive` (and `--show-stats`) reads the ledger |
| `src/go/fab/cmd/fab/batch_archive.go:288` | skip `archive` | drop |
| `src/go/fab/cmd/fab/batch_switch.go:203` | skip `archive` | drop |
| `src/go/fab/cmd/fab/dispatch_clean.go:99` | comment about excluding archive/ | update comment/logic |
| `src/go/fab/internal/memoryindex/memoryindex.go:556-589` (`gatherChangeRegistry`) | walks `archive/**` folders for `{id → Folder, Slug, Summary}` | register archived changes from ledger records (`name` → Folder/Slug, `summary` → Summary); keep the active-folder scan |
| `src/go/fab/internal/statusfile/statusfile.go:433` | comment | update |
| `src/go/fab/internal/archive/archive.go` | `parseDateBucket`, `isYearDir`, `updateIndex`, `backfillIndex`, `removeFromIndex`, `archivedPath`, `List` | replace with ledger read/append/remove helpers; delete bucket/index code |
| `src/go/fab-kit/internal/scaffold.go:24,42` | creates `archive/` + `.gitkeep` | stop |

`src/go/fab/internal/configref/configref.go:1013` (`superseded: ["**/archive/**"]` docs_index example)
is unrelated — leave it.

All Go changes ship tests (`*_test.go` alongside): ledger append/dedupe/remove, guard refusals
(untracked, modified non-status file, not tracked), restore from new and legacy `path`, list from
ledger, memoryindex registry from ledger. Tests that need git run in a temp repo (`git init`).

### 5. Migration `src/kit/migrations/2.32.6-to-2.33.0.md` (filename follows the next minor version at implementation time)

Applies to **every** fab-kit-using repo via `/fab-setup migrations`. Markdown instruction file in the
existing migration format (`## Summary`, `## Pre-check`, `## Changes`, verification).

- **Pre-check**: skip if `fab/changes/archive/` does not exist (print `Skipped: no fab/changes/archive/ directory.`).
  Requires the binary with ledger support (capability pre-check, as in `2.5.5-to-2.6.0`).
- **Step 1 — build the ledger first** (before any deletion): for every folder under
  `fab/changes/archive/**` holding a `.status.yaml`, write one record to `fab/changes/archive.jsonl`:
  `id`, `name`, `title` (from the matching `archive/index.md` line `- **<name>** — <title>`, else intake
  title, else humanized slug), `summary` (`.status.yaml` `summary:`), `prs` (`.status.yaml` `prs:`),
  `path` (the folder's current repo-relative path, e.g. `fab/changes/archive/2026/10/<name>`).
  Order: by folder name ascending (date prefix ⇒ chronological). Idempotent: skip names already in the
  ledger. Preferably a binary subcommand does this mechanically (e.g. a hidden/internal
  `fab change archive --migrate-legacy` or similar — plan decides) so agents don't hand-write JSON.
- **Step 2 — delete only what git already has**: for each legacy folder, if tracked and clean
  (`git ls-files` non-empty and `git status --porcelain -- <dir>` empty) → `git rm -r -q -- <dir>`;
  otherwise **skip and report** it (some repos gitignore `fab/changes/` — deleting untracked content
  is permanent loss). Then `git rm` `fab/changes/archive/index.md` and `.gitkeep`; remove the
  `archive/` dir only if empty after that.
- **Stage only** — never commit. Print a summary: records written, folders deleted, folders skipped
  (with reasons).

### 6. Constitution Principle IV amendment

`fab/project/constitution.md` Principle IV (Markdown-Only Artifacts) currently: "All artifacts
generated by the workflow MUST be plain markdown files (or YAML for configuration/status)." Amend to
also allow **JSONL for append-only machine logs** (covers the new `archive.jsonl` and legitimizes the
existing per-change `.history.jsonl`). Narrows a MUST rule → minor bump **1.9.0 → 1.10.0**, Last
Amended updated, dated HTML comment with this change ID (house style).

### 7. Drop residual `/fab-archive` nudges

- `src/go/fab/cmd/fab/fab_help.go:158,159,178` — remove `→ /fab-archive` from the flow lines (keep
  `fab-archive` listed in the command catalog at `:38`, maybe re-labeled as housekeeping). Update its test.
- `src/kit/skills/fab-continue.md:28` — drop the `/fab-archive` clause.
- `docs/specs/user-flow.md`, `docs/specs/overview.md`, `docs/site/workflows.md`, `docs/site/skill.md`,
  `README.md` — archive shown as optional post-merge housekeeping, not a flow step.

### 8. Skill, CLI reference, specs, memory, and doc links

- `src/kit/skills/fab-archive.md` — new semantics (delete + ledger + stage, guard, dirty-tree
  disclosure now "staged, not committed"); restore from git.
- `src/kit/skills/_cli-fab.md:70` — `fab change archive` / `restore` / `list --archive` signatures
  and behavior (Constitution: CLI ⇒ CLI-reference partial).
- `src/kit/skills/_intake.md` Step 3 ("the single-level glob naturally excludes `fab/changes/archive/`")
  and `src/kit/skills/_preamble.md` — reword where they reference the archive dir.
- Specs: `docs/specs/architecture.md`, `glossary.md`, `skills.md`, `templates.md`, `overview.md`,
  `user-flow.md`, `harness-adapters.md`.
- ~56 links to `changes/archive/...` paths across docs/specs/memory (incl. `docs/specs/findings/*`,
  memory `log.md`/`log.seed.md`) — rewrite as change ID + PR number references (links to deleted
  paths would dangle once this repo's own migration runs). Generated `log.md` files regenerate via
  `fab docs-index`; fix `log.seed.md` sources.
- Deployed content (`src/kit/**`) must not cite fab-kit-only paths (Constitution V).

## Affected Memory

- `pipeline/change-lifecycle`: (modify) archive/restore semantics — delete from HEAD, ledger, guard, stage-only; no `archive/YYYY/MM` tree
- `pipeline/schemas`: (modify) `fab/changes/archive.jsonl` record schema replaces `archive/index.md`; scaffold layout
- `pipeline/execution-skills`: (modify) `/fab-archive` skill behavior; archive not a pipeline next-step
- `pipeline/planning-skills`: (modify) `_intake` collision scan wording referencing the archive dir
- `_shared/context-loading`: (modify) references to the archive folder
- `distribution/kit-architecture`: (modify) scaffold no longer creates `fab/changes/archive/`
- `distribution/migrations`: (modify) record the new migration
- `memory-docs/templates`: (modify) `fab docs-index` log change registry reads archived changes from the ledger
- `runtime/dispatch`: (modify) `dispatch clean`/archive cleanup references to the archive dir

## Impact

- **Go (`fab` binary)**: `internal/archive` (rewrite core), `internal/change` (list), `internal/resolve`,
  `internal/memoryindex`, `internal/statusfile` (comment), `cmd/fab/{archive,batch_archive,batch_switch,dispatch_clean,fab_help,change}.go`;
  `fab-kit/internal/scaffold.go`. Tests in each package.
- **Kit content**: `src/kit/skills/{fab-archive,_cli-fab,fab-continue,_intake,_preamble}.md`,
  `src/kit/scaffold/fab/changes/archive` (remove), new `src/kit/migrations/<next>.md`.
- **Project docs**: constitution, specs, memory, `docs/site/*`, `README.md`.
- **This repo**: after shipping, running the migration here deletes 520 folders (separate PR — not
  part of this change's diff unless the plan decides otherwise).
- **Git interaction**: archive/restore now shell out to `git` (`ls-files`, `status`, `rm`, `add`,
  `log`, `restore`/`archive`). Existing binary already depends on git elsewhere.

## Open Questions

- Should the legacy-ledger build in the migration be a binary subcommand (mechanical, testable) or
  agent-executed instructions? (Leaning binary — JSON written by hand is error-prone.)
- Should this repo's own archive tree be migrated in this change's PR or a follow-up PR?

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Ledger at `fab/changes/archive.jsonl`, JSONL, one record per line, stable key order, appended | Discussed — user chose JSONL; agent's `archive.*` location accepted | S:95 R:70 A:90 D:95 |
| 2 | Certain | Record keys `id`,`name`,`title`,`prs`,`path`; `path` = location at deletion; no archived-date | Discussed — agreed schema | S:90 R:75 A:90 D:90 |
| 3 | Confident | Add `summary` key (from `.status.yaml`) to the record | Not discussed; needed so `fab docs-index` change registry (memoryindex `gatherChangeRegistry`) keeps reading Summary for archived changes | S:60 R:80 A:80 D:70 |
| 4 | Certain | Archive deletes directly from `fab/changes/<name>` via `git rm -r`; no intermediate move | Discussed — user asked "should we even have A?", agreed to drop it | S:95 R:65 A:90 D:95 |
| 5 | Certain | Stage only; never commit (archive and migration) | Discussed — user: "stage only" | S:95 R:85 A:95 D:95 |
| 6 | Certain | Keep hydrate guard; add data-loss guard refusing untracked or modified files except `.status.yaml` | Discussed and agreed in the design table | S:85 R:80 A:85 D:85 |
| 7 | Certain | Existing repos convert via a migration: build ledger first, then delete only tracked+clean legacy folders, skip and report the rest | Discussed — user specified migration steps; agent's tracked+clean guard accepted | S:90 R:60 A:85 D:90 |
| 8 | Certain | Constitution IV amended to allow JSONL for append-only machine logs; 1.9.0 → 1.10.0 | Discussed — agreed in design table | S:85 R:85 A:85 D:85 |
| 9 | Certain | Remove residual `/fab-archive` nudges (fab_help.go flow lines, fab-continue.md:28, spec/site flow diagrams) | Discussed — user's first point | S:95 R:95 A:90 D:90 |
| 10 | Certain | No `.gitattributes` `merge=union` for the ledger | Discussed — user: archives are batched | S:95 R:90 A:90 D:95 |
| 11 | Confident | Restore resolves via ledger, restores from `<deleting-commit>^` to `fab/changes/<name>`, removes the ledger line, stages; legacy paths extracted into the active location | Discussed at outline level; extraction mechanics for legacy paths left to plan | S:75 R:80 A:75 D:75 |
| 12 | Confident | Rewrite the ~56 `changes/archive/...` doc links as change ID + PR references | Discussed in the design table; exact per-link form left to plan | S:75 R:90 A:80 D:75 |
| 13 | Confident | Migration filename follows the next minor version (`2.32.6-to-2.33.0.md` at intake time) | Repo convention (src/kit/VERSION 2.32.6, migrations named `<from>-to-<to>.md`) | S:70 R:90 A:85 D:80 |
| 14 | Tentative | Legacy-ledger build in the migration done by a binary subcommand rather than agent-written JSON | Not discussed; agent preference for mechanical, testable output | S:45 R:75 A:65 D:55 |
| 15 | Tentative | Running the migration on fab-kit's own 520 archived folders is a follow-up PR, not this change | User: "I am not concerned about this repo"; keeps this diff reviewable | S:50 R:85 A:60 D:55 |

15 assumptions (10 certain, 3 confident, 2 tentative, 0 unresolved).
