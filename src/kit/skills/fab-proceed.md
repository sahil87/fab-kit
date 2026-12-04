---
name: fab-proceed
description: "Context-aware entry point — detects state, runs prefix steps (fab-new, fab-switch, git-branch as needed), then delegates to fab-fff. Takes no arguments — infers everything from conversation; use /fab-fff <change> to target a named change. Not for micro changes: a single-spot edit with no memory/spec impact and no behavior-contract change — make it directly and commit, no fab (when unsure, use fab); a follow-up tweak to a change still in flight is not new work — amend that change."
---

# /fab-proceed

Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

> `/fab-proceed` follows `_preamble.md` conventions but skips preflight/context loading itself — it delegates all pipeline context loading to `/fab-fff`.

## Contents

- Purpose
- Arguments
- State Detection
- Relevance Assessment
- Dispatch Behavior
- Error Handling
- Output
- Key Properties

---

## Purpose

Detect the current pipeline state and automatically run whatever prefix steps are needed (fab-new, fab-switch, git-branch) before handing off to `/fab-fff` for the full pipeline. Zero-argument, zero-flag — the skill infers everything from context. Idempotent — re-running detects completed steps and skips them.

Conversation context is the interpretive lens for any unactivated intakes that exist: an unactivated intake is only resumed when it is either clearly relevant to the current conversation or there is no competing conversation signal. An unrelated draft NEVER hijacks the pipeline when the current conversation is about a different topic.

---

## Arguments

None. `/fab-proceed` does not accept arguments or flags. Any arguments passed are silently ignored.

---

## State Detection

Detect the current state by executing the following checks. The skill MUST NOT prompt the user for input at any detection step — it either resolves automatically or errors. Steps 3 and 4 produce independent signals and MAY execute in either order; both feed into Step 5.

### Step 1: Active Change Check

```bash
fab resolve --folder --or-none
```

If it prints a folder name, an active change exists — capture it and go to Step 2. If it prints `(none)`, no change is active — skip Step 2 and proceed to Steps 3 and 4. (A non-zero exit is a real error — e.g. `fab/ directory not found`, an uninitialized project — not the no-active-change state: STOP and surface stderr per `_preamble.md`'s failure rule.)

### Step 2: Branch Check

*(Only runs when Step 1 found an active change.)*

Compare the current git branch with the resolved change folder name:

```bash
git branch --show-current
```

If the current branch matches the change folder name, the branch is already set up.

When Step 1 found an active change, Steps 3 and 4 SHALL NOT run — dispatch uses only the active-change rows of the dispatch table.

### Step 3: Conversation Classification

*(Only runs when no active change was found in Step 1.)*

Classify the prior conversation as **substantive** or **empty/thin**. Substantive means the conversation contains at least one of:

- Technical requirements
- Design decisions
- Specific values (config structures, API shapes, exact behaviors)
- Problem statements with enough detail to generate an intake

Anything else — greeting-only, chatty, literally empty — is **empty/thin**. This is the single classifier for `/fab-proceed`: there is no separate "thin but non-empty" tier, no word-count threshold, no domain-terminology match.

### Step 4: Unactivated Intake Scan

*(Only runs when no active change was found in Step 1.)*

Enumerate candidate intakes:

```bash
ls -d fab/changes/*/intake.md 2>/dev/null | grep -v archive/ | sed 's|fab/changes/||;s|/intake.md||' | sort -r
```

This lists non-archived change folders with intakes, full names sorted date-descending (deterministic tiebreak: `YYMMDD` prefix dominates, `XXXX-slug` tail breaks same-day ties). Retain the full list — the sort is used only for tiebreaks in Step 5, not to pre-pick a single candidate.

### Step 5: Dispatch Decision

Combine the signals from Steps 1–4 per the dispatch table below.

#### Dispatch Table

| Active change? | Branch matches? | Conversation | Unactivated intake? | Relevant? | Steps to run |
|----------------|-----------------|--------------|---------------------|-----------|--------------|
| Yes | Yes | — | — | — | `/fab-fff` only |
| Yes | No | — | — | — | `/git-branch` → `/fab-fff` |
| No | — | Substantive | None | — | `_intake` → `/fab-switch` → `/git-branch` → `/fab-fff` |
| No | — | Substantive | ≥1 | Clearly relevant | `/fab-switch` → `/git-branch` → `/fab-fff` |
| No | — | Substantive | ≥1 | Not clearly relevant | `_intake` → `/fab-switch` → `/git-branch` → `/fab-fff` (emit bypass notes) |
| No | — | Empty/thin | ≥1 | — | `/fab-switch` → `/git-branch` → `/fab-fff` (pick by date-recency) |
| No | — | Empty/thin | None | — | Error — stop |

The `_intake`-prefixed rows chain `/fab-switch` → `/git-branch`: the shared Create-Intake Procedure stops at intake `ready` and does NOT activate or branch (activate/branch is `/fab-new`'s call-site tail, not part of the procedure). So `/fab-proceed` runs the dedicated `/fab-switch` (activate) and `/git-branch` prefix steps to reach the same end state — active change + matching branch — that the prior full-`/fab-new` dispatch produced inline. The `/fab-switch`-relevant-intake rows already chained both; this makes the create-new rows symmetric.

The `Relevant?` column is evaluated only when Conversation is Substantive AND Unactivated intake is ≥1. In the Empty/thin + ≥1 intake row, no relevance check runs — pick the most-recent by `YYMMDD` prefix. This preserves the "resume yesterday's draft" flow, and is safe because an empty/thin conversation carries no competing signal that could conflict with the intake's content.

---

## Relevance Assessment

*(Applies only when Step 3 classified the conversation as Substantive AND Step 4 found ≥1 unactivated intake.)*

For each candidate intake, score its topical relevance to the current conversation:

1. Read the candidate's `intake.md`: title heading, `## Origin`, `## Why`, and `## What Changes` sections (at minimum). Do not rely on the folder slug alone — slugs are terse and routinely misrepresent content.
2. Judge topical overlap between each intake and the conversation. "Clearly relevant" requires shared topic, overlapping terminology, and consistent scope. Partial, vague, or tangential overlap MUST NOT qualify.
3. Classify each candidate as **clearly relevant** or **not clearly relevant**.
4. If ≥1 candidate is clearly relevant: select the best match. If multiple candidates are equally clearly relevant, use the date-descending full-folder-name tiebreak (`sort -r | head -1` — deterministic even among same-day changes).
5. If no candidate is clearly relevant: fall through to the create-new path (`_intake` → `/fab-switch` → `/git-branch`), and surface every scanned draft as a bypass note (see Bypass Notes).

### Asymmetric-Bias Rule

When a candidate's relevance is genuinely ambiguous (neither clearly relevant nor clearly unrelated), it MUST be classified as **not clearly relevant**. This biases toward creating a new intake.

The failure modes are asymmetric:

- **False positive** (activate unrelated draft): corrupts the draft and conflates two unrelated features in pipeline output — recovery requires manual rollback.
- **False negative** (create new when draft was relevant): leaves the draft intact — the user sees the bypass note and can run `/fab-switch <name>` to recover.

Biasing toward the recoverable failure is the design intent.

Relevance judgment is performed by the invoking agent inline — no external classifier, embedding index, or `fab` subcommand is added.

---

## Dispatch Behavior

### Subagent Dispatch (Prefix Steps)

Each prefix step SHALL dispatch a `general-purpose` subagent with the standard context per `_preamble.md` § Subagent Dispatch (core). Resolve and surface the assigned role immediately before dispatch, then use the YAML `model_alias`/`effort` native seams. A resolved `dispatch:` mapping (selected by the shared `dispatch.mode` capability ladder) is visible but not taken: gig role names are not pipeline stages accepted by `fab dispatch start`, and prefix steps have no `{stage}-result.yaml` contract. The prefix skill never executes `dispatch.command`.

| Prefix step | Resolve command |
|-------------|-----------------|
| `_intake` Create-Intake Procedure | `fab dispatch resolve session -o yaml` |
| `/fab-switch` | `fab dispatch resolve quick -o yaml` |
| `/git-branch` | `fab dispatch resolve quick -o yaml` |

The final `/fab-fff` invocation owns pipeline-stage dispatch under `_dispatch.md` § CLI-Adapter Dispatch.

#### Micro-Change Backstop (create-new rows only)

Runs immediately before the Create-Intake Dispatch below — only when the dispatch table selected a create-new (`_intake`) row. Resume and active-change paths never evaluate it (a follow-up to a change in flight is an amend, handled by the anti-trigger description text, not this check).

Evaluate the conversation's described change against the micro criteria owned by `fab-new.md` § Step -1: Micro-Change Backstop — read that section; the criteria are deliberately not restated here (owner-or-pointer, `fab/project/code-quality.md`).

- **Suppressed** when the conversation already carries an explicit user go-ahead (e.g., "use fab anyway", or the user explicitly asked to run the pipeline for this work) — conversation is this skill's inference surface; no argument or flag exists or is added.
- **Triggered** (all three criteria hold, no go-ahead): STOP with exactly:

  ```
  This looks like a direct fix — handle it without fab unless you want a tracked change. Say "use fab anyway" to proceed.
  ```

  This is a gate-failure-style stop, preserving the zero-prompt posture: no interactive prompt, no state created, and the skill does NOT perform the fix itself. A re-invocation after an explicit go-ahead dispatches the create-new path normally.

#### Create-Intake Dispatch

Runs when the dispatch table selects the create-new path (`_intake`): either substantive conversation + no intake, or substantive conversation + ≥1 intake but none clearly relevant — and the Micro-Change Backstop above did not stop the run. The create-an-intake sub-operation is routed through the shared `_intake` Create-Intake Procedure (the same Steps 0–9 `/fab-new` runs) in its `promptless-defer` mode — `/fab-proceed` decides *whether* to create an intake; `_intake` performs it. After it returns (intake at `ready`, not activated), the dispatch table chains `/fab-switch` → `/git-branch` to activate and branch.

1. Synthesize a description from the conversation (see Conversation Context Synthesis below). The synthesis MUST NOT pull from bypassed drafts — only the live conversation is the source.
2. **Resolve and dispatch** per the prefix-step role table above.
3. Dispatch subagent: read `.agents/skills/_intake/SKILL.md`, execute the **Create-Intake Procedure** with `{questioning-mode} = promptless-defer` and the synthesized description, passing `--skill fab-proceed` in the procedure's Step 3. `promptless-defer` is the defer-and-surface contract per `_srad.md` § Critical Rule (promptless-dispatch carve-out): the procedure asks NO questions; any would-be-asked decision lands in the intake's `## Assumptions` table as an Unresolved row with Rationale `Deferred — promptless dispatch`, and is listed in the subagent result. The procedure stops at intake `ready`; it does NOT activate or branch (those are `/fab-new`'s tail) — the `/fab-switch`/`/git-branch` prefix steps are dispatched separately per the dispatch table.
4. Capture the created change folder name **and any deferred Unresolved decisions** from the subagent result
5. **Surface deferred decisions**: before delegating to `/fab-fff`, emit one line per deferred decision (informational — `/fab-proceed` stays zero-prompt). The intake gate is the structural backstop: deferred Unresolved rows penalize the gate per `_srad.md` § Critical Rule (promptless-dispatch carve-out); a genuine unknown (scored with honestly-low dimensions) fails it and the pipeline stops normally for the user to resolve via `/fab-clarify`.

#### fab-switch Dispatch

Runs when the dispatch table selects `/fab-switch` (substantive + clearly relevant, or empty/thin + ≥1 intake).

1. **Resolve and dispatch** per the prefix-step role table above.
2. Dispatch subagent: read `.agents/skills/fab-switch/SKILL.md`, invoke `fab change switch "<change-name>"`
3. Capture the switch confirmation from the subagent result

#### git-branch Dispatch

Runs when the dispatch table selects `/git-branch`: the branch-mismatch row (active change, branch doesn't match), the `/fab-switch`-prefixed relevant-intake rows, and the `_intake`-prefixed create-new rows (which chain `/git-branch` after `/fab-switch` — see the dispatch-table note above).

1. **Resolve and dispatch** per the prefix-step role table above.
2. Dispatch subagent: read `.agents/skills/git-branch/SKILL.md`, follow its behavior for the active change
3. Capture the branch creation/checkout result from the subagent result

### Conversation Context Synthesis

When `/fab-proceed` dispatches the `_intake` Create-Intake Procedure (the create-new path), it SHALL synthesize a description from the conversation by extracting:

- **Decisions made** — specific choices with rationale
- **Alternatives rejected** — options considered and why they were ruled out
- **Constraints identified** — boundaries or requirements surfaced
- **Specific values agreed upon** — config structures, API shapes, exact behaviors

The synthesized description MUST be substantive enough for the Create-Intake Procedure to generate a complete intake without prompting. Do not fabricate details — capture what was said. Do not mix in content from bypassed drafts; if a bypassed draft contains overlapping details, ignore them during synthesis — the bypassed draft is left untouched for the user to reconcile later.

### fab-fff Terminal Delegation

The final `/fab-fff` invocation is NOT dispatched as a subagent — it is invoked via the Skill tool in the current context. This ensures `/fab-fff` runs in the main context with full user visibility of its output, confidence gates, and pipeline progress.

The skill SHALL NOT pass `--force` or any other flags to `/fab-fff`. If `/fab-fff` fails a confidence gate, it stops normally and the user intervenes.

---

## Error Handling

| Condition | Action |
|-----------|--------|
| Empty/thin conversation and no intake | Output: `Nothing to proceed with — start a discussion or run /fab-new (or /fab-draft) first.` Stop. |
| Micro-change backstop triggered (create-new row, all criteria hold, no go-ahead) | Stop with the direct-fix message (§ Micro-Change Backstop); no state created. Re-invoke after an explicit go-ahead ("use fab anyway") to proceed. |
| `_intake` (create-intake) subagent fails | Surface the error from the Create-Intake Procedure and stop. Do not proceed to further steps. |
| fab-switch subagent fails | Surface the error from fab-switch and stop. |
| git-branch subagent fails | Surface the error from git-branch and stop. |
| fab-fff gate failure | `/fab-fff` stops normally with its own gate failure message. `/fab-proceed` does not retry or bypass the gate. |

Errors from any sub-skill propagate to the user and halt execution. The skill does not retry failed steps. When a decision is genuinely irresolvable (e.g., malformed intake files that cannot be parsed for relevance), the skill SHALL error with a descriptive message rather than prompt — the zero-prompt posture applies to error paths as well.

---

## Output

```
/fab-proceed — detecting state...

{Bypass notes, if any — one line per bypassed draft, emitted BEFORE any step reports}

{Step reports, one per line — only for steps actually executed}

Handing off to /fab-fff...
{fab-fff takes over and produces its own output}
```

### Bypass Notes

Emitted only when the dispatch table selected the create-new path (`_intake`) despite ≥1 unactivated intake being present (the "Substantive + ≥1 intake + Not clearly relevant" row). For each scanned unactivated intake, emit one line using this exact wording:

```
Note: unactivated draft {name} exists — not relevant to current conversation, left untouched.
```

When multiple drafts are bypassed, Note lines SHALL be emitted in date-descending order (matching the scan order). Bypass notes appear BEFORE any step reports so the reader sees context before action.

When the skill activates an existing intake (the "clearly relevant" row or the "empty/thin + ≥1 intake" row), or when no unactivated intakes were scanned, NO bypass notes are emitted.

### Step Report Format

Only for steps actually executed:

- `Created intake: {change-name}` (when the `_intake` Create-Intake Procedure ran)
- `Activated: {change-name}` (when `/fab-switch` ran)
- `Branch: {branch-name} ({action})` (when `/git-branch` ran; action = created / checked out / already active)
- `Deferred: {decision summary}` (one line per Unresolved decision the `_intake` subagent recorded as `Deferred — promptless dispatch` — emitted after the step reports, before the handoff line)

When only `/fab-fff` is needed (active change + matching branch), output shows only the detecting-state line and the handoff line before `/fab-fff` output.

---

## Key Properties

| Property | Value |
|----------|-------|
| Arguments | None |
| Flags | None |
| Requires active change? | No — can create one from conversation context or activate a relevant draft |
| Runs preflight? | No — delegates to `/fab-fff` |
| Read-only? | No — may create change, switch pointer, create branch |
| Idempotent? | Yes — re-running detects completed steps and skips them |
| Advances stage? | No directly — `/fab-fff` handles stage advancement |
| Outputs Next line? | Inherits from `/fab-fff` |
| Micro-change backstop? | Create-new rows only — stop-with-message, zero-prompt preserved (criteria owned by `fab-new.md` § Step -1) |
