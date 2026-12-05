# Plan: Archive Deletes Change Folders From HEAD Into a JSONL Ledger

**Change**: 261204-jmr3-archive-deletes-into-jsonl-ledger
**Intake**: `intake.md`

## Requirements

### Archive: Ledger

#### R1: Ledger file and record schema
Archived changes SHALL be recorded in `fab/changes/archive.jsonl`, one compact JSON object per line, newline-terminated, appended at the end of the file. Each record MUST carry exactly the keys `id`, `name`, `title`, `summary`, `prs`, `path`, serialized in that order. `prs` MUST be a JSON array (empty `[]` when none); `summary` MUST be a string (`""` when unset). `path` MUST be the repo-relative, forward-slash path of the change folder at the moment it was deleted. The file MUST be created lazily on first append. A record whose `name` already exists MUST NOT be appended twice.

- **GIVEN** no `fab/changes/archive.jsonl` exists
- **WHEN** change `261204-ab12-foo` is archived
- **THEN** the file is created containing exactly one line `{"id":"ab12","name":"261204-ab12-foo","title":"…","summary":"…","prs":[…],"path":"fab/changes/261204-ab12-foo"}`
- **AND** archiving a second change appends a second line after it

#### R2: Ledger read/remove helpers
The archive package SHALL provide ledger helpers to read all records (skipping blank lines; a malformed line is a hard error naming the line number), find records by exact 4-char `id` or case-insensitive substring of `name`, append a record, and remove a record by `name` (rewriting the file atomically via the existing `atomicfile` helper, preserving every other line byte-for-byte).

- **GIVEN** a ledger with records A, B, C
- **WHEN** B is removed
- **THEN** the file contains A then C, unchanged

### Archive: `fab change archive`

#### R3: Data-loss guard
Before any mutation, `fab change archive <change>` MUST refuse (non-zero exit, no ledger/backlog/pointer/dispatch/file changes) when: the repo is not a git work tree; the change folder has no tracked files (`git ls-files -- <dir>` empty); the folder contains untracked files; or the folder contains modified/staged/deleted paths other than `<dir>/.status.yaml`. The error MUST list the offending paths and tell the user to commit or discard them.

*(Revised in rework cycle 3.)* The guard SHALL evaluate **every** check first and report **all** offending paths in one refusal, grouped by reason (e.g. modified, untracked, ignored, index-flagged, not committed) — it MUST NOT stop at the first failing category. The guard also refuses when `fab/changes/archive.jsonl` or a tracked `fab/backlog.md` has unmerged index entries (an in-progress merge), naming the file; a conflicted file is never marked, rewritten, or staged.

- **GIVEN** an archivable change whose `plan.md` has an uncommitted edit
- **WHEN** `fab change archive <id>` runs
- **THEN** it exits non-zero naming `plan.md`, and the folder and ledger are untouched
- **AND** **GIVEN** only `.status.yaml` is modified **WHEN** archive runs **THEN** it proceeds
- **AND** **GIVEN** an edited `plan.md`, an untracked `regular.txt`, and an ignored `note.scratch` **WHEN** archive runs **THEN** one refusal names all three
- **AND** **GIVEN** `fab/backlog.md` is unmerged **WHEN** archive (or its soft-skip retry) runs **THEN** it refuses, and the backlog's worktree file and index entries are unchanged

#### R4: Archive deletes from HEAD and stages; no move, no commit
After the guard passes, archive SHALL (in order): derive the title (`--description`, else intake title, else humanized slug — unchanged derivation); append the ledger record (R1) with `path = fab/changes/<name>`, `prs`/`summary` read from `.status.yaml`; run `git rm -r -q -f -- fab/changes/<name>` and remove any leftover empty directory; mark the backlog item done (unchanged exact-ID rule); clear the active pointer if it targeted this change (unchanged); remove `.fab-dispatch/{id}/` best-effort (unchanged); `git add` the ledger and `fab/backlog.md` (the latter only if tracked). It MUST NOT create `fab/changes/archive/`, MUST NOT move the folder, and MUST NOT commit.

- **GIVEN** a clean, committed, hydrated change
- **WHEN** `fab change archive <id> --report` runs
- **THEN** `fab/changes/<name>` is gone from disk and staged as deleted, `archive.jsonl` is staged with the new record, and `git log` shows no new commit

*(Revised in rework cycle 3 — backlog staging rule.)* Archive SHALL stage `fab/backlog.md` only when it is tracked and its worktree content equals **the index version with this change's mark applied** (compute: read the stage-0 index blob `git show :fab/backlog.md`, apply the exact-ID `MarkDone` in memory, compare to the worktree file). Equal ⇒ `git add fab/backlog.md`; not equal (the backlog carries other unstaged edits) ⇒ leave it unstaged and report `backlog: done (not staged — fab/backlog.md has other changes)`. A failed `git add` is an error (non-zero). This single comparison serves both the first run and every retry, so a mark written by an earlier run whose staging failed is staged on retry, and unrelated backlog edits are never swept into the index.

- **GIVEN** a clean tracked backlog
- **WHEN** archive marks the item
- **THEN** the mark is staged
- **AND** **GIVEN** the backlog has an unrelated unstaged edit **WHEN** archive marks the item **THEN** the mark is written but not staged, and the report says why

#### R5: Already-archived soft skip
When the change resolves to no active folder but a ledger record matches, archive SHALL print `already archived: <name>` and exit 0, retrying the backlog mark (unchanged contract). Ambiguous names MUST still error rather than soft-skip. *(Revised in rework cycle 3.)* The retry applies R3's unmerged check and R4's backlog staging rule (so a previously written but unstaged mark is staged when the backlog has no other changes), and re-stages the ledger; it performs no dispatch or pointer cleanup.

- **GIVEN** `ab12` was archived earlier
- **WHEN** `fab change archive ab12` re-runs
- **THEN** it prints `already archived: 261204-ab12-foo`, exits 0

#### R6: Report and YAML output
The `--report` and YAML outputs SHALL keep their shape, replacing the move/index fields with `delete` (`deleted`) and `ledger` (`appended`/`failed`) status lines; `Archive complete.` still marks full success. Partial-failure semantics (non-nil result + error) are preserved.

- **GIVEN** a successful archive
- **WHEN** `--report` is passed
- **THEN** the report shows the deleted/ledger lines and ends with `Archive complete.`

#### R7: Batch archive
`fab batch archive` SHALL apply the same per-change operation; a guard refusal for one change MUST be reported and skipped without aborting the remaining changes. It MUST no longer special-case an `archive` directory.

- **GIVEN** two archivable changes, one dirty
- **WHEN** `fab batch archive --yes` runs
- **THEN** the clean one is archived, the dirty one is reported as skipped with the guard reason

### Archive: `fab change restore`

#### R8: Restore from git history
`fab change restore <change> [--switch] [--report]` SHALL resolve `<change>` against ledger records (exact `id` or case-insensitive `name` substring; multiple/no match keep the existing error forms), find the deleting commit with `git log -1 --format=%H --diff-filter=D -- <path>/.status.yaml`, and restore the folder content from `<sha>^` into `fab/changes/<name>` — for `path == fab/changes/<name>` via `git restore --source=<sha>^ --staged --worktree -- <path>`; for a legacy `path` (any other path, e.g. `fab/changes/archive/2026/10/<name>`) by extracting `<sha>^:<path>` into `fab/changes/<name>` and `git add`-ing it. It SHALL then remove the record from the ledger and stage the ledger. `--switch` activates as today; `.fab-dispatch/{id}/` is not recreated. If `fab/changes/<name>` already exists and no ledger record matches, restore soft-skips as already restored. No commit.

- **GIVEN** `ab12` was archived (deleted at `fab/changes/261204-ab12-foo`) and the deletion was committed
- **WHEN** `fab change restore ab12 --switch` runs
- **THEN** `fab/changes/261204-ab12-foo/` exists with its original files staged, the ledger line is removed and staged, and the change is active
- **AND** **GIVEN** a migrated legacy record with `path: fab/changes/archive/2026/10/<name>` **WHEN** restored **THEN** the folder lands at `fab/changes/<name>`

#### R9: Restore before the deletion is committed
When no deleting commit exists yet (the deletion is still only staged), restore SHALL restore from `HEAD` (`git restore --source=HEAD --staged --worktree -- <path>` for the new layout) so an accidental archive can be undone before committing.

- **GIVEN** `fab change archive ab12` just ran and nothing was committed
- **WHEN** `fab change restore ab12` runs
- **THEN** the folder is back and the ledger line is gone, with no net staged change for the folder

### Archive: readers of the old tree

#### R10: List, resolve, batch, dispatch-clean, scaffold
`fab change list --archive` (and `--show-stats` where it applies) SHALL list archived changes from the ledger. `internal/resolve`, `internal/change`, `cmd/fab/batch_archive.go`, `cmd/fab/batch_switch.go`, `cmd/fab/dispatch_clean.go`, and any other site that special-cases the `archive` directory name SHALL drop that special case (they may keep skipping non-change entries generically). The `fab-kit` scaffold (`src/go/fab-kit/internal/scaffold.go`) and `src/kit/scaffold/fab/changes/archive` SHALL no longer create `fab/changes/archive/` or its `.gitkeep`. All bucket/index code (`parseDateBucket`, `isYearDir`, `updateIndex`, `backfillIndex`, `removeFromIndex`, `archivedPath`, dir-walking `List`) SHALL be removed.

- **GIVEN** a ledger with 3 records
- **WHEN** `fab change list --archive` runs
- **THEN** it prints those 3 change names

#### R11: Memory-index change registry
`internal/memoryindex.gatherChangeRegistry` SHALL register archived changes from ledger records (`name` → Folder/Slug via `extractIDSlug`, `summary` → Summary) instead of walking `fab/changes/archive/**`, keeping the active-folder scan. During the transition it MAY also still walk a legacy `fab/changes/archive/**` tree if present (un-migrated repos).

- **GIVEN** a ledger record with `summary: "Did X"` and no folder on disk
- **WHEN** `fab memory-index` regenerates `log.md`
- **THEN** the log entry for that change id uses `Did X`

### Migration

#### R12: Mechanical legacy conversion command
The binary SHALL provide a legacy-conversion entry point, `fab change archive --migrate-legacy [--report]` (no `<change>` argument), which: (1) for every folder under `fab/changes/archive/` (flat `archive/<name>/` and nested `archive/YYYY/MM/<name>/`) holding a `.status.yaml`, appends a ledger record (title from the matching `fab/changes/archive/index.md` line `- **<name>** — <title>`, else intake title, else humanized slug; `summary`/`prs` from `.status.yaml`; `path` = the folder's current repo-relative path), ordered by folder name ascending, skipping names already in the ledger; then (2) for each such folder, `git rm -r -q` it only if it is tracked and `git status --porcelain -- <dir>` is empty, otherwise skips it and reports the reason; then (3) `git rm -q` `archive/index.md` and `archive/.gitkeep` when tracked (plain delete when untracked and the archive tree is otherwise empty), removing the `archive/` dir if empty; and (4) stages the ledger. It MUST NOT commit, and re-running it MUST be a no-op. With no `fab/changes/archive/` dir it prints a skip line and exits 0.

*(Revised in rework cycle 3 — supersedes the conflicting parts of the paragraph above.)*
- **Record only what is deleted.** A ledger record is written only for a legacy folder that passes the deletion guard and is deleted in the same run. A skipped folder (untracked, dirty, index-flagged, ignored files, uncommitted `.status.yaml`, path collision) gets **no** record, stays on disk, and is reported with its reason; once the user fixes it, a re-run records and deletes it. This keeps the invariant "every ledger record's `path` is recoverable from git history". *(Manual rework after cycle 3.)* Migration commits each run to Git's index in a single atomic `git update-index --index-info` write that removes every clean folder's entries and adds the new ledger blob together, so the staged ledger and staged deletions can never disagree; the worktree then catches up. The worktree update unlinks each file only if it still matches the blob staged for deletion (raw bytes or Git's filtered hash, the same unmodified test `git rm` uses, plus mode; symlinks by target text, never followed); a file changed mid-run is kept on disk and reported. Folders reached through a symbolic link, or containing submodule (gitlink) entries, are skipped before the index write. Every file is verified before any is unlinked (so a folder's own `.gitattributes` still applies), and the executable check uses the owner bit Git records. *(User decision after review: no automatic recovery.)* If an earlier run's index write landed but its worktree update did not — the staged ledger has records the working ledger lacks, or a recorded legacy path still has untracked files on disk — migration refuses as a guard refusal, changes nothing, and prints the exact steps to finish by hand (reconcile the working ledger so it contains every staged record unchanged, check and delete the named untracked leftovers); the check also runs when the legacy directory and working ledger are both absent; a malformed staged ledger is likewise refused without writing anything. Migration also refuses (guard refusal, nothing changed) when `fab/changes/archive/index.md` or `.gitkeep` has unmerged index entries, checked before any absent-directory return or ledger staging. R4's backlog comparison also requires no unstaged file-mode change (`git diff --raw`, which honors `core.filemode`), and unmerged ledger/backlog/marker inputs are classified as guard refusals so `fab batch archive` counts them as skipped.
- **Marker cleanup trigger.** Tracked `fab/changes/archive/index.md` and `.gitkeep` are removed (`git rm -q`) exactly when no legacy change folder (any directory under `fab/changes/archive/` holding a `.status.yaml`) remains after the run; unrelated files or directories under `fab/changes/archive/` (e.g. `attachments/readme.txt`) do not block marker removal and are left untouched. Empty bucket directories are pruned; `fab/changes/archive/` itself is removed only if empty. While any legacy change folder remains, `index.md` is kept so its curated titles survive.

- **GIVEN** a repo with 3 tracked, clean legacy folders and 1 untracked legacy folder
- **WHEN** `fab change archive --migrate-legacy --report` runs
- **THEN** the ledger has 3 records, 3 folders are staged as deleted, the untracked folder remains on disk with no ledger record and is reported as skipped, and `index.md` is kept
- **AND** a second run changes nothing
- **AND** **GIVEN** one clean legacy change plus `archive/attachments/readme.txt` **WHEN** migration runs **THEN** the change is deleted, tracked `index.md`/`.gitkeep` are removed, and `attachments/readme.txt` remains

#### R13: Migration file
`src/kit/migrations/2.32.8-to-2.33.0.md` (or the next minor at implementation time per `src/kit/VERSION`) SHALL, in the existing migration format, pre-check for `fab/changes/archive/` (skip if absent), probe the binary for `--migrate-legacy` via `fab change archive --help` (abort with an upgrade message if absent), run `fab change archive --migrate-legacy --report`, and print its summary, stating that changes are staged, not committed.

- **GIVEN** a repo on the new binary with a legacy archive tree
- **WHEN** `/fab-setup migrations` applies the migration
- **THEN** the ledger exists, legacy folders are staged as deleted, nothing is committed

### Docs and Process

#### R14: Constitution Principle IV
`fab/project/constitution.md` Principle IV SHALL allow JSONL for append-only machine logs (e.g. per-change `.history.jsonl`, `fab/changes/archive.jsonl`); Version 1.9.0 → 1.10.0, Last Amended 2026-12-04, plus a dated `<!-- 2026-12-04 (261204-jmr3): … -->` comment in house style.

- **GIVEN** the amended constitution
- **WHEN** a reviewer reads Principle IV
- **THEN** JSONL append-only logs are explicitly permitted

#### R15: No archive nudges
`fab fab-help` flow lines (`src/go/fab/cmd/fab/fab_help.go` ~158, 159, 178) SHALL NOT present `/fab-archive` as a flow step; `/fab-archive` stays in the command catalog as optional housekeeping. `src/kit/skills/fab-continue.md:28` SHALL drop the `/fab-archive` clause. `docs/specs/user-flow.md`, `docs/specs/overview.md`, `docs/site/workflows.md`, `docs/site/skill.md`, and `README.md` SHALL show archive as optional post-merge housekeeping, not a flow step.

- **GIVEN** `fab fab-help` output
- **WHEN** a user reads the typical-flow lines
- **THEN** none ends in `/fab-archive`

#### R16: Skill, CLI reference, specs, links
`src/kit/skills/fab-archive.md` SHALL describe delete + ledger + guard + stage-only and git-based restore. `src/kit/skills/_cli-fab.md` SHALL document the new `fab change archive` (incl. `--migrate-legacy`), `restore`, and `list --archive` behavior. `src/kit/skills/_intake.md` and `_preamble.md` wording that references the archive directory SHALL be updated. Specs (`architecture`, `glossary`, `skills`, `templates`, `overview`, `user-flow`, `harness-adapters`) SHALL reflect the ledger. Every link/path reference to `changes/archive/...` in `docs/` (incl. `docs/specs/findings/*`, memory `log.seed.md` sources) SHALL be rewritten as a change-ID (+ PR number where known) reference, not a path. Deployed `src/kit/**` content MUST NOT cite fab-kit-only paths (Constitution V).

- **GIVEN** the finished change
- **WHEN** `grep -rn "changes/archive/" docs src/kit README.md` runs
- **THEN** no hits remain except generated `log.md` files pending regeneration and historical prose that names the legacy layout as legacy

### Non-Goals

- Migrating fab-kit's own 520 archived folders — a follow-up PR (run the migration after release).
- `.gitattributes` `merge=union` for the ledger — archives are batched.
- Auto-committing anything.
- Editing `fab/changes/` artifacts of other changes.

### Design Decisions

#### Delete straight from `fab/changes/<name>`, no intermediate move
**Decision**: Archive runs `git rm -r` on the active folder; it never moves into `fab/changes/archive/`.
**Why**: Squash merges collapse move+delete into one deletion, and a surviving move only makes lookup need the date bucket; the active path is the one users know.
**Rejected**: Move-then-delete (two commits) — collapses under squash and worsens retrieval.
*Introduced by*: 261204-jmr3-archive-deletes-into-jsonl-ledger

#### JSONL ledger at `fab/changes/archive.jsonl`
**Decision**: One compact JSON record per archived change, keys `id,name,title,summary,prs,path`.
**Why**: Structured fields the deleted folder used to hold; `path` lets restore query git directly for both layouts; matches `.history.jsonl`.
**Rejected**: Markdown list lines in `archive/index.md` (brittle parsing, one-file directory); orphan archive branch (outward-facing, cross-worktree conflicts).
*Introduced by*: 261204-jmr3-archive-deletes-into-jsonl-ledger

#### Stage only, never commit
**Decision**: Archive, restore, and the migration stage their git changes and leave committing to the user.
**Why**: Archive runs post-merge on a usually PR-protected default branch, typically in batches committed via a sweep PR.
**Rejected**: Auto-commit or an opt-in `--commit` flag.
*Introduced by*: 261204-jmr3-archive-deletes-into-jsonl-ledger

#### Legacy conversion lives in the binary
**Decision**: The migration delegates to `fab change archive --migrate-legacy` rather than having an agent hand-write JSON.
**Why**: Mechanical, testable, idempotent; follows the `fab memory-index --rebuild` migration precedent.
**Rejected**: Agent-executed markdown steps writing JSONL.
*Introduced by*: 261204-jmr3-archive-deletes-into-jsonl-ledger

## Tasks

### Phase 1: Setup

- [x] T001 Add ledger helpers in `src/go/fab/internal/archive/ledger.go` (record struct with ordered JSON keys, `ReadLedger`, `FindRecords` by id/substring, `AppendRecord` with name-dedupe, `RemoveRecord` via `atomicfile`) plus `ledger_test.go` <!-- R1, R2 -->
- [x] T002 [P] Add small git helpers used by archive/restore (work-tree check, `ls-files`, porcelain status scoped to a dir, `rm -r`, `add`, deleting-commit lookup, restore/extract) in `src/go/fab/internal/archive/git.go` (or reuse an existing internal git helper package if one exists) plus tests that run in a temp `git init` repo <!-- R3, R4, R8 -->

### Phase 2: Core Implementation

- [x] T003 Rewrite `Archive`/`ArchiveWithBacklog` in `src/go/fab/internal/archive/archive.go`: data-loss guard, ledger append, `git rm`, empty-dir cleanup, backlog mark, pointer clear, dispatch cleanup, staging; already-archived soft skip via ledger; updated `ArchiveResult` fields and YAML/report formatting; delete bucket/index code <!-- R3, R4, R5, R6 --> <!-- rework: cycle 1 — guard must refuse assume-unchanged/skip-worktree files; .status.yaml exemption only for a file committed in HEAD; refuse up front if the ledger path is git-ignored; ledger staging errors propagate (non-zero); soft-skip retry must not clean .fab-dispatch/{id} --> <!-- rework: cycle 2 — refuse on unmerged/malformed ledger; require .status.yaml tracked in HEAD and no ignored files in the folder; soft-skip retry stages a changed tracked backlog --> <!-- rework: cycle 3 (revise requirements) — R3 report all offending paths in one refusal + refuse unmerged ledger/backlog; R4 backlog staging via index-blob+mark comparison; R5 retry uses the same rule -->
- [x] T004 Rewrite `Restore`, `IsArchived`, and `List` in `src/go/fab/internal/archive/archive.go` to use the ledger and git (new-layout restore, legacy-path extraction, pre-commit restore from HEAD, ledger line removal, staging, `--switch`) <!-- R8, R9, R10 --> <!-- rework: cycle 1 — HEAD fallback only when the record path has a staged deletion --> <!-- rework: cycle 2 — resume ledger cleanup when the active destination already matches; require .status.yaml at the restore source -->
- [x] T005 Add `--migrate-legacy` to `fab change archive` (`src/go/fab/cmd/fab/archive.go` / `change.go`) backed by a `MigrateLegacy` function in `src/go/fab/internal/archive/` implementing R12 (flat + nested legacy folders, index.md titles, tracked+clean deletion, skip report, idempotence) <!-- R12 --> <!-- rework: cycle 1 — same assume-unchanged/skip-worktree guard; name-in-ledger with different path = collision, report and delete neither; stage ledger before deleting folders and stage it on retry even when archive dir is gone; prune empty buckets before marker cleanup --> <!-- rework: cycle 2 — refuse unmerged/malformed ledger; same .status.yaml-tracked and ignored-file guard; keep index.md until no legacy folders remain --> <!-- rework: cycle 3 (revise requirements) — R12 record only deleted folders; markers removed when no legacy change folders remain, unrelated files kept -->
- [x] T006 Update `src/go/fab/cmd/fab/archive.go` report/YAML wiring, guard error exit codes, and `--help` text for archive/restore <!-- R3, R5, R6, R8 -->
- [x] T007 Rewrite `src/go/fab/internal/archive/archive_test.go` (and `cmd/fab` archive tests) for the new behavior using temp git repos: guard refusals (untracked, modified non-status, untracked folder, not a work tree), `.status.yaml`-only dirt allowed, ledger content and key order, staged deletion with no commit, soft skip, restore (new layout, legacy path, before commit), list from ledger, migrate-legacy (incl. idempotence and skipped untracked folder) <!-- R1, R3, R4, R5, R8, R9, R12 --> <!-- rework: cycle 1 — add regression tests for each cycle-1 finding --> <!-- rework: cycle 2 — regression tests for each cycle-2 finding --> <!-- rework: cycle 3 (revise requirements) — tests for every revised R3/R4/R5/R12 scenario; fix TestMigrateLegacy expectations to 3 records -->

### Phase 3: Integration & Edge Cases

- [x] T008 [P] Drop `archive` dir special-cases in `src/go/fab/internal/resolve/resolve.go`, `src/go/fab/internal/change/change.go` (list `--archive`/`--show-stats` via ledger), `src/go/fab/cmd/fab/batch_archive.go` (per-change guard failures skipped and reported), `src/go/fab/cmd/fab/batch_switch.go`, `src/go/fab/cmd/fab/dispatch_clean.go`, `src/go/fab/internal/statusfile/statusfile.go` comment, and any other `cmd/fab` site found by grep; update their tests <!-- R7, R10 --> <!-- rework: cycle 1 — batch archive long help still describes move + index -->
- [x] T009 [P] Switch `gatherChangeRegistry` in `src/go/fab/internal/memoryindex/memoryindex.go` to ledger records (keep legacy-tree walk as a fallback for un-migrated repos); update tests <!-- R11 --> <!-- rework: cycle 1 — legacy fallback must keep the last folder for a repeated ID, matching the ledger loop --> <!-- rework: cycle 2 — legacy fallback orders by folder name (last wins), same as migration -->
- [x] T010 [P] Stop scaffolding `fab/changes/archive/` in `src/go/fab-kit/internal/scaffold.go` and remove `src/kit/scaffold/fab/changes/archive`; update scaffold tests <!-- R10 -->
- [x] T011 [P] Remove `/fab-archive` from the flow lines in `src/go/fab/cmd/fab/fab_help.go` (keep catalog entry, label as housekeeping) and update its test <!-- R15 -->
- [x] T012 Write `src/kit/migrations/2.32.8-to-2.33.0.md` (use the next minor after `src/kit/VERSION` if it has moved) per R13 <!-- R13 -->

### Phase 4: Polish

- [x] T013 Update `src/kit/skills/fab-archive.md`, `src/kit/skills/_cli-fab.md` (archive/restore/list/`--migrate-legacy`), `src/kit/skills/fab-continue.md:28`, `src/kit/skills/_intake.md` (Step 3 archive-dir wording), `src/kit/skills/_preamble.md` wording <!-- R15, R16 --> <!-- rework: cycle 3 (revise requirements) — fab-archive.md / _cli-fab.md: describe backlog staging rule, all-paths refusal, record-only-deleted migration -->
- [x] T014 Amend `fab/project/constitution.md` Principle IV for JSONL append-only logs; bump to 1.10.0 with a dated comment <!-- R14 -->
- [x] T015 Update specs `docs/specs/{architecture,glossary,skills,templates,overview,user-flow,harness-adapters}.md`, `docs/site/{workflows,skill}.md`, and `README.md` for the ledger and the de-nudged flow <!-- R15, R16 -->
- [x] T016 Rewrite every `changes/archive/...` path/link in `docs/specs/findings/*`, `docs/memory/**/log.seed.md`, and other non-generated docs as change-ID (+ PR) references <!-- R16 -->
- [x] T017 Run `go test ./...` in `src/go/fab` and `src/go/fab-kit`, `go vet`, and the deployed-content path guard test; fix failures <!-- R1, R16 -->

## Execution Order

- T001 and T002 block T003–T007
- T003 blocks T004 and T005; T007 follows T003–T006
- T008–T011 depend on T001 (ledger helpers); T012 depends on T005 (flag name)
- T013–T016 can run after Phase 2; T017 runs last

## Acceptance

### Functional Completeness

- [x] A-001 R1: Archiving writes a record to `fab/changes/archive.jsonl` with keys in order `id,name,title,summary,prs,path`, compact, newline-terminated, appended at the end; no duplicate for a re-archived name <!-- Review: The shared appendedLedger helper retains the serialized key order, trailing newline and name deduplication. TestLedgerAppendFindRemove passed uncached. -->
- [x] A-002 R2: Ledger helpers read, find (id / name substring), append, and remove records; removal preserves other lines byte-for-byte; malformed line errors with its line number <!-- Review: Staged and working ledger reads share recordsOf. The uncached archive package tests passed for blank lines, malformed lines and preservation of other records. -->
- [x] A-003 R3: Archive refuses (non-zero, no mutation) for untracked, modified non-`.status.yaml`, ignored, or index-flagged files, an uncommitted `.status.yaml`, an untracked folder, a non-git directory, or an unmerged ledger/backlog, listing ALL offending paths in one refusal <!-- Review: The combined-path and unmerged-input regressions pass. Both first-run and retry preserve the conflicted backlog and its Git index stages. -->
- [x] A-004 R4: Archive deletes `fab/changes/<name>` via `git rm`, stages the ledger, stages tracked `fab/backlog.md` exactly when its worktree equals the index version plus this mark (otherwise reports it unstaged), marks backlog, clears pointer, cleans dispatch, never creates `fab/changes/archive/`, never commits; retries stage a previously written mark <!-- Review: With core.filemode enabled, the CLI wrote the mark and kept the index at 100644 with the item unchecked. Restoring the original mode and retrying staged the mark. -->
- [x] A-005 R5: Re-archiving prints `already archived: <name>`, exits 0, retries backlog mark; ambiguous names still error <!-- Review: The soft-skip retry preserved the unrelated executable-bit edit, staged the mark once the original mode returned, and left a backlog with no matching ID untouched. -->
- [x] A-006 R6: `--report` and YAML show delete/ledger status lines; `Archive complete.` on full success <!-- Review: The CLI report and YAML tests pass. A first-run YAML result with an unrelated edit and no matching backlog ID reports not_found. -->
- [x] A-007 R7: `fab batch archive` skips and reports guard failures per change without aborting the batch <!-- Review: With two eligible changes and a conflicted backlog, the batch CLI named the conflict for each change, counted two skips and zero failures, and exited 0. -->
- [x] A-008 R8: Restore recovers the folder from `<deleting-commit>^` for both new and legacy `path`s into `fab/changes/<name>`, removes and stages the ledger line, supports `--switch` <!-- Review: The restore tests cover both source layouts. TestRestoreRefusesSourceMissingStatus confirms a missing committed .status.yaml leaves the ledger and active destination intact. -->
- [x] A-009 R9: Restore before the deletion is committed restores from HEAD <!-- Review: TestRestoreResumesAfterLedgerStagingFailure verifies that a retry finishes a pre-commit restore when the destination matches HEAD and refuses a locally edited destination. -->
- [x] A-010 R10: `list --archive` reads the ledger; no Go code special-cases an `archive` dir name; scaffold no longer creates `fab/changes/archive/`; bucket/index code is gone <!-- Review: The list commands read archive.List. Active enumeration uses a generic change filter, and the scaffold and legacy index writers are gone. The migration reader and R11 fallback are intentional. -->
- [x] A-011 R11: Memory-index registry resolves archived change summaries from the ledger <!-- Review: The repeated-ID regression covers an older flat folder and a newer nested folder. The fallback now picks the same summary as migration. -->
- [ ] A-012 R12: `fab change archive --migrate-legacy` records and deletes only guard-passing legacy folders (flat + nested, index titles), leaves skipped folders unrecorded on disk with reasons, removes tracked markers once no legacy change folders remain (unrelated files kept), stages only, and is idempotent <!-- Review: The normal retry, mode, filter and gitlink checks passed. A retry missed an untracked file at a nested path that the same CLI had migrated. An unreadable attachment directory also allowed a ledger edit to be staged before the error surfaced. -->
- [x] A-013 R13: The migration file pre-checks the archive dir and binary capability, runs `--migrate-legacy`, and states nothing is committed <!-- Review: The migration checks the directory and flag, invokes the conversion with --report and documents staging. -->
- [x] A-014 R14: Constitution Principle IV permits JSONL append-only logs; version 1.10.0 with dated comment <!-- Review: Verified Principle IV, version 1.10.0 and the December 4 amendment. -->
- [x] A-015 R15: No flow line in `fab fab-help`, `fab-continue.md`, specs, site docs, or README presents `/fab-archive` as a flow step <!-- Review: Checked the rendered-help test and the workflow descriptions in the listed files. -->
- [ ] A-016 R16: `fab-archive.md`, `_cli-fab.md`, `_intake.md`, `_preamble.md`, specs, and doc links reflect the ledger; no stale `changes/archive/...` path links remain outside generated logs <!-- Review: The CLI reference describes the manual-recovery policy. The restore procedure in docs/memory/pipeline/change-lifecycle.md still describes moving the folder and editing the archive index. Its update is deferred to hydrate. -->

### Behavioral Correctness

- [x] A-017 R4: Archive no longer moves folders into `fab/changes/archive/YYYY/MM/` and no longer writes `fab/changes/archive/index.md` <!-- Review: archiveChange stages direct removal of the active path. TestArchiveStagesDeletionAndLedger checks the layout. -->
- [x] A-018 R8: Restore no longer reads from an on-disk archive tree <!-- Review: restorePath and restoreLegacy both read Git objects. -->

### Removal Verification

- [x] A-019 R10: `parseDateBucket`, `isYearDir`, `updateIndex`, `backfillIndex`, `removeFromIndex`, `archivedPath`, and the dir-walking `List` are removed with no dead references; `src/kit/scaffold/fab/changes/archive` is removed <!-- Review: The old symbols and scaffold entry are absent from the implementation. -->

### Scenario Coverage

- [x] A-020 R3: Tests cover each guard refusal and the `.status.yaml`-only allowance in a temp git repo <!-- Review: The existing mixed-path and first-run/retry conflict regressions pass. TestArchiveUnmergedBacklogIsGuardRefusal also checks the error classification used by batch archive. -->
- [x] A-021 R8: Tests cover restore after a committed deletion (new layout and legacy path) and before commit <!-- Review: The restore tests cover both layouts before and after commit, skipped legacy deletion, missing committed status, and retry after ledger staging fails. -->
- [x] A-022 R12: Tests cover migrate-legacy with flat and nested folders, an untracked folder skipped without a record, marker removal alongside an unrelated file, and a no-op second run <!-- Review: The archive package passed uncached, including flat and nested conversion, skipped untracked folders, marker cleanup, ordinary retries, a changed restore path and a folder containing a gitlink. -->

### Edge Cases & Error Handling

- [x] A-023 R3: Archive outside a git work tree refuses with a clear message <!-- Review: TestArchiveRefusesOutsideGit checks the error and absence of a ledger. -->
- [x] A-024 R8: Restore of a name with no ledger match, or multiple matches, uses the existing error forms; a record whose deleting commit cannot be found and whose path is absent from HEAD errors clearly <!-- Review: TestArchiveAmbiguityAndMissingRestoreSource checks the error forms. The empty-ledger branch also retains its message. -->
- [x] A-025 R12: `--migrate-legacy` with no `fab/changes/archive/` prints a skip line and exits 0 <!-- Review: The ordinary absent-tree skip passed. With the working ledger also missing and a migration row staged, the CLI refused, supplied reconciliation instructions and preserved the index. -->

### Code Quality

- [ ] A-026 Pattern consistency: New Go code follows the surrounding package patterns (error wrapping, `atomicfile`, result structs, report formatting) <!-- Review: The normal refusal preserves both ledger copies. The malformed-ledger instructions can overwrite an existing repair file, and the untracked-file check can miss a Git permission warning before staging. -->
- [x] A-027 No unnecessary duplication: Git invocations go through one helper set; existing title derivation (`intake.DescriptionFor`), backlog, and dispatch helpers are reused <!-- Review: ReadLedger and parseLedger share the recordsOf conversion. The Git index queries use the existing gitWorkTree command helper. -->
- [x] A-028 Readability: No god functions — archive/restore/migrate split into focused helpers <!-- Review: Separate helpers handle record extraction, legacy path validation, gitlink detection and untracked-file enumeration. -->
- [x] A-029 CLI ⇒ docs + tests: every changed `fab change` signature is reflected in `_cli-fab.md` and covered by tests <!-- Review: The CLI reference documents the migration flag and manual-recovery behavior. The command tests passed in the fab module. -->
- [x] A-030 Canonical source only: skill edits are in `src/kit/skills/`, none under `.agents/` or `.claude/` <!-- Review: The snapshot delta edits the CLI reference under src/kit/skills/. -->
- [x] A-031 Deployed content cites no fab-kit-only paths (Go guard test passes) <!-- Review: TestKitContentCitesNoRepoLocalPaths passed uncached against the updated CLI reference. -->
- [x] A-032 Go changes ship tests; `go test ./...` passes in `src/go/fab` and `src/go/fab-kit` <!-- Review: Both Go modules passed go test ./... and the archive package passed again with the test cache disabled. -->

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- `src/go/fab-kit/internal/scaffold.go:39-47` — Removing the archive marker leaves one path in the .gitkeep loop. The remaining file can be checked directly.

## Deferred Findings

- should-fix — `docs/memory/pipeline/change-lifecycle.md:219` — Deferred to hydrate. The restore instructions still describe moving folders and editing archive/index.md. Update change-lifecycle, execution-skills, schemas, planning-skills, distribution/kit-architecture and memory-docs/templates to describe Git restore, the ledger and the current scaffold.
- should-fix — `src/go/fab/internal/archive/migrate.go:212` — Deferred by user decision. A parent directory can be replaced with a symlink between verification and unlink during first-run cleanup.
- should-fix — `src/go/fab/internal/archive/migrate.go:328` — A no-op retry scans the working records for each staged record and runs one Git process per legacy path. A 520-row ledger with no legacy directory took 0.73 seconds locally. Index the working records by name and batch the untracked-file lookup while preserving full-record comparison.
- should-fix — `src/go/fab/internal/archive/migrate.go:364` — Deferred by user decision (exotic). `git ls-files --others` reports an unreadable (permission-denied) subdirectory only on stderr with exit 0, so a leftover inside it is not detected by the unfinished-migration refusal. Require a complete inventory before staging.
- note — Final review round (cycle 11) findings 1 (fixed-name repair file in the recovery message) and 2 (`validLegacyPath` stricter than `legacyFolders` discovery for non-numeric three-level paths) were fixed after that review and not re-reviewed; the user authorized deferring the remaining exotic findings and proceeding to hydrate and ship.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Legacy conversion is a `--migrate-legacy` flag on `fab change archive`, probed via `--help` | Follows the `fab memory-index --rebuild` migration precedent (2.5.5-to-2.6.0); resolves intake Tentative #14 toward the binary | S:70 R:80 A:80 D:70 |
| 2 | Confident | Restore before the deletion is committed falls back to HEAD | Natural undo path for a staged-only archive; no deleting commit exists yet | S:65 R:85 A:80 D:75 |
| 3 | Confident | Legacy migration also handles flat `archive/<name>/` entries, not just `YYYY/MM` buckets | Current `List` supports both layouts, so user repos may contain both | S:80 R:85 A:85 D:80 |
| 4 | Confident | Memory-index registry keeps a legacy-tree walk as fallback | Un-migrated repos on the new binary must not lose log summaries | S:65 R:85 A:80 D:75 |
| 5 | Certain | fab-kit's own archive tree is not migrated in this change | User: not concerned about this repo; intake Tentative #15 | S:80 R:90 A:85 D:85 |
| 6 | Confident | Generated `log.md` files are left to `fab docs-index`/memory-index regeneration; only seeds and hand-written docs are rewritten | Generated files are overwritten on refresh | S:70 R:90 A:80 D:75 |

| 7 | Confident | Migration records only folders it deletes; skipped legacy folders stay unrecorded until a re-run can delete them | Rework cycle 3 revise-requirements: keeps "every ledger path is recoverable" and removes the R12 scenario conflict with the cycle-1 path rule | S:70 R:85 A:80 D:75 |
| 8 | Confident | Backlog is staged only when worktree == index blob + this mark; otherwise written but left unstaged and reported | Rework cycle 3: one rule covers first run and retries without sweeping unrelated edits into the index | S:65 R:85 A:80 D:70 |
| 9 | Confident | Marker files are removed once no legacy change folders remain, regardless of unrelated files under archive/ | Rework cycle 3: precise trigger; unrelated user files are preserved | S:70 R:85 A:80 D:75 |

9 assumptions (1 certain, 8 confident, 0 tentative).
