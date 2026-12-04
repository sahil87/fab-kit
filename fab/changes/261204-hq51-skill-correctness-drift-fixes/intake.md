# Intake: Skill Correctness Fixes (Drift, Dead Code, Contradictions)

**Change**: 261204-hq51-skill-correctness-drift-fixes
**Created**: 2026-12-04

## Origin

> Execute step C1 (Correctness fixes (drift, dead code, contradictions)) of the plan at
> `/home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md`. Read the whole
> plan first (Decisions and Rules bind you), then implement only the C1 Brief.

One-shot `/fab-new` invocation by the operator executing the skill-optimization plan. The plan is the
output of a 2026-12-03 audit of all 39 files in `src/kit/skills/` in which every command, flag and
config key was checked against a binary built from source. C1 is the third step of that plan (after
P1 "continue the review worker" and P2 "hydrate in the apply worker", both merged; P2 is #728).
C1 is one fab change: 32 point fixes, no restructuring.

The plan file lives in the main checkout only (it is not in this worktree), so **this intake restates
everything from the plan that binds the change**. The plan path above is an optional cross-reference.

The plan's line references are baseline (`a6baa207`, v2.32.3). During intake every one of the 32
items was re-verified against HEAD (`f27afcf3`, v2.32.4); **the line numbers in this intake are HEAD
line numbers**. Re-check them before editing — they shift as you edit a file.

### Binding decisions and rules carried over from the plan

- **No restructuring.** C1 fixes defects in place. Moving dispatch machinery out of `_preamble.md`
  (L1), splitting `_generation.md` (L2) or `_cli-fab.md` (L3), and the prose sweeps (S1–S4) are
  separate, later changes. Do not start them here.
- **Rule 6 — no behaviour change beyond what an item names.** C1 is listed with the prose-only steps.
  If you find a sentence you are unsure is load-bearing, keep it and note it in the PR body.
- **Rule 5 — canonical source only.** Edit `src/kit/skills/`, never `.claude/skills/` or
  `.agents/skills/`. A step that changes a skill's behaviour sweeps its memory file and the aggregate
  specs (`docs/specs/skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`,
  `stage-models.md`) up front (`fab/project/code-quality.md` § Sibling Sweeps).
- **Owner-or-pointer holds.** Every rule moved or trimmed keeps exactly one owner; everything else
  points at it (`fab/project/code-quality.md` § Anti-Patterns).
- **Deployed content cites no fab-kit-only path.** No `src/go/*`, `docs/memory/*`, `docs/specs/*` or
  `docs/site/*` citation in `src/kit/**` (Constitution V). When a fix needs a fact that lives in Go,
  restate the behaviour; do not cite the file.
- **Keep `git-pr.md` step numbers.** Shorten or correct the content of Steps 0, 0b, 1, 2, 3a, 3a-bis,
  3a-ter, 3b, 3c, 3d, 4b, 4c; never renumber them. `_pipeline.md` § PR Boundary Procedure points into
  them by number.
- **fab runs no mutating git operation** — not relevant to any C1 item, but do not introduce one.
- **Doc-versus-binary checks use the right binary.** `fab/.fab-version` pins this repo's `fab` (2.32.4,
  which equals HEAD's release). If `src/go` has moved past the pin when you apply, build from source
  (`go build -o <scratch>/fab ./src/go/fab/cmd/fab`) and check against that binary.
- **No Go change.** C1 changes no `.go` file. G1 (small Go fixes) is a separate change.

## Why

The skill corpus has drifted from the binary and from itself. The audit found 13 doc-versus-binary
drift items plus a dozen dead or contradictory instructions. They cost real work today:

1. **Agents follow instructions that cannot work.** `/git-pr-review` writes
   `stage_metrics."review-pr".phase` with `yq`, a tool not in its `allowed-tools`, into a struct that
   has no such field, so the next `fab status` write erases it. `/git-pr` and `/git-pr-review` run
   `fab …` commands their `allowed-tools` do not grant. `_cli-agents.md` names `gig clis ls`, which
   does not exist.
2. **Pointers send readers to text that is not there.** Six skills point at `_cli-fab` § fab
   docs-index for first-run adoption semantics it never describes. `_preamble.md` says the seven
   change types are enumerated in `_cli-fab.md` § fab score; they are not. `fab-draft.md` points at
   `fab-new.md`'s Output block, a file `/fab-draft` never loads.
3. **Two files state contradictory rules.** `_preamble.md` says sub-skills are never run through the
   Skill tool while `fab-proceed.md` deliberately hands off to `/fab-fff` that way. `fab-adopt.md`
   dispatches ship without the `fab dispatch resolve` step `_preamble.md` requires of every
   post-intake stage.
4. **Deployed files cite fab-kit-only paths**, which Constitution V forbids (`status.go:627` and
   friends in `_pipeline.md`; the line numbers are also already wrong).

If this is not fixed first, the later plan steps (L1–L3, S1–S4) move and compress text that is
wrong, and reviewers cannot tell a deliberate cut from a pre-existing defect. Fixing correctness
before restructuring keeps each later diff reviewable as "text moved" or "text shortened".

One change rather than 32 micro-changes: each item is a one-spot edit, but together they touch the
same handful of files that L1–S4 will rewrite, and several need the same memory/spec sweep.

## What Changes

All paths are under `src/kit/skills/` unless they start with `docs/`. Every item names where the
truth is. "Verified" means checked at HEAD during intake.

### Group A — delete dead or unsupported surfaces

**#1 — `git-pr-review.md:210-224` — delete § Phase Sub-State Tracking.**
The section writes `stage_metrics."review-pr".phase` and `.reviewer` with `yq -i`. Verified: Go
`StageMetric` has exactly four fields (`started_at`, `driver`, `iterations`, `completed_at`), so any
later `fab status` write drops the two extra keys; and `yq` is not in the skill's `allowed-tools`
(`Bash(git:*), Bash(gh:*), Bash(command:*)`). Delete the whole section (heading through the
`reviewer` paragraph) and remove it from the file's `## Contents` list if listed. Grep the rest of
the file for `phase` references that depended on it (e.g. a step saying "update phase to …") and
remove those too. Sweep: `docs/specs/hooks.md:54` ("One skill still writes status YAML directly via
`yq` …"), `docs/specs/templates.md:73` ("`/git-pr-review` additionally writes `review-pr`
`phase`/`reviewer` sub-state"), `docs/memory/pipeline/change-lifecycle.md` (~line 76, the
`stage_metrics` description) and `docs/memory/pipeline/execution-skills.md` (~line 57) — rewrite each
to present truth: no skill writes `.status.yaml` directly; `stage_metrics` carries only the four
fields.

**#20 — `_generation.md:92-96` and `:61-62` — delete legacy ingestion notes.**
Delete the "Legacy `spec.md` ingestion (one-release back-compat)" bullet (lines 92–96, through
"Do not move spec.md's `## Assumptions` table.") and the trailing clause of the Plan Generation
blockquote "in-flight migrations preserve legacy `CHK-NNN` IDs verbatim (handled by the migration,
not this procedure)" (lines 61–62). Keep the sentence that newly generated plans use `R#`, `T{NNN}`,
`A-{NNN}`. Sweep `docs/memory/pipeline/planning-skills.md` and `execution-skills.md` for
"spec.md ingestion".

**#21 — `fab-clarify.md:186-211` and `_preamble.md:267-269` — delete the `[AUTO-MODE]` protocol and
Auto Mode.**
Verified: grep finds `[AUTO-MODE]` only in `fab-clarify.md` and the `_preamble.md` pointer; no skill
invokes another with the prefix (the file's own "Currently Applicable" subsection says so). Delete:

- `fab-clarify.md` § Skill Invocation Protocol and § Auto Mode (from the `## Skill Invocation
  Protocol` heading through the end of `## Auto Mode`), their two entries in `## Contents`
  (line ~20), and every remaining reference to a second mode: line ~28 ("has two modes"), line ~180
  ("in both Suggest Mode and Auto Mode"), line ~205. After the edit `/fab-clarify` has one mode; keep
  the name "Suggest Mode" only where a heading or another file still points at it by name
  (`_preamble.md:582` "Step 2, Suggest Mode").
- `_preamble.md` § Skill Invocation Protocol (pointer) (lines 267–269) and its `## Contents` entry
  (line 23). In § Subagent Dispatch, dispatch-pattern item 2 (line 282) uses "Auto Mode" as an
  example section name — replace the example (`e.g., "Apply Behavior", "Review Behavior"`).
- `_preamble.md:576` "`/fab-clarify` re-persists it after resolving assumptions in both modes" →
  drop "in both modes".
- `_srad.md:96` "`/fab-clarify` (suggest + auto modes)" → "`/fab-clarify`".

**This reverses a recorded decision**, so memory is rewritten, not appended to:
`docs/memory/pipeline/clarify.md` (requirements at lines ~17–20, § Auto Mode ~71–87, § Auto Mode
Exclusion ~115–117, Design Decisions "Mode Selection by `[AUTO-MODE]` Prefix" ~139–143 and
"`[AUTO-MODE]` Protocol Co-located with Its Sole Referencer" ~145–148, whose **Rejected** lists
"Deleting the protocol and fab-clarify's Auto Mode (user decision …)"), and
`docs/memory/_shared/context-loading.md` (~255–257, **Rejected**: "Deleting the dormant
`[AUTO-MODE]`/Auto-Mode pair (user chose move-over-delete …)"), and
`docs/memory/pipeline/planning-skills.md` (~271–273 § Auto Mode, ~330–333 decision). Present truth
after this change: `/fab-clarify` is interactive-only; the dormant protocol and mode were deleted
because nothing called them (plan decision 2026-12-03, superseding the earlier move-over-delete
choice). Move "delete" out of **Rejected** and record "keep a dormant machine-readable mode for
future use" there instead. Also `docs/memory/pipeline/clarify.md` frontmatter `description:`
("dual modes (suggest/auto)") — the generated `docs/memory/pipeline/index.md` row follows it on
`fab docs-index docs/memory`. Specs: `docs/specs/glossary.md:139` (the **[AUTO-MODE]** entry —
remove), `docs/specs/skills.md:758-766` (the `/fab-clarify` flow's `[AUTO-MODE] invocation` /
`AUTO MODE (machine-readable)` branch — remove), `docs/specs/srad.md:98` ("suggest and auto modes").
Leave `docs/specs/srad-v1.md` (superseded, historical) and everything under `docs/specs/findings/`.

**#25 — `fab-incognito.md:46` and `:57` — drop stale sizes.**
Line 46 "six partials, roughly 120 KB together" and line 57 "every deployed skill together is
~834 KB against the ~36 KB always-load layer …": remove the numbers, keep the reasoning (process
helpers are the primary payload; skill bodies and CLI references are loaded on demand because they
are large). Check the Output/ready-signal block (~line 104) for a size figure too.

### Group B — fix doc-versus-binary drift

**#2 — `_pipeline.md:185-193` — cycle-count invariant cites Go internals.**
The "Cycle-count invariant" blockquote (line 185), the "Baseline convention" paragraph (187), item 1
(191) and item 3 (193) cite `prmeta.go` `reviewCell`, `status.go:627` (twice), `status.go:646–660`
(twice), "do NOT change `internal/status`" and the test name
`TestStageMetrics_IterationsAccumulateAcrossReworkCycles`. The increment is no longer at that line,
and Constitution V forbids the citations. Keep the rule only:

- `stage_metrics.review.iterations` is what `fab pr-meta` renders as "{N} cycle(s)".
- It advances on exactly one event: a review transition to `active`.
- `reset apply` cascades review → `pending`, which preserves the counter.
- So each rework cycle MUST drive exactly one review `→ active` re-entry, via item 3's
  `fab status finish <change> apply`, every cycle, even after a trivial fix; never `reset review`.
- Baseline: `iterations` = the initial review entry plus one per rework cycle, so an initial fail
  plus 2 rework cycles renders "3 cycles", never "1 cycle".

Drop the Go file names, line numbers and test name; keep the behaviour statements. This is a good
place to shorten, but do not drop any of the five facts above. Line 161 (§ Light Lane) refers to "the
review cycle-count invariant in § Auto-Rework Loop" — the pointer stays valid.

**#3 and #4 — `_cli-fab.md:403`, `:418`, `:459` — `fab config` leftovers.**
Verified: `grep -r tool-default src/go` is empty; the empty-value refusal names only
`fab config unset`.

- Line 403: delete "Model keys accept the reserved `tool-default` value as an ordinary non-empty
  override." and "For a key ending in `.model`, that refusal also names
  `fab config set <key> tool-default` as the way to request the tool's own default model; other keys
  keep the unset-only guidance." The surviving text says an empty value is refused and names
  `fab config unset`. Also delete the tail "; opaque CLI names remain supported through quoted YAML
  mapping keys" (`clis:`-era).
- Line 418: delete ", and CLI names resolve CLI-neutrally".
- Line 459: delete the parenthetical "(including project-fence-demoted CLI machinery)".

**#5 — `_cli-fab.md:310` — "Full schema coverage" omits two keys.**
The skill-consumed key list reads `project.*`, `source_paths`, `test_paths`, `true_impact_exclude`,
`checklist.extra_categories`, the five `dispatch.*` keys, `stage_hooks.*`. Add
`consolidate.detectors` and `docs_index.roots` (both are in this repo's own generated config
reference / `fab config explain`). Confirm against `fab config explain` output before writing.

**#6 — undocumented flags.** Verified from `--help`:

```
fab-kit sync   --project   Run project sync scripts only
               --shim      Run shim steps only (prerequisites, version guard, cache, scaffold, direnv)
fab-kit update --skip-brew-update   Skip the brew update tap-metadata refresh (still runs brew info + brew upgrade)
fab dispatch logs --tail int        Print only the last N lines (0 = all)
```

Document `fab sync --shim`, `fab sync --project` and `fab update --skip-brew-update` in `_cli-fab.md`
with the workspace commands (the exit-semantics table at ~lines 56–67 has the `sync` row at 65; add
an `update` mention where the table or its surrounding text covers it). Document that
`fab dispatch logs --tail 0` means all lines in `_cli-fab-pane.md:336-338` (§ logs). Keep the
"router dispatching workspace commands (`init`, `upgrade-repo`, `sync`, `update`, `doctor`,
`migrations-status`)" sentence at `_cli-fab.md:44` byte-intact — Go tests parse it
(`clifab_doc_test.go`, `lifecycle_collision_test.go`).

**#7 — `_cli-agents.md:158` — `gig clis ls` does not exist.**
Verified: `gig clis` lists; its only subcommand is `show`. Replace `gig clis ls` with `gig clis`.

**#8 — `_cli-agents.md:198` and `:217` — agy/kimi stdin delivery.**
Both rows say the built-in `run` nests `sh -c '… -p "$(cat)"'`. Verified with `gig clis show agy`
and `gig clis show kimi`: gig ships a bare `run` argv plus `prompt: flag:-p`:

```yaml
# gig clis show agy
run:
  - agy
  - --dangerously-skip-permissions
  - --print-timeout
  - 120m
  - --model
  - '{model}'
prompt: flag:-p
```

So gig declares that the prompt is passed with `-p` as an argument, and fab adds `-p "$(cat)"` in
its own wrap when it composes the headless command. Rewrite the two cells to say that: `-p` takes
the prompt as an argument and ignores stdin (the observed quirk, keep it); gig's definition records
this as `prompt: flag:-p`; fab's composed command supplies the prompt as `-p "$(cat)"` inside its own
shell wrap. Do not claim gig's `run` is itself nested. Confirm the exact form fab composes with
`fab dispatch resolve <stage> --cli agy -o yaml` (or the source-built equivalent) and describe what
that prints.

**#16 — `fab-new.md:166` — Output shows `cover: {cover}`.**
Coverage was dropped from scoring. Change
`Confidence: {score} / 5.0 ({N} decisions, cover: {cover})` to
`Confidence: {score} / 5.0 ({N} decisions)`, matching `_intake.md` Step 7. (This line moves into
`_intake.md` under #17 — apply the fix to wherever the block ends up.)

**#23 — `fab-status.md` — glyph table and a wrong citation.**
Verified Go `ProgressLine`: `done` prints the bare stage name, `active` → `⏳`, `ready` → `◷`,
`failed` → `✗`, `skipped` → `⏭`, `pending` is omitted, and a trailing `✓` is appended when nothing
is active or pending. The skill's table (~lines 52–59) shows active as `●` while claiming to match
Go. Change the active glyph to `⏳` and make the "(matches Go `ProgressLine`)" note true: it applies
to active, ready, failed and skipped; `✓` for done and `○` for pending are this skill's own table
glyphs. Do not cite a Go symbol as an authority — say "the same glyphs `fab status progress-line`
prints" or equivalent. Line 28 says "as noted in `_preamble.md`, status is exempt from the 'Always
Load' requirement"; `_preamble.md` § Context Loading §1 deliberately enumerates no exempt skills (the
skill file's own Context Loading section is the override). Reword line 28 so the skill declares its
own override: it loads neither `config.yaml` nor `constitution.md`, which `_preamble.md` § Context
Loading §1 permits a skill to declare. Sweep `docs/specs/skills.md` (`/fab-status` section) and
`docs/memory/pipeline/change-lifecycle.md` (~line 245) for the `●` glyph.

**#32 — `_cli-fab-pane.md:340` — logs hint quoting.**
The doc quotes the pane-dispatch message as ending `read it with 'fab pane capture <pane>'`; the
binary prints backticks: ``read it with `fab pane capture <pane>` ``. Match the binary (use a
double-backtick code span so the inner backticks render). Check the same paragraph's
`server`-carrying variant for the same quoting.

### Group C — fix dangling or wrong pointers

**#9 — `_preamble.md:571` — change types "enumerated in `_cli-fab.md` § fab score".**
They are not. List the seven names — `feat`, `fix`, `refactor`, `docs`, `test`, `ci`, `chore` — in
`_cli-fab.md` § fab status, in the `set-change-type` row (line 124), and retarget the preamble
sentence to "`_cli-fab.md` § fab status (`set-change-type`)".

**#10 — `fab-proceed.md:176` — wrong owner for deferred-Unresolved gate penalties.**
"deferred Unresolved rows penalize the gate per `_preamble.md` § Confidence Scoring" — that section
does not say it. The statement lives in `_srad.md` § Critical Rule, promptless-dispatch carve-out
("A deferred row blocks by itself only below 20; at 20 or above it still adds penalty …"), which
line 174 of the same file already cites; the penalty curve itself is in `_cli-fab.md` § fab score.
Retarget to `_srad.md` § Critical Rule (promptless-dispatch carve-out).

**#15 — six pointers to a missing sentence.**
`docs-hydrate-memory.md:39` and `:197`, `docs-reorg-memory.md:78`, `docs-distill-memory.md:209`,
`fab-continue.md:220`, and `docs-reorg-specs.md` Human-Curated Spec Rules rule 1 (~line 29) send
readers to `_cli-fab` § fab docs-index for first-run adoption semantics. Add one sentence there
(near the manual-block paragraph, `_cli-fab.md` ~lines 694–703) and leave the six pointers as they
are. Verified behaviour (source, tests, and a scratch-repo run during intake):

> On the first run over a hand-written index (one with table rows or structural headings and no
> generated marker), the generator imports the existing rows, descriptions, custom sections and
> surrounding prose into the manual block as its seed, so nothing is lost and `--check` reports
> benign drift (exit 1), not a loss. Exit 2 arises only afterwards, when something a generated index
> already carried would disappear.

Scratch-repo evidence: a hand-written `docs/memory/index.md` with a custom `### Apps` grouping, a
struck-through row for a removed folder, and a topic file with no `description:` gave
`{"tier": 1, "drift": true, "losses": [], "warnings": [{"kind": "missing-description", …}]}`,
exit 1.

**#22 — `_srad.md:11-13`, `:96`; `_preamble.md:555` — hand-written `_srad` consumer lists.**
All three enumerate "`fab-new`, `fab-draft`, `fab-continue`, `fab-ff`, `fab-fff`, `fab-clarify`".
Verified `helpers:` declarations of `_srad`: `fab-new`, `fab-draft`, `fab-continue`, `fab-ff`,
`fab-fff`, `fab-clarify`, `fab-adopt`, `fab-incognito`, `code-dedupe`, `code-reorg`. Replace each
enumeration with "the skills that declare `_srad` in their `helpers:` list" (no names). Line 96's
"Placed by" cell becomes "Skills that declare `_srad`". Do not change who declares it.
Sweep `docs/specs/srad.md:98` and `docs/memory/_shared/context-loading.md` for the same list.

**#27 — `docs-distill-memory.md:176` and `:318` — "Constitution III".**
A deployed skill runs in host repos whose constitution has no such article. Replace
"(idempotency — Constitution III)" / "(Constitution III)" with "a fab-kit design principle", the
wording `docs-hydrate-memory.md:212` and `docs-reorg-memory.md:229` already use.

**#28 — `internal-consistency-check.md:25` — "Task tool … thoroughness:".**
"Spawn **three parallel agents** (Task tool, subagent_type: `Explore`, thoroughness: `very
thorough`)" → the tool is the Agent tool, and thoroughness is not a parameter. Reword:
"(Agent tool, `subagent_type: Explore`; ask for a very thorough search in each prompt)".

### Group D — resolve contradictions

**#11 — `_preamble.md:275` versus `fab-proceed.md:207`.**
Preamble § Subagent Dispatch: sub-skills are dispatched "using the Agent tool … — never the Skill
tool". `fab-proceed.md:207`: "The final `/fab-fff` invocation is NOT dispatched as a subagent — it is
invoked via the Skill tool in the current context." Both are intended. Add the exception to the
preamble rule: never the Skill tool, **except a terminal hand-off** — the last thing a skill does,
after which it has no pipeline context left to preserve (`/fab-proceed` → `/fab-fff`). One clause;
do not restate fab-proceed's rationale.

**#12 — `fab-adopt.md:129` (Step 5 — Ship) — dispatches ship without resolving.**
`_preamble.md:329` requires `fab dispatch resolve <stage> -o yaml` before every post-intake
dispatched stage. Step 5 says only "Dispatch `/git-pr {name}` … after the existing-record check in
`_preamble.md` § CLI-Adapter Dispatch". Add the resolve step in the form its twin uses
(`fab-fff.md:62`): run `fab dispatch resolve ship -o yaml`, surface the resolved YAML, branch on
`dispatch:` presence per `_preamble.md` § Per-Stage Model Resolution / § CLI-Adapter Dispatch. Keep
it a pointer plus the command; do not copy the surfacing rule's field list if a pointer carries it.
(The shared "self-managed stage dispatch" section the plan mentions is created by L1, not here.)

**#30 — `_pipeline.md:75` versus `:249` — two "Intake not found" strings.**
Line 75: `Intake not found. Run /fab-new to create the intake first.` Line 249 (Shared Error
Handling): `Intake not found. Run /fab-new first.` Use one string — the line-75 form — in both, or
make the error-table row point at the prerequisite instead of restating it. (`fab-continue.md:246`
has its own, different message for its own path; leave it.)

**#31 — `fab-adopt.md:188` versus Step 0 `:86`.**
Step 0 item 4 STOPs with `No diff against {base_branch} — nothing to adopt.`; the Error Handling
row at 188 reads "Empty diff against default branch | STOP: "No diff against {default_branch} —
nothing to adopt."". Step 0 is right (the diff base is the PR's real base, which may not be the
default branch). Align row 188: condition "Empty diff against the selected base", message
`{base_branch}`. Row 184 ("Cannot adopt from the default branch ({default_branch}).") is correct
and stays.

**#29 — `code-dedupe.md:72-78` versus `code-reorg.md` — command logging.**
`code-dedupe.md` has a `## Command Logging` section (`fab log command "code-dedupe"`);
its twin `code-reorg.md` has none. Pick one and apply to both. **Decision: remove the section from
`code-dedupe.md`** (and its `## Contents` entry). Reasons: neither skill operates on a change
(dedupe's own text says "There is no active change at this point"), so the call can only append a
sweep to whatever unrelated change happens to be active; none of the other read-only sweep skills
(`docs-reorg-*`, `docs-distill-memory`, `internal-*`) log; and removing is the smaller surface.
Sweep `docs/memory/pipeline/code-dedupe.md` and `docs/specs/skills.md` for a statement that
`/code-dedupe` logs its invocation.

### Group E — stale framing and wording

**#14 — "pre-fab-kit tree" compatibility path is stale.**
Where: `docs-reorg-memory.md:70-92` (Step 1 "Compatibility detection (pre-fab-kit tree)"),
`:134-149` (Step 3 "Compatibility report", including the report heading
`## Compatibility (pre-fab-kit memory tree detected)`), `:223-237` (Step 5 "Compatibility
orchestration (when Step 1 found a pre-fab-kit divergence)"), plus `:263`, `:274`, `:331-332`;
`docs-hydrate-memory.md:31`, `:61`, `:195-223` (Backfill mode: "migrates an **existing**
hand-curated `docs/memory/` tree (typically pre-fab-kit)", "a pre-fab-kit `index.md`").

The framing says a hand-curated tree that predates fab-kit trips exit 2 and needs a compatibility
migration. That is no longer how the binary behaves (see #15): a hand-written index is seed-imported
on first run and reports tier 1. Exit 2 now means a loss **after** adoption — a description, a
tombstone row or a custom grouping that an already-generated index carried would be dropped.

Reframe as **exit-2 remediation**. The mechanism does not change: the same
`fab docs-index docs/memory --check --json` call, the same `losses[]` categories (`description`,
`tombstone`, `grouping`), the same approval gate, the same strict order (relocate tombstones to
`docs/memory/_shared/removed-domains.md` → dispatch `/docs-hydrate-memory` backfill, defer-regen →
regenerate once), the same decline-means-no-mutation rule. Only the description of *when* and *why*
it runs changes:

- Replace "pre-fab-kit tree / hand-curated, pre-fab-kit tree / born-compatible fab-kit tree"
  wording with "exit-2 losses" / "losses `--check` reports".
- Rename the report heading away from "pre-fab-kit memory tree detected" (for example
  `## Loss remediation (fab docs-index --check exit 2)`); keep the three finding lines and the
  three-step remediation list.
- In `docs-hydrate-memory.md` Backfill mode, describe backfill as adding missing `description:`
  frontmatter to existing topic files (the `missing-description` advisory and the exit-2
  `description` loss are its two triggers), not as a pre-fab-kit migration. Step 2 of the synthesis
  ladder ("Prefer a curated index row") stays, reworded without "pre-fab-kit".
- "Compatibility" may remain as a section/sub-agent label where renaming it would ripple into other
  files' pointers; if you rename, sweep every referrer (`docs-hydrate-memory.md:61` "compatibility
  sub-agent", Key Properties rows 331–332).
- **Leave** the "Older-binary fallback" blockquote (`docs-reorg-memory.md:92`) and the other
  version-skew fallbacks alone — deleting them is S4's job.

Sweep: `docs/memory/memory-docs/hydrate.md`, `hydrate-generate.md`, `distill.md`, `templates.md`,
`docs/memory/pipeline/execution-skills.md`, `docs/specs/glossary.md` (each mentions "pre-fab-kit").

**#24 — `fab-discuss.md:36`** — "(intake, spec, plan)" → "(intake, plan)". There is no `spec`
artifact.

**#26 — retired "operator" wording** (`fab operator` was removed in #703):

- `fab-new.md:126`: "so a re-run never clobbers an operator-set value" → "a previously recorded
  value".
- `git-branch.md:118`: "an operator- or `--base`-set value" → "a previously recorded or `--base`-set
  value". These two lines are twins (see the keep-in-sync HTML comment in `fab-new.md` Step 11);
  change both.
- `git-pr.md:210`: "The branch's base was fixed when it was cut (an operator spawn, `/fab-new`,
  `/git-branch`)" → drop the retired term: "(`/fab-new`, `/git-branch`, or a worktree spawn)".

Other "operator" occurrences in the CLI references are S2's; do not chase them here.

### Group F — ownership and tool grants

**#13 — `docs-hydrate-specs.md:90` — hand-adds a row to a generated index.**
The **yes** branch says: for a no-target gap, "create the proposed new spec file and add its row to
`docs/specs/index.md` (the one index edit this skill makes)". When `docs/specs` is a
`docs_index.roots` entry (as in this repo) that index is generated and a hand-added row outside the
manual block is overwritten. Use the same configured/unconfigured branch `docs-reorg-specs.md` Step
5 (line 98) uses: for a configured specs root, regenerate navigation with `fab docs-index docs/specs`
(pointer: `_cli-fab` § fab docs-index); for an unconfigured root, add the row by hand as today. Update
Context Loading (line 46) to read `fab/project/config.yaml` **when present** to decide which branch
applies (mirror `docs-reorg-specs.md:50`; the skill still does not *require* config), and the Key
Properties row "Requires config/constitution? | No" (line 121) to say it reads config when present.
Line 84's "specs stay human-curated" text must stay true: only the index is generated. Sweep
`docs/memory/memory-docs/` (the specs-backfill/specs-index file) and `docs/specs/skills.md`.

**#17 — `fab-draft.md:51-56` — points at text it never loads.**
`fab-draft.md` § Output says "Use fab-new's Output block without the `Activated:` and `Branch:`
lines", and § Error Handling refers to error conditions listed only in `fab-new.md`. `/fab-draft`
loads `_preamble`, `_generation`, `_srad`, `_intake` — not `fab-new.md`.

Make `_intake.md` the owner of what `/fab-new` and `/fab-draft` share, and leave each skill only its
own tail:

- Move into `_intake.md`: **Pre-flight** (verify `fab/project/config.yaml` and
  `fab/project/constitution.md`; STOP `fab/ is not initialized. Run /fab-setup first to bootstrap the
  project.`), **Arguments** (`<description>` required — natural language, Linear ticket ID, or
  backlog ID; if none, ask *"What change do you want to make?"*), the shared **Output** block (the
  part through `Confidence: …` plus the trailing `## Assumptions` summary and `Next:` line, with the
  "Assumptions summary is the final block before `Next:`; omit only when 0 assumptions" note), and
  the **shared Error Handling rows**: config/constitution missing; no description; intake template
  missing; `fab change new` collision (`Change ID already in use`) → route to resume;
  `fab change new` failure (other); Linear ticket not found / API error; backlog ID not found;
  `fab/backlog.md` missing.
- `fab-new.md` keeps: Step -1 Micro-Change Backstop (it is the canonical owner — `fab-proceed.md`
  points at it), the Steps 0–9 call with its parameters, Steps 10–11, its Output **tail**
  (`Activated: {name}` and the `Branch: …` line, and where they sit in the shared block), its three
  activation/git error rows (`fab change switch` failure; not in a git repo; `git checkout` /
  `git branch` failure), and Key Properties.
- `fab-draft.md` keeps: Purpose, the Steps 0–9 call and the STOP-at-ready rules, an Output note
  (shared block from `_intake.md`, no activation/branch lines, then `_preamble.md` § Activation
  Preamble), the "adds no activation/git rows" note, and Key Properties.
- **`/fab-proceed` must be unaffected.** It dispatches the Create-Intake Procedure with
  `{questioning-mode} = promptless-defer` and a synthesized description, has its own output and
  error handling, and never asks for a description. Scope the moved Pre-flight / Arguments / Output /
  error rows in `_intake.md` to the interactive consumers (or state plainly which rows a promptless
  dispatch skips), so that reading `_intake.md` does not make the promptless subagent prompt the
  user or print `/fab-new`'s output block. The `Create-Intake Procedure (Steps 0–9)` heading and step
  numbers are referenced by name from `fab-new.md`, `fab-draft.md`, `fab-proceed.md` and
  `_generation.md`; keep them.
- Update `_intake.md`'s frontmatter `description`, header blockquote ("Call sites retain …") and
  `## Contents` to reflect the new sections. `_intake.md` has no table of contents entry for them
  today.
- Apply #16 (`cover:` removal) in the moved Output block.

Net behaviour is unchanged: the same checks, prompts, output and errors, reachable from the file
each skill actually loads. Sweep `docs/memory/pipeline/planning-skills.md` and
`docs/specs/skills.md` (`/fab-new`, `/fab-draft`, § Skill Helpers `_intake` skeleton) for statements
about which file owns these sections.

**#18 — `git-pr.md:67` — Step 0b rung 3 is a weaker copy of the Go inference.**
Rung 3 infers the type from `intake.md` with a 2-way keyword match (`fix`, `refactor`, else `feat`).
The binary's inference has more rungs (`fix` → `refactor` → `docs` → `test` → `ci` → `chore` →
default `feat`) and already runs in `fab status refresh`. Replace rung 3's result with: run
`fab status refresh {name}`, then re-evaluate rung 2 (use `change_type` from `.status.yaml`). Keep
four rungs and their numbers. Rung 3's condition stays "`{has_fab}` and `{has_intake}`". The "Store
the resolved `type` … and the resolution source (`explicit`, `status`, `intake`, `diff`)" sentence:
keep the `intake` source label for a type obtained through rung 3 so Step 3c's use of the source is
unchanged — check Step 3c before deciding, and keep whatever it consumes. Sweep
`docs/specs/skills.md` (`/git-pr`), `docs/specs/change-types.md` (keyword heuristics) and
`docs/memory/pipeline/execution-skills.md` for the old 2-way ladder.

**#19 — `git-pr.md:4`, `git-pr-review.md:4` — `allowed-tools` lack `fab`.**
Both skills run `fab …` commands (`fab resolve`, `fab status`, `fab pr-meta`, `fab pr-sync`,
`fab log`). `git-pr.md` has `allowed-tools: Bash(git:*), Bash(gh:*)`; `git-pr-review.md` has
`Bash(git:*), Bash(gh:*), Bash(command:*)`. Add `Bash(fab:*)` to both, in the position
`git-branch.md:4` uses (`Bash(git:*), Bash(fab:*), Bash(gh:*)`). Keep `Bash(command:*)` on
git-pr-review. After #1 nothing in git-pr-review needs `yq`; do not add it.

### Verification

- `go test ./...` in both Go modules (`src/go/fab`, `src/go/fab-kit`). No `.go` file changes, but
  several tests read `src/kit/skills/`: `src/go/fab-kit/cmd/fab/clifab_doc_test.go`,
  `src/go/fab-kit/cmd/fab/kit_portability_test.go` (the fab-kit-only-path guard),
  `src/go/fab/cmd/fab/lifecycle_collision_test.go`, `src/go/fab/cmd/fab/config_retired_test.go`
  (fails if "fab agent" appears anywhere in `src/kit/skills`), and the `fab-kit/internal` sync/init
  tests.
- After editing, these greps over `src/kit/skills/` return nothing:
  `AUTO-MODE`, `Auto Mode`, `tool-default`, `gig clis ls`, `cover: {cover}`, `pre-fab-kit`,
  `Phase Sub-State`, `operator-set`, `operator spawn`, `status.go`, `prmeta.go`, `Task tool`,
  `intake, spec, plan`, `Constitution III` (in `docs-distill-memory.md`), `~834 KB`.
- `fab docs-index docs/memory --check` and `fab docs-index docs/specs --check` are clean after
  hydrate (memory `description:` edits regenerate index rows).
- Deployed copies are not edited; run `fab sync` only if a local deploy is needed to test.

## Affected Memory

- `pipeline/clarify`: (modify) `/fab-clarify` is interactive-only — remove the `[AUTO-MODE]` prefix,
  Skill Invocation Protocol and Auto Mode requirements; rewrite the two Design Decisions that
  recorded "delete" as rejected (#21); update the frontmatter `description:`
- `pipeline/planning-skills`: (modify) remove § Auto Mode and the mode-selection decision (#21);
  `_intake.md` owns the shared Pre-flight / Arguments / Output / error rows for `/fab-new` and
  `/fab-draft` (#17); output line without `cover` (#16); legacy `spec.md` ingestion removed (#20)
- `pipeline/execution-skills`: (modify) `/git-pr-review` writes no phase/reviewer sub-state (#1);
  `/git-pr` Step 0b rung 3 defers to `fab status refresh` (#18); `/fab-adopt` resolves ship before
  dispatch (#12); "pre-fab-kit" wording (#14); `spec.md` ingestion (#20)
- `pipeline/change-lifecycle`: (modify) `stage_metrics` carries only the four Go fields, no skill
  writes `.status.yaml` directly (#1); `/fab-status` active glyph `⏳` (#23)
- `pipeline/code-dedupe`: (modify) only if it states `/code-dedupe` logs its invocation (#29)
- `_shared/context-loading`: (modify) the preamble no longer carries the `[AUTO-MODE]` pointer; the
  "move-over-delete" **Rejected** entry is reversed (#21); `_srad` consumers are "skills that
  declare it" (#22); the Skill-tool exception for a terminal hand-off (#11)
- `memory-docs/hydrate`: (modify) backfill and the reorg remediation path are exit-2 loss
  remediation, not a pre-fab-kit compatibility migration; first-run seed import is tier 1 (#14, #15)
- `memory-docs/hydrate-generate`: (modify) "pre-fab-kit" wording (#14)
- `memory-docs/distill`: (modify) "pre-fab-kit" wording (#14)
- `memory-docs/templates`: (modify) "pre-fab-kit" wording, only where it describes the reframed
  path (#14)

Specs swept in the same change (not memory, listed for the sibling sweep): `docs/specs/skills.md`
(`/fab-clarify` flow, `/fab-status` glyphs, `/git-pr` type ladder, `/fab-new`/`/fab-draft`/`_intake`
ownership, `/docs-hydrate-specs` index edit), `docs/specs/glossary.md` (`[AUTO-MODE]` entry,
"pre-fab-kit"), `docs/specs/srad.md:98`, `docs/specs/hooks.md:54`, `docs/specs/templates.md:73`,
`docs/specs/change-types.md` (keyword heuristics, if it restates the `/git-pr` ladder).

## Impact

- **Skill sources** (`src/kit/skills/`, 26 files): `_preamble.md`, `_pipeline.md`, `_intake.md`,
  `_srad.md`, `_generation.md`, `_cli-fab.md`, `_cli-fab-pane.md`, `_cli-agents.md`, `fab-new.md`,
  `fab-draft.md`, `fab-clarify.md`, `fab-proceed.md`, `fab-adopt.md`, `fab-continue.md` (pointer at
  line 220 only — verify, no edit expected), `fab-status.md`, `fab-discuss.md`, `fab-incognito.md`,
  `git-pr.md`, `git-pr-review.md`, `git-branch.md`, `docs-hydrate-specs.md`,
  `docs-hydrate-memory.md`, `docs-reorg-memory.md`, `docs-distill-memory.md`,
  `internal-consistency-check.md`, `code-dedupe.md`.
- **No Go change, no migration.** Nothing in user data is restructured: the `phase`/`reviewer` keys
  #1 stops writing were never retained by the binary.
- **User-visible behaviour**: `/fab-status` shows `⏳` for an active stage; `/fab-clarify` loses a
  mode nothing invoked; `/git-pr` infers `docs`/`test`/`ci`/`chore` from an intake where it used to
  fall back to `feat`; `/docs-hydrate-specs` regenerates a configured specs index instead of
  hand-editing it; `/code-dedupe` no longer appends to the active change's history; the reorg
  report heading changes. Everything else is wording.
- **Downstream plan steps**: L1 moves `_preamble.md` dispatch sections this change edits (#11, #21
  example at line 282); S1–S4 compress the same files. They rebase on this change.
- **Twin classes to sweep together**: `fab-new.md` Step 11 ↔ `git-branch.md` Step 4 (#26);
  `fab-ff.md` ↔ `fab-fff.md` (no C1 item edits them — confirm no stale "Intake not found" string or
  `[AUTO-MODE]` mention); `code-dedupe.md` ↔ `code-reorg.md` (#29).

## Open Questions

None blocking. Two points are decided here and flagged for the reviewer in the PR body:

- #21 deletes a dormant mode that an earlier recorded decision kept on purpose; the plan's later
  decision is taken as superseding it.
- #29 removes command logging from `/code-dedupe` rather than adding it to `/code-reorg`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is exactly the 32 items of the plan's C1 table; no restructuring, no L*/S* work, no Go change | Plan Brief: "One change, no restructuring"; user prompt: "implement only the C1 Brief" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Edit `src/kit/skills/` only; sweep memory and aggregate specs in the same change | Plan Rule 5, Constitution V, code-quality § Sibling Sweeps | S:95 R:90 A:95 D:95 |
| 3 | Certain | Line numbers in this intake are HEAD (`f27afcf3`) refs, re-verified during intake; the plan's are baseline | Each item grepped at HEAD; plan itself says to re-verify | S:90 R:95 A:95 D:90 |
| 4 | Confident | #21 deletes the `[AUTO-MODE]` protocol and Auto Mode even though memory records "delete" as a rejected alternative (user chose move-over-delete in 260611-zc9m); memory is rewritten to the new decision | The plan (2026-12-03) explicitly says "Delete both and the preamble pointer" and is the later decision; reversible by git revert; flagged in Open Questions and the PR body | S:85 R:75 A:60 D:80 |
| 5 | Confident | #29: remove `## Command Logging` from `code-dedupe.md` rather than add it to `code-reorg.md` | Plan says "pick one"; neither skill operates on a change, no other read-only sweep skill logs, removal is the smaller surface | S:50 R:90 A:55 D:45 |
| 6 | Certain | #12: add an inline `fab dispatch resolve ship -o yaml` step to `fab-adopt.md` Step 5 in the form `fab-fff.md` Step 4 uses | The shared "self-managed stage dispatch" section is L1's; `_preamble.md:329` already owns the rule | S:80 R:90 A:85 D:80 |
| 7 | Confident | #17: `_intake.md` owns Pre-flight, Arguments, shared Output and shared error rows, scoped to the interactive consumers so `/fab-proceed`'s promptless dispatch is unchanged | Plan names `_intake.md` as owner; `/fab-proceed` has its own description synthesis, output and error handling | S:75 R:80 A:75 D:65 |
| 8 | Confident | #18: rung 3 becomes "run `fab status refresh {name}`, then rung 2"; four rungs and the `intake` source label are kept unless Step 3c shows the label is unused | Plan wording; `git-pr.md` step numbers are binding; refresh already runs the full inference | S:80 R:85 A:75 D:70 |
| 9 | Confident | #14 is a reframe only: detection call, loss categories, approval gate, remediation order and backfill dispatch are unchanged; the report heading drops "pre-fab-kit"; older-binary fallbacks are left for S4 | Plan Rule 6 (no behaviour change); scratch-repo run confirmed a hand-written memory tree is tier 1 | S:70 R:85 A:70 D:60 |
| 10 | Certain | #23: active glyph becomes `⏳`; the "matches Go" note is limited to active/ready/failed/skipped; `fab-status.md` declares its own context-loading override instead of citing a preamble exemption | Go `ProgressLine` read during intake; `_preamble.md` §1 enumerates no exempt skills by design | S:75 R:95 A:80 D:70 |
| 11 | Certain | #2 keeps the five behavioural facts of the cycle-count invariant and drops every Go file, line and test-name citation | Plan: "Keep the rule only"; Constitution V | S:85 R:90 A:85 D:80 |
| 12 | Confident | #10 retargets to `_srad.md` § Critical Rule (promptless-dispatch carve-out), not `_cli-fab.md` | That section states the deferred-row gate effect verbatim and `fab-proceed.md:174` already cites it; at HEAD `_cli-fab.md` § fab score never mentions deferred rows | S:70 R:95 A:80 D:60 |
| 13 | Confident | #26 wording: "a previously recorded value" in `fab-new.md`/`git-branch.md`; `git-pr.md:210` lists "`/fab-new`, `/git-branch`, or a worktree spawn" | Plan gives the first phrase; the third site is a list where that phrase does not fit | S:65 R:95 A:70 D:60 |
| 14 | Certain | #15 adds one sentence on first-run seed import to `_cli-fab` § fab docs-index and leaves the six pointers untouched | Plan fix text; behaviour verified in source, tests and a scratch run | S:90 R:95 A:90 D:90 |
| 15 | Certain | No migration: nothing in user data is restructured | #1's keys were never retained by the binary; all other items are prose | S:80 R:85 A:85 D:85 |
| 16 | Confident | Change type is `fix` | The step is titled "Correctness fixes"; the diff is skill prose plus docs, with no new capability | S:75 R:95 A:75 D:65 |
| 17 | Confident | Affected Memory is the ten files listed; `distribution/*` and `runtime/dispatch` need no edit because they already describe the flags and messages the CLI reference is catching up to | Grep of `docs/memory` during intake; apply re-greps per the sibling-sweep rule | S:65 R:90 A:70 D:65 |
| 18 | Certain | Sentences whose load-bearing status is unclear are kept and listed in the PR body | Plan Rule 6 | S:90 R:95 A:90 D:90 |

18 assumptions (9 certain, 9 confident, 0 tentative, 0 unresolved).
