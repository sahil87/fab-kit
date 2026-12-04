---
name: internal-skill-optimize
description: "Condense a skill to its core — remove verbosity and redundancy without losing critical functionality — and apply structural health checks (table-of-contents on files over 100 lines, one-level reference-depth audit)."
---

# Internal Skill Optimize

Condense a skill (or all skills) to their core — remove verbosity, redundant examples, and re-explained concepts without losing any critical functionality — and apply two structural health checks (table-of-contents on long files, one-level reference depth).

---

## Contents

- Pass Scoping
- Arguments
- Pre-flight
- Analysis (per skill)
- Optimization Rules
- Execution
- Constraints

## Pass Scoping

The skill runs two kinds of pass with **different scoping rules**. This section is the single statement of which files each pass touches.

| Pass | Targets | `_*.md` partials |
|------|---------|------------------|
| **Content optimization** (the bloat-signal trim) | The named skill(s); with no argument, every non-partial skill | Read-only reference context — never trimmed as a side effect. A partial is a target only when named explicitly (e.g. `/internal-skill-optimize _preamble`); the same content signals then apply to it |
| **Structural checks** (TOC + reference depth) | All skill files | Included — a long partial with no TOC (e.g. a 700+ line CLI reference partial), or one that chains references more than one level deep, is a real structural defect the content rule would wrongly exempt. These checks only add a `## Contents` block or report a depth finding — they never trim a partial's prose |

---

## Arguments

`/internal-skill-optimize [<skill-name>...]` — each name (e.g., `fab-new`, `fab-continue`, `_preamble`) resolves to `src/kit/skills/{skill-name}.md`.

| Names given | Mode |
|-------------|------|
| None | **Batch** — all `.md` files in `src/kit/skills/` |
| One | **Single skill** |
| Two or more | **Named set** — each named file is analyzed as in single skill mode, then the cross-skill comparison runs across the set (e.g. `/internal-skill-optimize fab-ff fab-fff`) |

---

## Pre-flight

1. Read the `_*.md` partials (deployed to `.agents/skills/`) — derive the set by globbing `src/kit/skills/_*.md`, never from a hardcoded list (it drifts as partials are added). Anything fully defined in a partial does NOT need re-explaining inside individual skills.
2. Verify that every named skill's file exists. If one does not, STOP before any analysis with: `Skill not found: src/kit/skills/{skill-name}.md`

---

## Analysis (per skill)

For each skill file, read it fully and evaluate against these bloat signals.

**Content signals**:

| Signal | What to look for |
|--------|-----------------|
| **Redundant re-explanation** | Concepts already defined in a partial being re-stated (SRAD rules in `_srad.md`, confidence formula in `_cli-fab.md` § fab score, context loading layers and preflight behavior in `_preamble.md`, intake generation in `_intake.md`, plan generation in `_generation.md`). Replace with a brief reference. |
| **Transition narration** | "No longer" / "used to" / "supersedes {id}" / "removed in {version}" / change-ID archaeology woven into instruction prose. Rewrite as present truth: keep the don't-re-break-this force (the prohibition and its reason), drop the history. This extends FKF §3.3's present-truth rule from memory to skills; see `$(fab kit-path)/reference/fkf.md` §3.3. |
| **Excessive output examples** | Multiple full output blocks showing minor variations. Consolidate to 1 compact example + brief notes on how it varies. |
| **Obvious instructions** | Telling an LLM things it already knows (what articles are, how to generate slugs, "continue to Step N" transitions). Remove. |
| **Redundant argument docs** | Same information appearing in both the Arguments section and a Behavior step. Keep one, reference the other. |
| **Over-specified error tables** | Error cases that are already handled by preflight scripts or shared conventions. Keep only skill-specific errors. |
| **Verbose step narration** | Steps that could be a single sentence but are expanded into paragraphs with sub-bullets. Compress. |
| **Duplicate examples** | Multiple examples illustrating the same point. Keep the most illustrative one. |
| **Sibling duplication** | In any content pass, compare the analyzed file with the already-loaded `_*.md` partials for the same rule, guard, or procedure. Ownership rule: a file may state a rule it owns or point at the file that owns it — never both; across the deploy boundary (the owner does not deploy), the deployed file restates the rule and owns it. Report the owner/consumer pair and recommend reducing the consumer to a pointer, or report an extraction candidate; do not rewrite either file under this signal. |
| **In-file repetition** | The same rule stated more than once in the file — the intro, a step, a Rules or Constraints list, an error row. **Test**: search the file for the rule's key phrase; a second full statement is a hit. Keep the copy in the section that owns the rule (or at its point of use) and delete the others, leaving at most an in-file `§` pointer. |
| **Key Properties restating the body** | A `## Key Properties` (or similar summary) table whose rows repeat what the body already says. **Test**: for each row, find the body sentence that states the same fact; a row that has one is a restatement. Delete restating rows. A row with no body counterpart holds a unique fact (e.g. the only statement of how the skill's output ends, or of whether it prompts) — move that fact into the body first. Drop the table when no rows remain. |
| **Dangling pointer** | A `see {file} § {X}` pointer whose target does not carry the claim. **Test**: open the target section — it must exist and state what the pointer says it states (when the target file is not already loaded, read that one section). Retarget the pointer when a loaded file is the real owner; otherwise report it — the owner needs the sentence, or the pointing file must own the rule. Never write the owner file under this signal. |
| **Unreachable version-skew fallback** | A branch for a `fab` binary older than the skill ("older binary", "if `fab {cmd}` is unavailable", "predates the flag"). Skills synced to the current pin come from that pinned binary's own kit tree, so they are never newer than their `fab`. **Test**: does the guarded command or flag ship in the same kit as this file? If yes, the branch cannot run in a synced project — propose deleting it. Skew stays reachable in two states: a `FAB_KIT_PATH` override serving a newer kit, and a pin moved back without re-running `fab sync`. A fallback that serves only those states is still a hit, but every proposed removal is listed in the approval report as a **fallback removal** — the file, the fallback, and those two states — so the user can keep it. An approved fallback removal is the one exception to the "never remove error handling" rule (Optimization Rule 1, § Constraints). Fallbacks for independently versioned tools (`rk`, `gig`, `wt`, `gh`, agent CLIs) are reachable and stay. |

**Structural signals**:

| Signal | What to look for | Fix |
|--------|-----------------|-----|
| **Missing table of contents** | A file **over 100 lines** with no `## Contents` (or `## Table of Contents`) block near the top. Anthropic's guidance: long files need a TOC so a partial read (`head -100`) still reveals the full scope. | Insert a `## Contents` bullet list of the file's `##`-level section headings. Placement, in document order: frontmatter → H1 → the `_preamble.md` blockquote (if present) → **`## Contents`** → first section. List the section titles **verbatim** (identical to the actual `##` headings) — no prose, so the TOC can't drift from the headings. |
| **Reference depth > 1 level** | A file whose link/`helpers:` reference points to another file that *itself* points onward to a third file holding content the reader needs (SKILL → A → B). Claude may `head`-preview nested files and miss content. | **Report only — do not auto-restructure.** Flag the chain (`{file} → {mid} → {leaf}`) so the maintainer can flatten it (link the leaf directly from the top file). Restructuring moves content and is out of scope for an automatic write. |

---

## Optimization Rules

1. **Never remove functionality** — every behavioral step, error case, and decision point must survive. The goal is fewer words for the same logic.
2. **Preserve frontmatter exactly** — `name`, `description` fields are untouched.
3. **Preserve the H1 heading and context reference** — `# /skill-name` and the `_preamble.md` blockquote stay. A new `## Contents` block (TOC structural check) goes immediately after them.
4. **Reference shared docs instead of re-explaining** — e.g., replace a 10-line SRAD re-explanation with "Apply the SRAD framework (see `_srad.md`)."
5. **Merge small sequential steps** — if Step N and Step N+1 are always done together and total <5 lines, combine them.
6. **One illustrative output example max** — show the canonical happy-path format and use inline notes like `(if --switch: include branch line)` for variations. This applies only to illustrative examples. Output literals that the skill's own logic or a sibling skill greps or string-matches are contracts, not examples — never consolidate or reword them (e.g. `git-pr`'s five `✓ commit` / `✓ push` / `✓ pr` / `✓ meta` / `✓ status` lines and `git-pr-review`'s three `Fixed —` / `Deferred —` / `Skipped —` reply prefixes).
7. **Keep error tables** — but remove rows already covered by preflight or `_preamble.md`.
8. **Preserve tone** — imperative, technical, precise. Don't soften.
9. **TOC keeps in sync** — when a content trim adds/removes/renames a `##` section in a file that has (or now needs) a `## Contents` block, update the TOC in the same pass so it never drifts from the headings.
10. **Depth findings are report-only** — the reference-depth check never moves content; it surfaces the chain for the maintainer to flatten as a separate change.

---

## Execution

### Single skill mode

1. Read the skill file
2. Run the content bloat-signal analysis on the named skill AND both structural checks (TOC, reference depth)
3. Produce a **before/after line count**, a **summary of content changes** (what was cut and why, 1 line per change), a **TOC action** (added / already present / not needed under 100 lines), any **fallback removals** (the version-skew signal's disclosure), and any **duplication findings**, **pointer findings** (dangling pointers that could not be retargeted) or **depth findings** (all report-only). Add one line saying the cross-skill comparison did not run and that naming the peer skills runs it
4. Present the summary to the user with `AskUserQuestion`: "Apply these optimizations to {skill-name}?"
5. On approval, write the optimized file (content trim + TOC insertion), leaving in place any fallback the user asked to keep. Duplication, pointer and depth findings are reported, never auto-applied.

### Batch mode (no argument)

1. Read all skill files, sorted by line count descending (biggest bloat first)
2. **Content** optimization skips files under 80 lines ("Already lean — skipped"). **Structural** checks (TOC > 100 lines; depth) run on **every** file regardless — sub-80-line files included
3. For each file, produce the before/after line count, content change summary, TOC action, fallback removals, consumer↔partial duplication findings, pointer findings, and depth findings
4. After per-file analysis, run the cross-skill comparison (below)
5. Present a single consolidated summary table to the user:

```
| Skill | Before | After | Reduction | TOC | Depth findings |
|-------|--------|-------|-----------|-----|----------------|
```

6. Below the table, list every proposed fallback removal, so the user can keep one before approving. Then list every report-only duplication finding, pointer finding and depth chain (`{file} → {mid} → {leaf}`) as follow-up candidates — these are NOT applied by this skill.
7. Ask: "Apply all optimizations, or select specific skills?"
8. On approval, write all approved files (content trims + TOC insertions, leaving in place any fallback the user asked to keep; duplication findings, pointer findings and depth chains left for the maintainer)

### Named set mode (two or more names)

1. For each named file, run single skill mode steps 1–3, without the line about the cross-skill comparison
2. Run the cross-skill comparison (below)
3. Report and apply as batch mode steps 5–8: the consolidated table, the fallback removals and report-only findings below it, the "apply all or select" question, then the approved writes

### Cross-skill comparison

Runs in every pass that has two or more content targets (§ Pass Scoping): batch mode and named set mode. Compare the content targets with one another for cross-skill/twin duplication (for example, `fab-ff` ↔ `fab-fff`) and report duplicated-rule clusters, naming each cluster's owner and the files that can point at it (the ownership rule of the **Sibling duplication** signal). Together with the consumer↔partial findings from the per-file passes, all duplication findings are report-only; extraction or pointer reduction is a separate content-moving change.

---

## Constraints

- DO NOT change the logical behavior of any skill
- DO NOT remove error handling or edge case coverage
- DO NOT merge skills or move content between skills (beyond referencing `_preamble.md`)
- The reference-depth check is **report-only** — it never restructures or moves content (flattening a deep chain is a separate, content-moving change).
- If a skill is already under 80 lines, report it as "Already lean — skipped" for **content** optimization — but still run the **structural** checks on it. (The TOC check is a no-op below 100 lines — it adds nothing — while the depth check applies at any length; so a sub-80-line file is only ever flagged for a deep reference chain, never for a missing TOC.)
