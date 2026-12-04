# Intake: Prose Sweep — Docs, Code and Internal Skills (Plan Step S4)

**Change**: 261204-j0dm-docs-code-internal-prose-sweep
**Created**: 2026-12-04

## Origin

> Execute step S4 (Prose sweep: docs, code and internal skills) of the plan at
> /home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole plan
> first (Decisions and Rules bind you), then implement only the S4 Brief.

One-shot `/fab-new` invocation. The plan (`fab/plans/sahil/26-12-03-skill-optimization.md`, written
2026-12-03 after a `/fab-discuss` audit of all of `src/kit/skills/`) is the binding source. The apply
agent MUST read the plan's **Decisions (binding for every step)**, **Rules for the operator** and the
**S4 Brief** before planning. Dependencies L1 (`_dispatch` helper, #736) and O1 (`/internal-skill-optimize`
audit signals, #721) are merged on `main`; L2 (#737) and L3 (#738, which split `_cli-fab.md` into
`_cli-fab.md` / `_cli-fab-lifecycle.md` / `_cli-fab-pr.md` / `_cli-fab-docs.md`) are merged too. S1, S2
and S3 are NOT merged; S2 and S3 are declared "Parallel with" S4. S1 is not ordered against S4 but
both touch `fab-continue.md` Hydrate Behavior — whichever lands second rebases.

The S4 Brief, verbatim:

> Files: `docs-hydrate-memory.md`, `docs-hydrate-specs.md`, `docs-reorg-memory.md`,
> `docs-reorg-specs.md`, `docs-distill-memory.md`, `code-reorg.md`, `code-dedupe.md`,
> `internal-consistency-check.md`, `internal-retrospect.md`, `internal-skill-optimize.md`.
>
> - New helper `_memory-write.md` (~1.5 KB, add to the allow-list): post-write self-check,
>   refuse-before-regen guard and its remediation pointer, regen and never hand-merge,
>   stub-before-index. Consumers: the three memory skills via `helpers:`, `fab-continue` Hydrate
>   Behavior by in-body read. FKF writer rules → `templates/memory.md` as owner (S1 points
>   fab-continue at it too). Exit tiers stay in `_cli-fab`.
> - `docs-distill-memory.md`: stop reading all of `reference/fkf.md` each run (24.5 KB) — drop the
>   read or limit it to §3.2–§3.3; collapse the Step 0 / Context Loading / Step 6 repetition and the
>   exclusion set stated five times; delete Key Properties.
> - Older-binary fallbacks (`docs-reorg-memory.md:92,309-310`, `docs-distill-memory.md:126-130,297,299`)
>   are unreachable because deployed skills come from the pinned binary's own `kit/`. Delete, along
>   with the `memory-index` alias pointer in `_cli-fab`.
> - `docs-reorg-memory.md`: compatibility path (after C1's reframe) roughly halves; Key Properties;
>   Sub-Domain Addressing restating `_preamble` §3; split-file rules restated in Apply; "open
>   single-sourcing seam audit" (fab-kit-internal).
> - `docs-hydrate-memory.md`: generate mode re-states ingest Steps 3.5–4 (point instead); backfill's
>   "body-preserving" stated four times; "`frontmatter.Field` semantics"; migration Change 4 pointer.
> - `code-reorg.md`, `code-dedupe.md`: Key Properties (near-identical, internally repeated);
>   dedupe's "Verified 2026-07-28", "mirrors the `rk` discipline" narration.
> - Targets: distill ~21 KB, reorg-memory ~20 KB, hydrate-memory ~12.5 KB.
> - Note: `reference/fkf.md` is a CI-guarded byte copy of `docs/site/fkf.md`; do not edit it here.

## Why

1. **Pain.** The memory-writing skills each carry their own copy of the same four write-discipline rules
   (post-write self-check, refuse-before-regen guard + remediation pointer, regenerate-and-never-hand-merge,
   stub-before-index), plus a fifth copy lives in `fab-continue.md` Hydrate Behavior steps 4–6. The FKF
   writer rules (500-char change-id-free `description:`, present-truth body, four-field Design Decisions,
   no `## Changelog`, bundle-relative links) are restated in `fab-continue.md` step 4,
   `docs-hydrate-memory.md` § FKF authoring rules, and `templates/memory.md`'s guidance comment.
   `docs-distill-memory.md` reads all 24.5 KB of `reference/fkf.md` each run though it needs only
   §3.2–§3.3. Several skills still carry older-binary fallbacks that can never execute, dated narration
   ("Verified 2026-07-28"), fab-kit-internal asides ("open single-sourcing seam audit"), and Key
   Properties tables that restate their bodies.
2. **Consequence if not fixed.** Every copy drifts independently (the plan counts this as "the drift
   mechanism this plan exists to remove"), and every run of these skills pays for text it never uses.
   Current sizes: distill 34,780 B, reorg-memory 31,118 B, hydrate-memory 21,206 B, code-dedupe
   15,546 B, internal-skill-optimize 14,163 B, code-reorg 12,591 B.
3. **Why this approach.** The plan's Decisions fix it: owner-or-pointer (`fab/project/code-quality.md`
   § Anti-Patterns) — each rule keeps exactly one owner, everything else points. A small shared helper is
   the owner for the write discipline (four consumers); the template the writers already read is the
   owner for the FKF authoring rules. Deployed skills come from the pinned binary's own `kit/`, so a
   "binary older than the skill" branch is unreachable and is deleted rather than maintained.

## What Changes

Plan Rule 6 binds this whole change: **prose-only — no behaviour change.** If a sentence might be
load-bearing and the agent is unsure, keep it and note it in the PR body. Plan Rule 5: edit
`src/kit/skills/` (and `src/kit/templates/`), never `.claude/skills/` or `.agents/skills/`. Line
numbers in the Brief are baseline (`a6baa207`) refs — re-verify against HEAD (C1 #731 already reframed
the compatibility paths; L3 moved docs-index content into `_cli-fab-docs.md`).

Run `/internal-skill-optimize` (O1-taught signals: same rule repeated within one file, Key Properties
rows restating the body, dangling `§ X` pointers, unreachable version-skew fallbacks) over each of the
ten files as the method, then apply the specific items below.

### 1. New helper `src/kit/skills/_memory-write.md` (~1.5 KB)

Frontmatter in the same shape as other partials (e.g. `_review.md`):

```yaml
---
name: _memory-write
description: "Write discipline for every docs/memory writer — post-write self-check, refuse-before-regen guard, regenerate (never hand-merge) generated indexes/logs, stub-before-index."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
```

Owns exactly four rules (consolidated from the copies listed):

| Rule | Current copies to collapse into pointers |
|------|------------------------------------------|
| **Post-write self-check** — re-read every memory file written *this run*, strip transition phrasing just introduced ("renamed / now / previously / no longer / was `old.value`"), no change-keyed delta paragraph below an older one on the same topic, no change-ids in headings; confirm each touched `description:` still routes (one line, ≤500 chars, change-id-free). Scoped to this run's writes — corpus debt is `/docs-distill-memory`'s. Runs before regen. | `docs-hydrate-memory.md` Step 3.5 (ingest) + Step 3.5 (generate); `fab-continue.md` Hydrate step 5 |
| **Refuse-before-regen guard** — before any `fab docs-index docs/memory` regen, run `fab docs-index docs/memory --check`; on exit 2 (destructive loss) refuse to regenerate and surface `→ run /docs-reorg-memory to remediate (it relocates removal-history rows to _shared/removed-domains.md and backfills description: frontmatter via /docs-hydrate-memory) before regenerating.` Exit tiers stay owned by `_cli-fab-docs.md` § fab docs-index (point, do not restate). | `docs-hydrate-memory.md` § Index Ownership blockquote; `docs-distill-memory.md` Step 5.1; `fab-continue.md` Hydrate step 6 sub-bullet |
| **Regenerate, never hand-merge** — indexes (`index.md` all tiers) and `log.md` are written only by `fab docs-index docs/memory`; never hand-edit rows; on a merge conflict in a generated `index.md`/`log.md`, resolve the topic files, re-run `fab docs-index docs/memory`, take its output wholesale (FKF §5, `$(fab kit-path)/reference/fkf.md`). The `manual` block rule stays owned by `_cli-fab-docs.md`. | `docs-hydrate-memory.md` Step 4 (ingest + generate); `docs-distill-memory.md` Step 5.2 + "Never hand-edit generated files" bullet; `docs-reorg-memory.md` Step 5 apply item 4; `fab-continue.md` Hydrate step 6 |
| **Stub-before-index** — a new domain/sub-domain `index.md` is created as a stub carrying only the `description:` frontmatter *before* `fab docs-index docs/memory` runs; the generator fills the body and round-trips the description. | `docs-hydrate-memory.md` § Index Ownership + backfill Step 3; `docs-reorg-memory.md:235,243` |

Wiring:

- Add `_memory-write` to the closed `helpers:` allow-list in `src/kit/skills/_preamble.md` § Skill
  Helper Declaration (13 → 14 values).
- `helpers: [_memory-write]` on `docs-hydrate-memory.md`, `docs-distill-memory.md`,
  `docs-reorg-memory.md` (the "three memory skills" — the ones that regenerate memory indexes).
  `docs-hydrate-specs.md` / `docs-reorg-specs.md` operate on `docs/specs` and do NOT take it.
- `fab-continue.md` Hydrate Behavior: an in-body point-of-use read ("read
  `.agents/skills/_memory-write/SKILL.md` before step 5") replacing the self-check, guard and
  regen/never-hand-merge prose in steps 5–6 with pointers. Stays off `fab-continue`'s frontmatter (it
  declares none — all its helpers are point-of-use reads). The shape SHOULD guidance bullet and step 8
  pattern capture stay.

### 2. FKF writer rules → `src/kit/templates/memory.md` as owner

`templates/memory.md` already carries the rules in its guidance comment (description cap/no change-ids;
present-truth body; no change-id headings; no operational TODOs; rationale → four-field Design
Decisions, changelog-bullet shape banned; no `## Changelog`; bundle-relative links). Make it the single
owner: complete it with any rule only stated elsewhere (e.g. "stamp `type: memory` when an edited legacy
file lacks it", "after any body edit re-check the `description:` still routes"), then replace
`docs-hydrate-memory.md` § FKF authoring rules and `fab-continue.md` Hydrate step 4's bullets with a
pointer ("follow the authoring rules in `$(fab kit-path)/templates/memory.md`"). Keep the rules that
are not FKF-writer rules in place (e.g. `fab status set-summary` C-lite step, "merge as current truth —
locate the topic section and rewrite it" as the merge procedure). The template is read on demand by
writers already, so this adds no load. Do not edit `src/kit/reference/fkf.md` (CI-guarded byte copy of
`docs/site/fkf.md` via `scripts/sync-fkf.sh`).

### 3. `docs-distill-memory.md` (34.8 KB → ~21 KB)

- Stop reading all of `reference/fkf.md` each run: limit the Context Loading read to §3.2–§3.3 (the
  sections the rewrite cites) — preferred over dropping it, since the rewrite classes cite §3.2/§3.3.
- Collapse the Step 0 / Context Loading / Step 6 repetition (survey-mode machine-surface read, aggregation,
  loop) to one statement each.
- The exclusion set (`index.md`/`log.md` generated, `log.seed.md` curated read-only seed,
  `_shared/removed-domains.md` tombstone exemption) is stated ~5 times (lines ~59–63, 146, 201, Key
  Properties, Error Handling) → state once (§ Generated files & the tombstone exemption) and point.
- Delete the older-binary fallbacks: "Older-binary fallback" paragraph (~126–130) and Error Handling rows
  ~297 and ~299. Keep the **sampled-output** fallback (~124) — sampling is a current-binary behaviour,
  not version skew.
- Regen/guard prose → pointer to `_memory-write` (item 1).
- Delete `## Key Properties` (and its Contents entry). Unique facts not stated in the body get folded
  into the body first — candidates: "Writes outside `docs/memory/`: one file, `fab/backlog.md`
  (TODO relocation target, created with `# Backlog` header when absent; never deletes a TODO)",
  "never fabricates rationale", "only byte-identical blocks auto-removed".

### 4. `docs-reorg-memory.md` (31.1 KB → ~20 KB)

- Compatibility / loss-remediation path (already reframed by C1 as exit-2 remediation) roughly halves
  (Step 3 `## Loss remediation` block ~137–152 and Step 5 `#### Loss remediation` ~223–255).
- Delete older-binary fallback (~92) and Error Handling rows ~309–310; drop the Output clause about
  "older-binary fallback" (~296) while keeping the sampled-advisories half.
- Sub-Domain Addressing (External) restating `_preamble.md` §3 Memory File Lookup → pointer.
- `split-file` rules restated in Step 5 Apply → state once (Step 4 Migration Map `split-file`) and point.
- Remove the "open single-sourcing seam audit" aside (fab-kit-internal, Constitution V spirit).
- Stub-before-index and regen → pointer to `_memory-write`.
- Delete `## Key Properties`; fold unique rows (e.g. "Is the memory rebalancer? Yes") into Purpose if
  not already there.

### 5. `docs-hydrate-memory.md` (21.2 KB → ~12.5 KB)

- Generate mode Steps 3.5 and 4 restate ingest Steps 3.5–4 → one-line pointers (and both now point at
  `_memory-write`).
- Backfill's "body-preserving" stated four times (Purpose ~31, Scope blockquote ~199, Step 2 heading
  ~205, Output/Idempotency) → once, in Backfill Mode Behavior's scope statement.
- Drop "`frontmatter.Field` semantics" (Go-internal) wording, keeping the caller-visible behaviour.
- Drop the migration "Change 4" pointer.
- § FKF authoring rules → pointer to `templates/memory.md` (item 2); § Index Ownership guard and
  stub rule → `_memory-write`.

### 6. `docs-hydrate-specs.md`, `docs-reorg-specs.md`

Run `/internal-skill-optimize`; trim restatements. Both keep their `docs_index.roots` configured /
unconfigured branch (C1 item 13). No `_memory-write` (specs are not memory). Key Properties: delete
only rows that restate the body; keep unique facts by folding them into the body.

### 7. `code-reorg.md`, `code-dedupe.md`

- Key Properties (near-identical between the two, internally repeated — e.g. code-reorg's "Read-only?"
  row already covers "Advances stage? / Modifies `.fab-status.yaml`? / Modifies git state?") → delete;
  fold unique facts into Purpose ("Outputs `Next:` line? No — ends with the report (opt-out per
  `_preamble.md` § Next Steps Convention)" is a unique fact both carry — keep it in the body, since
  `_preamble.md`'s Next Steps Convention says the skill file's Output wins).
- `code-dedupe.md`: drop "Verified 2026-07-28" (line ~98) and "mirrors the `rk` discipline" narration.
- Keep the invocation-logging alignment C1 item 29 settled.

### 8. `internal-consistency-check.md`, `internal-retrospect.md`, `internal-skill-optimize.md`

Run `/internal-skill-optimize` and trim. `internal-skill-optimize.md` was rewritten by O1 (#721) — only
fix residual repetition; do not change its signal set. The two small files (2.5 KB / 1.9 KB) likely need
little.

### 9. `_cli-fab-docs.md` — delete the `memory-index` alias pointer

Delete the "**Older-binary version-skew fallback:**" paragraph (~lines 124–129 at HEAD; the Brief says
`_cli-fab` — after L3 it lives in `_cli-fab-docs.md`). Keep the "Memory-only operations select
`fab docs-index docs/memory`" sentence. The Go `fab memory-index` alias command itself is untouched (a
migration probes `fab memory-index --help`). S2 (CLI-reference sweep) also edits this file in parallel;
the later of the two rebases.

### 10. Docs sweep (plan Rule 5, Sibling Sweeps)

- `docs/specs/skills.md`: § Skill Helpers allow-list (13 → 14, add `_memory-write`) at ~24 and the
  New-Skill checklist item 3 (~221); helper mapping table; add a short `_memory-write` partial entry;
  each affected skill's section where it states Key Properties / older-binary fallback / full fkf.md
  read (e.g. ~1208, ~1231, ~1580). Checklist item 5 ("Error Handling + Key Properties tables") — S3
  also deletes Key Properties; adjust the checklist wording to make Key Properties optional (only for
  unique facts) if S3 has not already done so.
- `docs/specs/glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`: check for
  restatements of the moved rules; update only if they name the old owners.

## Affected Memory

- `_shared/context-loading`: (modify) helper allow-list grows to fourteen with `_memory-write`; mapping
  table gains the three memory skills `[_memory-write]` and fab-continue's in-body read of it
- `memory-docs/hydrate`: (modify) write discipline owned by `_memory-write`, FKF writer rules owned by
  `templates/memory.md`; generate mode points at ingest's self-check/regen
- `memory-docs/hydrate-generate`: (modify) generate mode's self-check/regen are pointers, not a copy
- `memory-docs/distill`: (modify) reads only `fkf.md` §3.2–§3.3; no older-binary fallback; exclusion set
  stated once; no Key Properties
- `memory-docs/templates`: (modify) `templates/memory.md` is the owner of the FKF writer rules;
  `_memory-write` owns never-hand-merge / stub-before-index; reorg-memory rebalancer text loses the
  older-binary fallback
- `memory-docs/docs-index`: (modify) skills no longer document a `fab memory-index` version-skew fallback
  (the alias command itself still exists)
- `pipeline/execution-skills`: (modify) Hydrate Behavior reads `_memory-write` at point of use and points
  at `templates/memory.md` for FKF rules
- `pipeline/code-dedupe`: (modify) only if it records the Key Properties table / dated narration
- `pipeline/code-reorg`: (modify) only if it records the Key Properties table
- `distribution/kit-architecture`: (modify) partials table gains `_memory-write.md`

## Impact

- **Skill sources**: the ten S4 files; new `src/kit/skills/_memory-write.md`; `_preamble.md` (allow-list
  only); `fab-continue.md` (Hydrate Behavior steps 4–6 only); `_cli-fab-docs.md` (one paragraph);
  `src/kit/templates/memory.md`.
- **Deployment**: `fab sync` deploys every `src/kit/skills/*.md` — a new partial needs no Go change.
  No Go list of partials exists (`grep` of `src/go` finds none). No Go code changes.
- **Tests**: Go tests that parse skill prose — `clifab_doc_test.go`, `lifecycle_collision_test.go`
  (parse the `_cli-fab.md` router sentence — untouched), `config_retired_test.go` (fails if "fab agent"
  appears anywhere in `src/kit/skills` — don't introduce it). Run `go test ./...` in both Go modules.
- **Parallel steps**: S2 (`_cli-fab-docs.md`) and S1 (`fab-continue.md` Hydrate Behavior, also making
  `templates/memory.md` the FKF owner) may conflict; the later lands with a rebase.
- **Measure and report** before/after bytes for every touched skill file in the PR body against the
  targets (distill ~21 KB, reorg-memory ~20 KB, hydrate-memory ~12.5 KB).

## Open Questions

- None blocking. `docs-distill-memory.md`'s fkf.md read: limit to §3.2–§3.3 vs drop entirely — the
  Brief allows either; the default chosen below is "limit".

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is exactly the S4 Brief; Plan Decisions and Rules (owner-or-pointer, no fab-kit-only paths in deployed content, prose-only steps change no behaviour, edit `src/kit/` only) bind | User instruction: "Read the whole plan first (Decisions and Rules bind you), then implement only the S4 Brief" | S:95 R:85 A:90 D:90 |
| 2 | Certain | Create `_memory-write.md` as a closed-list helper owning the four write-discipline rules; exit tiers stay in `_cli-fab-docs.md` § fab docs-index | Brief states it explicitly; L3 moved docs-index to `_cli-fab-docs.md` | S:90 R:80 A:85 D:85 |
| 3 | Confident | "The three memory skills" are docs-hydrate-memory, docs-distill-memory, docs-reorg-memory (the ones that regenerate memory indexes); spec skills don't take the helper | Only those three run `fab docs-index docs/memory` regen; specs are a separate root | S:75 R:80 A:80 D:70 |
| 4 | Certain | fab-continue reads `_memory-write` at point of use in Hydrate Behavior, not via frontmatter | Brief says "by in-body read"; fab-continue declares no `helpers:` and uses point-of-use reads for all helpers | S:85 R:85 A:85 D:80 |
| 5 | Confident | `templates/memory.md` becomes FKF writer-rule owner; hydrate-memory § FKF authoring rules and fab-continue step 4 bullets become pointers | Brief: "FKF writer rules → templates/memory.md as owner (S1 points fab-continue at it too)"; writers already read the template | S:80 R:75 A:75 D:70 |
| 6 | Confident | distill limits its fkf.md read to §3.2–§3.3 rather than dropping it | Brief allows either; the rewrite classes cite §3.2/§3.3 so keeping a scoped read is the safer prose-only choice | S:65 R:85 A:70 D:60 |
| 7 | Certain | Delete older-binary fallbacks in distill/reorg-memory and the `memory-index` alias pointer paragraph in `_cli-fab-docs.md` (Brief says `_cli-fab`; L3 moved it); keep sampled-output fallbacks and the Go alias command | Deployed skills come from the pinned binary's own `kit/` so the branch is unreachable; sampling is current-binary behaviour | S:85 R:80 A:85 D:80 |
| 8 | Confident | Key Properties deleted in distill, reorg-memory, code-reorg, code-dedupe; unique facts folded into the body first; other S4 files lose only restating rows | Brief lists those four; plan Rule 6 says keep anything possibly load-bearing | S:80 R:80 A:75 D:70 |
| 9 | Certain | Do not edit `src/kit/reference/fkf.md`; no Go changes | Brief note; CI byte-copy guard via `scripts/sync-fkf.sh`; S4 is prose-only | S:95 R:90 A:90 D:90 |
| 10 | Confident | Update `docs/specs/skills.md` allow-list/mapping/checklist and the listed memory files; make the Key Properties checklist item optional if S3 hasn't | Plan Rule 5 sibling sweep; the spec mandates Key Properties in its New-Skill checklist, which this change contradicts | S:70 R:80 A:70 D:65 |
| 11 | Confident | Conflicts with in-flight S1/S2 (fab-continue Hydrate Behavior, `_cli-fab-docs.md`) are resolved by whichever lands later rebasing; this change does not wait | Plan: S2/S3 parallel with S4; "if an S* step is in flight on the same file, the later of the two rebases"; S1 is unordered against S4 | S:55 R:65 A:50 D:45 |

11 assumptions (5 certain, 6 confident, 0 tentative, 0 unresolved).
