# Plan: Prose Sweep — Intake and Git Skills

**Change**: 261204-y6k7-prose-sweep-intake-git-skills
**Intake**: `intake.md`

Binding source: `fab/plans/sahil/26-12-03-skill-optimization.md` § Decisions, § Rules for the
operator, § Briefs → S3. Read those three sections before starting.

## Requirements

### Skills: Prose-only invariant

#### R1: No behaviour change
The sweep MUST NOT change any skill's behaviour. Every command (with its flags and arguments), STOP
condition, error/report string, user-visible output form, step number, section heading that another
file points at, and conditional branch MUST survive (verbatim or with identical meaning). A sentence
whose load-bearing status is uncertain MUST be kept, and SHALL be listed in `## Notes` under
"Kept — uncertain" for the PR body (plan Rule 6). Edits MUST be made only in `src/kit/skills/` (and
the docs named in R12), never in `.claude/skills/` or `.agents/skills/`.

- **GIVEN** any of the 16 S3 files before and after the sweep
- **WHEN** an agent follows the after-version on any input the before-version handled
- **THEN** it runs the same commands, takes the same branches, stops on the same conditions, and
  prints the same report strings

#### R2: No fab-kit-only citations or history narration introduced
Edited text MUST NOT cite `src/go/*`, `docs/memory/*` (outside host convention paths),
`docs/specs/*` or `docs/site/*` (Constitution V), and MUST NOT carry change IDs (`260720-dow0`-style),
PR numbers, or "legacy"/"since"/"removed in" narration. Existing such fragments in edited passages
SHOULD be removed.

- **GIVEN** the diff of `src/kit/skills/`
- **WHEN** grepped for `src/go/`, `docs/specs/`, `docs/site/`, `\b2[56][01][0-9]{3}-[a-z0-9]{4}\b`
- **THEN** no added line matches

### Skills: Key Properties

#### R3: Delete the 13 Key Properties tables, keeping unique facts
The `## Key Properties` sections in `fab-archive.md`, `fab-draft.md`, `fab-help.md`,
`fab-clarify.md`, `fab-incognito.md`, `fab-switch.md`, `fab-setup.md`, `fab-issue.md`,
`fab-status.md`, `fab-discuss.md`, `git-branch.md`, `fab-new.md`, `git-pr.md` MUST be removed
(including their `## Contents` entries). Before removal, each row MUST be checked against the body;
a row whose fact the body does not state MUST be folded into the body (at minimum: fab-archive
"Leaves uncommitted changes?", fab-issue "Prompts?", fab-discuss/fab-incognito "Outputs `Next:`?",
and the `Idempotent?` rows of fab-new, fab-draft, git-pr unless the body already states them).

- **GIVEN** a Key Properties row with no body counterpart
- **WHEN** the table is deleted
- **THEN** the same fact appears in the skill body (Behavior, Output, or Rules)

#### R4: Preamble Next Steps wording
`src/kit/skills/_preamble.md` § Next Steps Convention MUST read "unless the skill's own Output
section defines a different ending" (dropping "or Key Properties"). No other `_preamble.md` edit.

- **GIVEN** `/fab-discuss` or `/fab-incognito` whose ready-signal ending now lives in Output
- **WHEN** the agent applies the Next Steps Convention
- **THEN** the skill's own Output still overrides the State Table `Next:` line

### Skills: git-pr / git-pr-review

#### R5: Trim git-pr.md, keep step numbers and load-bearing git rules
`git-pr.md` MUST keep every step heading and number (0, 0a, 0b, 1, 2, 3, 3a, 3a-bis, 3a-ter, 3b, 3c,
3d, 4a, 4b, 4c, 5). It SHOULD shrink to ≤ ~21,000 bytes (from 25,825) by: compressing 3a-bis's
numbered list that restates its bash block and its "Why here, why gated" blockquote to one
present-truth sentence; stating the lease once across 3a-ter/3b; dropping 3c's "legacy `{has_fab}`"
and "degrades gracefully" passages (`_cli-fab-pr.md` § fab pr-meta owns degradation); reducing 3d
to the call plus a pointer at `_cli-fab-pr.md` § fab pr-sync; stating the detached-HEAD rule and
message once (Step 2 owns it, Step 0 item 4 points at it while keeping its run-before-Step-0a
position); dropping Rules bullets that restate a step. These MUST survive in meaning: the lease oid
is captured **before** `git fetch`; the push uses the explicit `--force-with-lease=<branch>:<oid>`
form, never the bare flag; the remote-divergence STOP; the rebase conflict classification; both
detached-HEAD guard positions; the expected-area untracked guard; PR-state branching.

- **GIVEN** an unpushed branch whose remote moved since the last push
- **WHEN** an agent follows the trimmed 3a-ter/3b
- **THEN** it captures the lease before fetching, STOPs on divergence, and never pushes with a bare
  `--force-with-lease`

- **GIVEN** `{has_fab} = true` on a detached HEAD
- **WHEN** Step 0 runs
- **THEN** it STOPs with the Step 2 message before Step 0a's status mutation

#### R6: Never-hand-merge as a one-line rule + FKF pointer
The never-hand-merge paragraphs at `git-pr.md` 3a-bis and `git-pr-review.md` (the `git pull
--rebase` recovery) MUST each become a one-line rule (resolve topic files, re-run `fab docs-index
docs/memory`, take its output wholesale) plus a pointer at `$(fab kit-path)/reference/fkf.md` §5.
3a-ter's conflict-classification bullet keeps pointing at the 3a-bis rule.

- **GIVEN** a rebase conflict in a generated `docs/memory/**/index.md`
- **WHEN** the agent consults either skill
- **THEN** it resolves topic files only and regenerates the index

### Skills: Branch-creation twins

#### R7: Keep both twins, trimmed, all six rows
`fab-new.md` Step 11 and `git-branch.md` Step 4 MUST both keep all six first-match-wins rows, their
commands and report strings, the rename guard, the dirty-tree note, and the Record-the-base
sub-step (always-write vs write-if-absent, both bash forms). The maintainer HTML comments carrying
change IDs (`fab-new.md` `<!-- Keep this table in sync … 260720-dow0 … -->`, `git-branch.md`
likewise) MUST become short ID-free sync notes listing the three divergences ({dirty_count} excludes
`fab/changes/{name}/` in fab-new; rename-guard probe form; `--base` is git-branch-only). Base
recording MUST keep `fab resolve --default-branch`. Surrounding prose (derivation notes, sub-step
narration) SHOULD be compressed.

- **GIVEN** `/fab-new` run from a disposable local-only `wt create` branch
- **WHEN** Step 11 evaluates the table
- **THEN** row 5 renames the branch, exactly as before

### Skills: Setup, archive, switch, discuss, incognito

#### R8: fab-setup trims
`fab-setup.md` MUST replace 1c/1d prose describing what `fab sync` prints with "display its
output"; reduce the test_paths marker table to the non-obvious rows (JS/TS, .NET, never bare
`*test*`); replace the Next Steps Reference with a pointer at `_preamble.md` § Next Steps
Convention if it restates the State Table; state context loading once.

- **GIVEN** `/fab-setup` on a fresh repo
- **WHEN** it runs `fab sync` and detects test paths
- **THEN** it runs the same commands and writes the same config values as before

#### R9: fab-archive / fab-switch display the binary's own output
`fab-archive.md` and `fab-switch.md` MUST drop tables that document what `fab change
archive`/`restore`/`switch` already print, keeping "display stdout" plus skill-only additions
(archive's dirty-tree disclosure as one sentence). `fab-switch.md`'s no-argument flow MUST use
`fab change list` as its single listing source (removing the duplicate statement between the
no-argument flow and the error table).

- **GIVEN** `/fab-switch` with no argument
- **WHEN** it lists changes
- **THEN** it reads `fab change list` and shows the same numbered list with stage and confidence

#### R10: fab-discuss / fab-incognito stage via `fab status display-stage`
Both skills MUST replace the hand derivation from `.status.yaml` `progress` with `fab status
display-stage <change>` (prints `stage:state`) after the existing `fab resolve --folder --or-none`
probe, preserving the reported cases (in-progress stage, parked `failed` review/review-pr, all
done). `fab-incognito.md`'s "read-blind, not trace-free" MUST be stated once in the body plus the
frontmatter description.

- **GIVEN** an active change whose review is `failed`
- **WHEN** `/fab-discuss` orients
- **THEN** it reports review as failed (display-stage `review:failed`)

### Skills: Helpers and remaining files

#### R11: _srad / _intake / fab-issue and the remaining files
`_srad.md` MUST state the no-override/Critical-Rule position once, keeping the `## Critical Rule`
heading and its promptless-dispatch carve-out (pointed at by `_intake.md` Step 8); its autonomy
table SHOULD drop rows that restate a skill's own posture. `_intake.md` MUST keep one statement of
the questioning-mode fork (Step 8 owns it) and drop Step 6's narration of Go's regex order.
`fab-issue.md` MUST drop error rows that copy the gate chain. `fab-draft.md`, `fab-clarify.md`,
`fab-status.md`, `fab-help.md`, `git-pr-review.md` SHOULD receive `/internal-skill-optimize`'s
signals (repeated rule in one file, dangling pointer, unreachable fallback) with prose-only cuts.

- **GIVEN** `/fab-proceed`'s promptless-defer dispatch
- **WHEN** `_intake.md` Step 8 points at `_srad.md` § Critical Rule
- **THEN** that section still states the carve-out

### Docs: Sibling sweep

#### R12: Specs stay true
`docs/specs/skills.md` MUST drop "or Key Properties" from its Next Steps wording (~:193) and stop
requiring a Key Properties table in the standard skill shape (~:223: Key Properties is optional and
only for facts the body does not state). Grep `docs/specs/` for other statements this change makes
false (excluding `docs/specs/findings/`) and fix them. Memory files are hydrate's (Affected Memory).

- **GIVEN** a reader of `docs/specs/skills.md`
- **WHEN** they look up the standard skill shape
- **THEN** it does not claim every skill closes with a Key Properties table

#### R13: No dangling pointers; tests pass
Every inbound pointer from `src/kit/` into a section or step of an edited file (e.g. `git-pr.md`
Step N, `fab-new.md` Step 11, `_srad.md` § X, `_intake.md` § X, `fab-issue.md`, Key Properties)
MUST still resolve. `go test ./...` MUST pass in `src/go/fab` and `src/go/fab-kit`.

- **GIVEN** the edited tree
- **WHEN** `grep -rn "Key Properties" src/kit/skills` and the inbound-pointer inventory are re-run
- **THEN** no pointer names a removed section, and the Go suites are green

### Non-Goals

- Go changes, CLI changes, config changes — prose-only step (plan Rule 6)
- `_preamble.md` beyond R4; `_pipeline.md`, `_dispatch.md`, `fab-continue.md`, `fab-ff.md`,
  `fab-fff.md`, `fab-proceed.md`, `fab-adopt.md` (S1); `_cli-*.md` (S2); docs-*/code-*/internal-*
  skills (S4)
- Shortening the micro-change sentence in skill `description`s — flagged in the PR body only
- Editing `reference/fkf.md` (CI-guarded byte copy)

### Design Decisions

#### Branch Twins Stay Twins With All Six Rows
**Decision**: Keep `fab-new.md` Step 11 and `git-branch.md` Step 4 as trimmed twins, each with all six rows; replace the change-ID maintainer comments with ID-free sync notes.
**Why**: fab-new's rows 1–3 (already active, exists locally, remote-only) are rare but reachable — a backlog `--change-id` re-creation or a pre-made branch — so dropping them changes behaviour, which the prose-only rule forbids; pointing fab-new at `git-branch.md` costs a ~9 KB read on every `/fab-new`.
**Rejected**: Trimming fab-new to rows 4–6 (behaviour change on the rare paths); a runtime pointer to git-branch (load cost).
*Introduced by*: 261204-y6k7-prose-sweep-intake-git-skills

#### Discuss and Incognito Read the Stage From `display-stage`
**Decision**: Use `fab status display-stage <change>` instead of deriving the stage from `.status.yaml`.
**Why**: `current-stage` returns the first active/ready stage, else the next pending, else `review-pr`, so it cannot report a parked `failed` review or a complete change; `display-stage` tiers active → failed → ready → last done/skipped and keeps both cases.
**Rejected**: `fab status current-stage` (named in the plan brief, loses two cases).
*Introduced by*: 261204-y6k7-prose-sweep-intake-git-skills

## Tasks

### Phase 1: Setup

- [x] T001 Record before-sizes (`wc -c`) of the 16 S3 files in `## Notes`; inventory inbound pointers from `src/kit/` into the S3 files' sections/steps (`grep -rn "fab-new.md\|git-pr.md\|git-branch.md\|git-pr-review.md\|_srad.md\|_intake.md\|fab-setup.md\|fab-archive.md\|fab-switch.md\|fab-issue.md\|fab-clarify.md\|fab-status.md\|fab-discuss.md\|fab-incognito.md\|fab-draft.md\|fab-help.md\|Key Properties" src/kit`) and record the section targets in `## Notes` <!-- R13 -->

### Phase 2: Core Implementation

- [x] T002 Delete the 13 Key Properties sections (and their `## Contents` entries) in `src/kit/skills/{fab-archive,fab-draft,fab-help,fab-clarify,fab-incognito,fab-switch,fab-setup,fab-issue,fab-status,fab-discuss,git-branch,fab-new,git-pr}.md`, folding each row with no body counterpart into the body; edit `src/kit/skills/_preamble.md` Next Steps Convention to "Output section" only <!-- R3, R4 -->
- [x] T003 Trim `src/kit/skills/git-pr.md` per R5 (3a-bis list + rationale, 3a-ter/3b lease once, 3c legacy/degrades passages, 3d pointer, detached-HEAD once, Rules restatements) and make 3a-bis's never-hand-merge a one-line rule + `$(fab kit-path)/reference/fkf.md` §5 pointer; keep every step number <!-- R5, R6 --> <!-- rework: never-hand-merge one-liner dropped the docs/memory qualifier -->
- [x] T004 [P] `src/kit/skills/git-pr-review.md`: never-hand-merge one-liner + FKF §5 pointer; prose-only optimize pass (repeated rules, dangling pointers) <!-- R6, R11 --> <!-- rework: never-hand-merge one-liner dropped the docs/memory qualifier -->
- [x] T005 [P] `src/kit/skills/fab-new.md` Step 11 and `src/kit/skills/git-branch.md` Step 4: ID-free sync notes, compressed derivation/record-the-base prose, all six rows and both bash forms kept, `--default-branch` kept <!-- R7 -->
- [x] T006 [P] `src/kit/skills/fab-setup.md`: 1c/1d → display `fab sync` output; test_paths table → JS/TS, .NET, never bare `*test*`; Next Steps Reference → pointer; single context-loading statement <!-- R8 --> <!-- rework: initialized Next: line lost the <description>/<sources> argument hints -->
- [x] T007 [P] `src/kit/skills/fab-archive.md`, `src/kit/skills/fab-switch.md`: drop binary-output tables, keep display-stdout + archive dirty-tree sentence; fab-switch single `fab change list` source <!-- R9 --> <!-- rework: (should-fix) empty-list message differs between no-argument flow and error table -->
- [x] T008 [P] `src/kit/skills/fab-discuss.md`, `src/kit/skills/fab-incognito.md`: `fab status display-stage` replaces hand derivation; incognito "read-blind, not trace-free" once in body <!-- R10 --> <!-- rework: review-pr:done alone treated as complete; confirm every stage done/skipped -->
- [x] T009 [P] `src/kit/skills/_srad.md`, `src/kit/skills/_intake.md`, `src/kit/skills/fab-issue.md`: Critical Rule stated once (heading + carve-out kept), autonomy-table restatements, header mode table vs Step 8, Step 6 regex narration, fab-issue gate-copy error rows <!-- R11 --> <!-- rework: fab-issue repeats Step 4 rules in the carve-out; _srad restates _pipeline § Stop recovery -->
- [x] T010 [P] `src/kit/skills/{fab-draft,fab-clarify,fab-status,fab-help}.md`: `/internal-skill-optimize` signals, prose-only cuts <!-- R11 --> <!-- rework: fab-draft lost the explicit no fab change switch / no git command prohibition -->

### Phase 3: Integration & Edge Cases

- [x] T011 Update `docs/specs/skills.md` (~:193 Next Steps wording, ~:223 standard skill shape) and any other `docs/specs/` statement made false (excluding `docs/specs/findings/`) <!-- R12 -->
- [x] T012 Re-run T001's inbound-pointer inventory and fix any dangling target; grep the `src/kit/skills` diff for R2's forbidden patterns; run `go test ./...` in `src/go/fab` and `src/go/fab-kit` <!-- R2, R13 -->

### Phase 4: Polish

- [x] T013 Record in `## Notes`: after-sizes table, the "Kept — uncertain" sentence list, the twin decision with its reason, and the optional micro-change description follow-up — for the PR body <!-- R1 -->

## Execution Order

- T002 runs before T003–T010 (it touches most of the same files)
- T012 runs after T002–T011

## Acceptance

### Functional Completeness

- [x] A-001 R1: Every command, flag, STOP condition, report string and step number in the 16 files survives the sweep in meaning; uncertain sentences are kept and listed in `## Notes` <!-- Review: Verified the restored draft command restriction, setup argument hints, and memory conflict rules. Both orientation flows confirm every stage is done or skipped before reporting completion. -->
- [x] A-002 R2: No added line in `src/kit/skills/` cites `src/go/`, `docs/specs/`, `docs/site/`, or a change ID <!-- Review: A zero-context diff scan of added skill lines found no forbidden path or change ID. I also checked the new memory paths against their use as host-project paths. -->
- [x] A-003 R3: None of the 13 files has a `## Key Properties` section or Contents entry; the unique facts (archive dirty tree, fab-issue prompts, discuss/incognito ending, idempotency) appear in the bodies <!-- Review: Compared the 13 deleted tables to the resulting procedures. The archive disclosure, issue prompt cases, ready signals, and guarded re-runs survive. The shared `_intake.md` Step 3 carries the ID-versus-natural-language re-run distinction. -->
- [x] A-004 R4: `_preamble.md` Next Steps Convention says "Output section" with no "Key Properties", and no other `_preamble.md` line changed <!-- Review: Compared `_preamble.md` to the merge base. Its sole change removes “or Key Properties” from the Output exception. -->
- [x] A-005 R5: `git-pr.md` keeps all 16 step headings with unchanged numbers and is ≤ ~21,000 bytes, or `## Notes` explains the shortfall <!-- Review: The 16 step headings match the original numbering. The revised file is 18,250 bytes. -->
- [x] A-006 R6: Both never-hand-merge sites are one-line rules pointing at `$(fab kit-path)/reference/fkf.md` §5 <!-- Review: Each recovery rule names generated memory indexes and logs, resolves topic and seed inputs, and takes the regeneration output wholesale. Both FKF §5 references resolve. -->
- [x] A-007 R7: Both twins carry six rows with identical commands and report strings, ID-free sync notes, and `fab resolve --default-branch` <!-- Review: Compared all six commands and reports after substituting the local branch-name placeholder. Both ID-free notes name the three differences, and both files retain the two base-write forms. -->
- [x] A-008 R8: `fab-setup.md` trims applied without changing any command or written config value <!-- Review: Checked the initialized command list against the preamble and the rendered argument hints against `docs/specs/skills.md`. The rework changes only setup output guidance. -->
- [x] A-009 R9: `fab-archive.md`/`fab-switch.md` no longer restate binary output; fab-switch lists via `fab change list` in one place <!-- Review: Switch uses `fab change list` once. The error table points to the same empty-list message as the no-argument flow. Archive and switch still display the command output. -->
- [x] A-010 R10: `fab-discuss.md` and `fab-incognito.md` use `fab status display-stage`; incognito's read-blind statement appears once in the body <!-- Review: Both skills retain `display-stage`, query `progress-map` for a done or skipped PR review, and require every stage to be terminal before reporting completion. Incognito states its logging policy once in the body. -->
- [x] A-011 R11: `_srad.md` keeps `## Critical Rule` with the carve-out and states the no-override rule once; `_intake.md` and `fab-issue.md` trims applied <!-- Review: Verified the Critical Rule heading, no-override sentence, deferred-row rationale, Step 8 mode fork, and the surviving issue gate and failure messages. -->
- [x] A-012 R12: `docs/specs/skills.md` no longer requires or cites Key Properties as an ending site <!-- Review: Checked the Next Steps wording and the new-skill checklist in `docs/specs/skills.md`, along with the two updated SRAD references. -->

### Behavioral Correctness

- [x] A-013 R5: The lease is captured before `git fetch`, the push uses `--force-with-lease=<branch>:<oid>`, the divergence STOP and conflict classification are intact <!-- Review: Traced Step 3a-ter through 3b. The saved upstream OID precedes fetch. A changed tip stops the rebase, conflict handling retains all three classes, and a rewritten branch uses the explicit saved lease. -->
- [x] A-014 R5: The detached-HEAD STOP still fires before Step 0a on the `{has_fab}` path and at Step 2 on the no-fab path <!-- Review: Step 0 item 4 applies the Step 2 guard to the current branch before 0a. The no-fab path still reaches the same detached-HEAD message at Step 2. -->

### Scenario Coverage

- [x] A-015 R7: Walking fab-new Step 11 for a disposable local-only branch reaches row 5 (rename) with the same report string <!-- Review: With neither target ref present, a disposable non-default branch with empty upstream and a `(none)` rename probe selects row 5 and reports `Branch: {name} (renamed from {old_branch})`. -->
- [x] A-016 R10: For a change with `review: failed`, the new discuss/incognito instruction yields the failed stage <!-- Review: Verified seven isolated status fixtures. Parked failures display `review:failed` and `review-pr:failed`. A pending ship keeps the change incomplete even when PR review is done or skipped. -->

### Edge Cases & Error Handling

- [x] A-017 R13: Every inbound pointer recorded in T001 still resolves to an existing section/step <!-- Review: Re-scanned kit references to the edited skills and removed headings. The recorded external targets resolve, including Step 3a item 1, the twins, shared intake sections, and the Critical Rule carve-out. -->
- [x] A-018 R13: `go test ./...` passes in `src/go/fab` and `src/go/fab-kit` <!-- Review: Re-ran `go test ./...` in `src/go/fab` and `src/go/fab-kit` on the reviewed worktree. Both commands exited 0. -->

### Code Quality

- [x] A-019 Pattern consistency: Edited skills keep the surrounding structure (Contents lists match headings, table formats unchanged) <!-- Review: Checked the edited Contents entries against their headings and inspected the converted branch table, setup tables, and remaining step structure. -->
- [x] A-020 No unnecessary duplication: No rule trimmed here is restated elsewhere in the same file <!-- Review: Step 4 owns issue-selection and confirmation prompts. It points promptless callers to the Autonomous Carve-Out, which retains the exact deferral report. -->
- [x] A-021 Owner-or-pointer: Each trimmed rule has exactly one owner; other sites point at it (`fab/project/code-quality.md` § Anti-Patterns) <!-- Review: `_srad.md` now points directly to `_pipeline.md` § Stop. That section owns recovery after the rework cap, including the change-qualified intake reset. -->
- [x] A-022 Canonical source only: No edit under `.claude/skills/` or `.agents/skills/` <!-- Review: The merge-base diff and untracked-file list contain no deployed skill edits. -->

## Notes

### File sizes

| Skill | Before (bytes) | After (bytes) |
|---|---:|---:|
| `_intake.md` | 12,984 | 12,139 |
| `_srad.md` | 10,814 | 9,220 |
| `fab-new.md` | 10,468 | 8,573 |
| `fab-draft.md` | 2,119 | 1,197 |
| `fab-clarify.md` | 8,582 | 7,551 |
| `fab-switch.md` | 4,852 | 2,969 |
| `fab-status.md` | 4,314 | 3,799 |
| `fab-archive.md` | 6,746 | 5,088 |
| `fab-issue.md` | 8,244 | 6,865 |
| `fab-help.md` | 1,341 | 754 |
| `fab-discuss.md` | 3,035 | 2,439 |
| `fab-incognito.md` | 8,474 | 7,590 |
| `fab-setup.md` | 23,670 | 20,613 |
| `git-branch.md` | 8,974 | 6,774 |
| `git-pr.md` | 25,825 | 18,250 |
| `git-pr-review.md` | 15,503 | 13,998 |
| **Total** | **155,945** | **127,819** |

The 16 files are 28,126 bytes smaller (18.0%). The single `_preamble.md` wording edit is outside this total.

### Inbound section and step targets

| Target | Callers |
|---|---|
| `git-pr.md` Steps 0 item 4, 0b, 1, 2, 3a, 3a-bis, 3a-ter, 3b, 3c, and § Rules | `_pipeline.md` |
| `git-pr.md` Step 3a item 1 | `_review.md`, `fab-adopt.md` |
| `fab-new.md` Steps -1 and 11 | `fab-proceed.md`, `git-branch.md` |
| `git-branch.md` Step 4 | `fab-new.md` |
| `_intake.md` §§ Pre-flight, Arguments, Output, Error Handling | `fab-new.md`, `fab-draft.md` |
| `_intake.md` Create-Intake Procedure, Intake Generation Procedure, Steps 0 and 7 | `fab-proceed.md`, `fab-continue.md`, `fab-issue.md`, `_preamble.md` |
| `_srad.md` §§ SRAD Scoring, Critical Rule, Assumptions Summary Block | `fab-clarify.md`, `_intake.md`, `fab-proceed.md`, `_preamble.md`, `_generation.md` |
| `fab-clarify.md` Step 2 in Suggest Mode | `_preamble.md` |
| `fab-archive.md` § Key Properties | Local archive-mode range statement and Contents entry only |

The other removed Key Properties headings had only local Contents entries or no links. Code dedupe and code reorg already define their endings in their output prose. `fab-issue.md` and the historical migration pointer to `fab-setup.md` are whole-file references.

### Branch twins

Keep all six cases in both skills. Re-created backlog changes and pre-made worktree branches can still hit the first three cases. A pointer from `fab-new` to `git-branch` would add a read on every invocation. The two tables carry the same commands and reports, and the sync notes call out the dirty-count, rename-probe, and `--base` differences. Walking the disposable local-only case reaches row 5 and keeps `Branch: {name} (renamed from {old_branch})`.

### Kept — uncertain

- `fab-setup.md` Config Create Mode keeps “when the installed fab-go predates that subcommand, `fab init` fails with an error telling the user to upgrade fab-go.” This version-skew error can matter when the skill and binary are loaded separately. The compact Go, Python, and JVM fallback patterns also stay because an existing config that enters create mode can have a missing or incomplete seed.
- `fab-clarify.md` keeps the missing-intake STOP in the stage guard as well as Step 1. The guard covers an early exit before Suggest Mode.
- `_srad.md` keeps `/fab-continue`'s Key Decisions block requirement. The caller asks for the Assumptions summary without naming that block.
- `git-pr.md` Step 4c keeps the condition “If Step 4a successfully recorded a PR URL (`{has_fab}` is true and `fab status add-pr` ran).” Tightening either part could change retry behaviour.

### Verification and follow-up

- `go test ./...` passed in both `src/go/fab` and `src/go/fab-kit`. The stage tests cover parked review failures. The scope, Contents, inbound targets, explicit lease, report strings, and forbidden-pattern checks passed.
- Rework cycle 1 checked seven isolated status fixtures with `display-stage` and the conditional `progress-map` check. When ship was pending, a done or skipped PR review did not count as complete. All-terminal changes counted as complete, and ongoing apply and parked review failures retained their display states. Both Go suites passed again after rework.
- Hydrate should reconcile the Key Properties and ready-signal references in `_shared/context-loading.md`, `pipeline/planning-skills.md`, and `pipeline/execution-skills.md` with the edited skill bodies and shared intake procedure.
- Optional PR follow-up. Consider shortening the micro-change anti-trigger sentence in the four skill descriptions to “Not for micro changes (see /fab-new).” The current trigger text was preserved for this sweep.

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None. Rework removed both previously identified passages.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Prose-only; uncertain sentences kept and listed | Plan Rule 6 | S:95 R:90 A:90 D:95 |
| 2 | Confident | Branch twins keep all six rows, trimmed, with ID-free sync notes | Rows 1–3 reachable on rare paths; Rule 6 forbids dropping them; runtime pointer costs a 9 KB read | S:65 R:80 A:75 D:60 |
| 3 | Confident | `fab status display-stage` replaces hand derivation in discuss/incognito | `current-stage` cannot report failed or complete (verified in `status.go`) | S:70 R:85 A:80 D:70 |
| 4 | Confident | git-pr size target is a SHOULD (≤ ~21 KB); shortfall explained in Notes rather than cutting load-bearing text | Plan target "~20 KB" is approximate; Rule 6 outranks it | S:70 R:90 A:80 D:70 |
| 5 | Certain | Memory files are left to hydrate; apply updates `docs/specs/` only | Hydrate owns `docs/memory/`; specs are swept up front (Rule 5) | S:85 R:85 A:85 D:85 |
| 6 | Confident | Key Properties tables removed in a dedicated first task before per-file trims | Avoids re-editing the same file regions twice and keeps the fold-in check systematic | S:70 R:90 A:80 D:70 |

6 assumptions (2 certain, 4 confident, 0 tentative).
