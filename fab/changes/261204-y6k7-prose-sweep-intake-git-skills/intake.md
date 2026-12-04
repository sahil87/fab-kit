# Intake: Prose Sweep — Intake and Git Skills

**Change**: 261204-y6k7-prose-sweep-intake-git-skills
**Created**: 2026-12-04

## Origin

> Execute step S3 (Prose sweep: intake and git skills) of the plan at
> `fab/plans/sahil/26-12-03-skill-optimization.md`. Read the whole plan first (Decisions and Rules
> bind you), then implement only the S3 Brief.

One-shot `/fab-new` invocation by the operator. The plan is the binding source: its **Decisions**
table and **Rules for the operator** apply to this change, and only the **S3 Brief** is in scope.
The apply agent MUST read the plan file (`fab/plans/sahil/26-12-03-skill-optimization.md` in the
main checkout `/home/sahil/code/sahil87/fab-kit/`; it also exists in this worktree at the same
relative path) — at minimum § Decisions, § Rules for the operator, and § Briefs → S3.

Dependencies S3 lists (L1, O1) are merged, and so are B1 (`fab resolve --base-branch`, #723), B3
(archive/restore print their own report, #722), R1 (Copilot request removed, #720), C1
(correctness fixes, #731), L2 (#737) and L3 (#738). Line refs in the plan are baseline
(`a6baa207`) refs; the HEAD refs below were re-verified on 2026-12-04 at `ad3d886d` (v2.32.6).

## Why

The plan's third problem: skill prose has drifted and repeated itself — the same rule stated in up
to six places, history fragments, Key Properties tables that restate the body, and hand-written
descriptions of what the binary already prints. Every one of these files is loaded in full each time
its skill runs (`git-pr.md` alone is 25.8 KB and runs on every ship), so redundancy is paid on every
invocation, and duplicated rules drift apart (the owner-or-pointer anti-pattern in
`fab/project/code-quality.md`). S3 is the sweep for the intake and git slice. If skipped, these
skills stay ~30% larger than needed and keep the duplicates that caused the drift C1 just fixed.

Approach: the plan already chose it — a prose-only sweep (Rule 6: **no behaviour change**; a
sentence of uncertain load-bearing status is kept and noted in the PR body), using
`/internal-skill-optimize`'s signals (O1 taught it: same rule repeated in one file, Key Properties
restating the body, dangling pointers, unreachable version-skew fallbacks).

## What Changes

All edits are in `src/kit/skills/` (Rule 5 — never `.claude/skills/` or `.agents/skills/`).
Deployed content cites no `src/go/*`, `docs/memory/*`, `docs/specs/*`, `docs/site/*` path
(Decision: Constitution V). Every moved or trimmed rule keeps exactly one owner; everything else
points at it.

**Files in scope (16)** and their HEAD sizes (bytes):

| File | Bytes | File | Bytes |
|---|---|---|---|
| `_intake.md` | 12,984 | `fab-issue.md` | 8,244 |
| `_srad.md` | 10,814 | `fab-help.md` | 1,341 |
| `fab-new.md` | 10,468 | `fab-discuss.md` | 3,035 |
| `fab-draft.md` | 2,119 | `fab-incognito.md` | 8,474 |
| `fab-clarify.md` | 8,582 | `fab-setup.md` | 23,670 |
| `fab-switch.md` | 4,852 | `git-branch.md` | 8,974 |
| `fab-status.md` | 4,314 | `git-pr.md` | 25,825 |
| `fab-archive.md` | 6,746 | `git-pr-review.md` | 15,503 |

Total 155,945 bytes. Report before/after bytes per file in the PR body.

### 1. Delete Key Properties tables (13 in this slice)

Tables at HEAD: `fab-archive.md:99`, `fab-draft.md:47`, `fab-help.md:35`, `fab-clarify.md:195`,
`fab-incognito.md:136`, `fab-switch.md:124`, `fab-setup.md:407`, `fab-issue.md:139`,
`fab-status.md:79`, `fab-discuss.md:87`, `git-branch.md:227`, `fab-new.md:161`, `git-pr.md:416`.

Rule (O1's signal, `internal-skill-optimize.md` § Key Properties restating the body): for each row,
find the body sentence stating the same fact; a row that has one is deleted. A row with no body
counterpart is a unique fact — fold it into the body first, then drop the table. Known unique rows
named by the plan:

- `fab-archive.md` "Leaves uncommitted changes?" (the dirty-tree disclosure — B3 kept it in the
  skill compressed to one sentence; make sure that sentence survives in the body)
- `fab-issue.md` "Prompts?"
- `fab-discuss.md` / `fab-incognito.md` "Outputs `Next:`?" (their ready-signal ending is what
  `_preamble.md` § Next Steps Convention defers to)

Check every other row too (e.g. `Idempotent?` rows in fab-new/fab-draft/git-pr, `Modifies git
state?`), folding any that the body does not already state.

Follow-on owner-text edits:

- `src/kit/skills/_preamble.md:203` — "unless the skill's own Output or Key Properties section
  defines a different ending" → "unless the skill's own Output section defines a different ending".
  This is the only `_preamble.md` edit (S1 owns the rest of `_preamble.md`). Note: S1-slice skills
  (`fab-continue`, `fab-proceed`, `fab-adopt`) and S4-slice skills still carry Key Properties
  tables — that is fine; this wording change only stops the preamble from naming Key Properties as
  an ending-override site, and no S1/S4 table defines a `Next:` ending (verify with grep before
  editing).

### 2. `git-pr.md` (25.8 KB → ~20 KB target)

**Keep every step number** (Decision: `_pipeline.md` § PR Boundary Procedure points into them):
Steps 0, 0a, 0b, 1, 2, 3, 3a, 3a-bis, 3a-ter, 3b, 3c, 3d, 4a, 4b, 4c, 5. Shorten content only.

Targets (HEAD line refs):

- **3a-bis** (`:180-206`): the numbered list restates its own bash block, and the "Why here, why
  gated" blockquote (`:206`) is rationale — compress to one sentence of present truth (hydrate
  boundary is primary; this is the idempotent backstop for ships that skipped a bracket hydrate).
- **Never hand-merge a generated index** (`git-pr.md:202`, `git-pr-review.md:148`): replace each
  paragraph with a one-line rule plus pointer at `$(fab kit-path)/reference/fkf.md` §5, e.g.
  `> **Never hand-merge a generated index/log** — resolve topic files, re-run \`fab docs-index
  docs/memory\`, take its output wholesale (\`$(fab kit-path)/reference/fkf.md\` §5).` The 3a-ter
  conflict-classification bullet at `:236` keeps pointing at it.
- **3a-ter / 3b lease** (`:208-258`): the lease is explained twice — state it once. Load-bearing,
  MUST survive verbatim in meaning: capture the lease oid **before** `git fetch`; push with the
  explicit `--force-with-lease=<branch>:<oid>`, never the bare flag; the remote-divergence STOP; the
  conflict classification (generated index/log vs others). Rebase and push stay prose (Decision: fab
  runs no mutating git operation).
- **3c** (`:260-324`): drop "exactly as the legacy `{has_fab} = false` path did" (`:285`) and the
  "`fab pr-meta` degrades gracefully on its own…" paragraph (`:287`) — `_cli-fab-pr.md` § fab
  pr-meta owns the degradation behaviour; keep only the caller rule (exit non-zero or empty `META` →
  omit the block).
- **3d** (`:326-346`): restates `_cli-fab-pr.md` § fab pr-sync (`:341` splice mechanics) — reduce to
  the call and a pointer.
- **Detached-HEAD check stated twice**: Step 0 item 4 (`:37`, before Step 0a's mutation, `{has_fab}`
  path) and Step 2 (`:105-108`, covers `{has_fab} = false`). Both guards are load-bearing (different
  paths); state the message and rule once (Step 2 owns it) and have Step 0 point at it in one line.
- Step 1 base resolution (`:84-89`) already uses B1's `fab resolve --base-branch` — keep.
- Key Properties table (`:416`) per §1; the Rules section (`:390`) — drop bullets that restate a step.

### 3. Branch-creation twins: `fab-new.md` Step 11 and `git-branch.md` Step 4

Branch creation stays prose (Decision: no mutating git in fab). Both files carry the same 6-row
first-match-wins table plus context commands and the Record-the-base sub-step.

Brief options: (a) keep `git-branch.md` as owner and trim fab-new's copy to the cases it can hit; or
(b) keep both trimmed twins. Pointing fab-new at `git-branch.md` at runtime is ruled out (costs a
~9 KB read on every `/fab-new`). Decide in apply and state why in the PR body. Leaning (b): fab-new's
rows 1–3 (already active / exists locally / remote-only) are rare but reachable (a backlog
`--change-id` re-creation, a pre-made worktree branch), so deleting them would change behaviour,
which Rule 6 forbids. Trim the prose around the table instead.

Either way:

- Delete the maintainer HTML comments with change IDs: `fab-new.md:93` and `git-branch.md:97`
  (`<!-- Keep this table in sync … 260720-dow0 … -->`). Replace each with a short ID-free sync note
  (e.g. `<!-- Twin of git-branch.md Step 4: keep rows, commands and report strings in sync.
  Divergences: {dirty_count} excludes fab/changes/{name}/; rename-guard probe form; --base is
  git-branch-only. -->`), or move the divergence list into one owner and point at it.
- Base recording: B1 has landed. Branch creation records the **repository default** (the change's
  base is being written, not read), so `fab resolve --default-branch` stays correct at
  `fab-new.md:116` and `git-branch.md:124`; do not swap it for `--base-branch` there. Collapse the
  always-write / write-if-absent prose to the minimum that keeps both bash forms.
- `fab-new.md` Step 11 `{dirty_count}` derivation note: compress to one sentence.

### 4. `fab-setup.md` (23.7 KB)

- Steps 1c/1d describe what `fab sync` prints (the binary prints it itself) — replace with "display
  `fab sync`'s output".
- test_paths marker table repeats Go's `detectTestPaths` — keep only the non-obvious rows: JS/TS,
  .NET, and "never bare `*test*`".
- Next Steps Reference restates `_preamble.md`'s State Table — replace with a pointer.
- Duplicated context-loading text — state once.
- Key Properties per §1.

### 5. `fab-archive.md`, `fab-switch.md`

- Tables documenting what the binary already prints (after B3, `fab change archive`/`restore`
  print a human report; `fab change switch` prints its own summary) — drop the YAML-to-report /
  output-format tables; keep "display stdout" plus the skill-specific additions (archive's
  dirty-tree disclosure in one sentence).
- `fab-switch.md:42` (no-argument listing) vs `:109` (error table: "Read `fab change list`
  (`name:display_stage:display_state:score`)") — make the no-argument flow use `fab change list`
  in one place; remove the duplicate.

### 6. `fab-discuss.md`, `fab-incognito.md`

- Replace the hand stage derivation (`fab-discuss.md:35`, `fab-incognito.md:58`: read
  `.status.yaml` and derive the stage from `progress`) with a binary query. Verified semantics:
  `fab status current-stage <change>` returns the first active/ready stage, else the first pending
  after the last done, else `review-pr` — it **cannot** report a parked `failed` review or a
  complete change. `fab status display-stage <change>` returns `stage:state` with tiers active →
  failed → ready → last done/skipped → first pending (e.g. `ship:done` for a shipped change). Use
  `display-stage` (it preserves the current derivation's `failed` and complete cases); keep the
  `fab resolve --folder --or-none` probe in front. Incognito keeps "do not read `.status.yaml`
  artifacts beyond this" spirit — the query reads no artifacts.
- `fab-incognito.md`: "read-blind, not trace-free" is stated three times (frontmatter description
  `:3`, `:31`, `:80`). Keep the frontmatter description (it is the skill listing) and one body
  statement; drop the third.
- Key Properties per §1 (fold the "Outputs `Next:`?" fact into Output).

### 7. `_srad.md`, `_intake.md`, `fab-issue.md`

- `_srad.md`: the removed Critical Rule is denied three times (re-verify; at HEAD `:39` "No overrides
  … there is no Critical Rule short-circuit", plus the `## Critical Rule` section at `:54` and one
  more) — state the current rule once. Careful: `_intake.md` Step 8 and `_preamble.md` reference
  `_srad.md` § Critical Rule (the promptless-dispatch carve-out) — keep that section heading and
  anchor. The autonomy table restating per-skill postures — reduce to a pointer at each skill's own
  posture or keep only facts not stated in the skills.
- `_intake.md`: the header mode table (`:13-17`) repeats Step 8 — keep one (Step 8 owns the fork;
  the header keeps a one-line parameter statement). Step 6 narrates Go's regex order (`fix →
  refactor → docs → test → ci → chore`) — drop the narration, keep "verify; override only if wrong
  (`set-change-type` marks it explicit)".
- `fab-issue.md`: error rows copying the gate chain — delete rows that restate the gate steps.

### 8. Remaining files

`fab-draft.md`, `fab-clarify.md`, `fab-status.md`, `fab-help.md`, `git-pr-review.md`: run
`/internal-skill-optimize`'s signals over each (Key Properties, repeated rules, dangling pointers,
unreachable fallbacks); apply only prose-only reductions.

### 9. Optional (flag in PR, do not apply)

The 251-byte micro-change anti-trigger sentence in four skill `description`s (fab-new, fab-ff,
fab-fff, fab-proceed — always in the skill listing) could shorten to "Not for micro changes (see
/fab-new)". Three of the four are S1's files and descriptions are model-trigger text; mention it in
the PR body as a follow-up, do not edit.

### 10. Docs sweep (Rule 5)

Prose-only, so memory changes are limited to statements this change makes false:

- `docs/specs/skills.md:193` ("Output or Key Properties section") → "Output section";
  `docs/specs/skills.md:223` (skill body "closes with the two standard tables … Error Handling +
  Key Properties") → Key Properties is optional, only for facts the body does not state (or drop it
  from the standard shape).
- `docs/memory/_shared/context-loading.md:181` — same "Output or Key Properties" wording.
- `docs/memory/pipeline/planning-skills.md:81` — "declared in each skill's Key Properties section
  with an `Idempotent?` row" → where the idempotency fact now lives; `:77` keep-in-sync comment
  description if the twin comment changes shape.
- `docs/memory/pipeline/execution-skills.md:359` (`#### Key Properties` subsection) — check what it
  describes and update.
- `docs/memory/pipeline/change-lifecycle.md:196` — twins "kept in sync via in-file comments"; update
  only if the comments are removed rather than shortened.

Grep `docs/memory docs/specs` for `Key Properties`, `has_fab`, `degrades gracefully` and any other
removed phrase before hydrate; ignore `log.md`, `log.seed.md`, `docs/specs/findings/`.

### Non-goals

- Any Go change; any behaviour change (Rule 6).
- `_preamble.md` beyond the one wording edit (S1), `_pipeline.md`, `fab-continue.md`, `fab-ff.md`,
  `fab-fff.md`, `fab-proceed.md`, `fab-adopt.md` (S1), `_cli-*.md` (S2), docs-*/code-*/internal-*
  skills (S4).
- Renumbering any `git-pr.md` step.
- Editing `reference/fkf.md` (CI-guarded byte copy of `docs/site/fkf.md`).

## Affected Memory

- `pipeline/planning-skills`: (modify) Idempotency now stated in skill bodies, not Key Properties;
  fab-new Step 11 twin sync-comment description
- `pipeline/execution-skills`: (modify) Key Properties references; git-pr prose structure
  references if any sentence describes removed text
- `pipeline/change-lifecycle`: (modify) branch twins' sync mechanism, only if it changes
- `_shared/context-loading`: (modify) Next Steps Convention wording ("Output section" only)

## Impact

- `src/kit/skills/`: the 16 files above plus one line in `_preamble.md`.
- `docs/specs/skills.md` (skill-shape and Next Steps wording).
- Go tests that parse skill text: before editing, grep `src/go` for tests reading
  `src/kit/skills/*.md` (e.g. `clifab_doc_test.go`, `lifecycle_collision_test.go`,
  `config_retired_test.go`, any test asserting skill headings or Key Properties) and run
  `go test ./...` in `src/go/fab` and `src/go/fab-kit` after editing.
- Deployed copies (`.claude/skills/`, `.agents/skills/`) regenerate via `fab sync`; not hand-edited.
- No runtime behaviour, CLI or config change.

## Open Questions

- fab-new Step 11: trimmed twin with all six rows (leaning) vs fab-new trimmed to reachable rows —
  decide in apply with the reason in the PR body.
- `_srad.md` autonomy table: pointer vs keep facts that no skill states — decide per row in apply.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Prose-only: no behaviour, CLI or config change; uncertain sentences are kept and listed in the PR body | Plan Rule 6 is binding | S:95 R:90 A:90 D:95 |
| 2 | Certain | Edit only `src/kit/skills/` (16 files + one `_preamble.md:203` line) and the memory/spec statements it falsifies | Plan Rule 5 and the S3 Brief's file list; S1 owns the rest of `_preamble.md` | S:95 R:85 A:90 D:90 |
| 3 | Certain | Keep every `git-pr.md` step number; shorten content only | Plan Decision "Keep `git-pr.md` step numbers" — `_pipeline.md` points in by number | S:95 R:80 A:95 D:95 |
| 4 | Certain | Branch creation, rebase and push stay skill prose; the lease-before-fetch, explicit `--force-with-lease=<branch>:<oid>`, divergence STOP and conflict classification survive | Plan Decision "fab runs no mutating git operation" and the S3 Brief's keep list | S:95 R:75 A:90 D:95 |
| 5 | Certain | Delete the 13 Key Properties tables, folding unique rows (archive dirty tree, fab-issue prompts, discuss/incognito `Next:` ending) into the body; change `_preamble.md` "Output or Key Properties" → "Output" | S3 Brief, first bullet; O1's Key Properties signal is the test | S:90 R:80 A:85 D:90 |
| 6 | Confident | Keep `fab resolve --default-branch` for base recording in fab-new Step 11 and git-branch Step 4; B1's `--base-branch` stays in git-pr Step 1 only | Branch creation writes the base (repo default); `--base-branch` reads a recorded base that does not exist yet. B1 already landed in git-pr | S:75 R:80 A:80 D:70 |
| 7 | Confident | fab-new Step 11 keeps all six rows as a trimmed twin; git-branch Step 4 stays owner of the shared rationale | Rows 1–3 are rare but reachable (backlog `--change-id` re-creation, pre-made branch); dropping them changes behaviour (Rule 6). Brief leaves the choice to apply | S:55 R:75 A:65 D:45 |
| 8 | Confident | fab-discuss/fab-incognito use `fab status display-stage`, not `current-stage` | Verified in `status.go`: `current-stage` cannot report a parked `failed` stage or a complete change; `display-stage` tiers active→failed→ready→last-done preserve the current derivation | S:70 R:85 A:80 D:65 |
| 9 | Certain | Never-hand-merge becomes a one-line rule + `$(fab kit-path)/reference/fkf.md` §5 pointer in git-pr and git-pr-review | S3 Brief bullet; fkf.md §5 is the owner and is deployed | S:85 R:85 A:85 D:85 |
| 10 | Confident | Do not apply the optional micro-change description shortening; flag it in the PR body | Brief marks it optional/flag; three of four descriptions are S1 files and descriptions are trigger text | S:70 R:90 A:75 D:70 |
| 11 | Confident | Replace change-ID maintainer comments (`fab-new.md:93`, `git-branch.md:97`) with short ID-free sync notes rather than deleting the sync reminder | Brief targets the change IDs; the twin-sync reminder itself prevents drift (owner-or-pointer) | S:70 R:90 A:80 D:70 |
| 12 | Certain | Update `docs/specs/skills.md:193,223`, `_shared/context-loading.md:181`, `pipeline/planning-skills.md:81`, `pipeline/execution-skills.md:359` where they cite Key Properties | Plan Rule 5 sibling sweep; these statements become false | S:80 R:85 A:80 D:75 |

12 assumptions (7 certain, 5 confident, 0 tentative, 0 unresolved).
