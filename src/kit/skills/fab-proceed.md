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

---

## Purpose

Detect the pipeline state, run any required prefix steps, and hand off to `/fab-fff`. Reruns skip steps already completed.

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

Use a returned folder name in Step 2. On `(none)`, go to Steps 3 and 4. On error, follow `_preamble.md` § Common fab Commands (Failure rule).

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

Classify every other conversation as **empty/thin**. Use these criteria without word-count or terminology thresholds.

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

Use § Relevance Assessment for substantive conversations with candidate intakes. For empty/thin conversations, pick the newest draft in the Step 4 scan order.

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

Classify ambiguous matches as **not clearly relevant** and follow the corresponding row in § Dispatch Table. Make this judgment inline without an external classifier, index, or CLI.

---

## Dispatch Behavior

### Subagent Dispatch (Prefix Steps)

For each prefix step, follow `_preamble.md` § Subagent Dispatch (core) to resolve the assigned role below and dispatch a `general-purpose` subagent with the standard context and native model and effort seams. Use the native arm for prefix roles even when resolution shows `dispatch:`. Skip `fab dispatch start` and never execute `dispatch.command`. Prefix steps have no stage-result YAML contract.

| Prefix step | Resolve command |
|-------------|-----------------|
| `_intake` Create-Intake Procedure | `fab dispatch resolve session -o yaml` |
| `/fab-switch` | `fab dispatch resolve quick -o yaml` |
| `/git-branch` | `fab dispatch resolve quick -o yaml` |

For the pipeline handoff, see § fab-fff Terminal Delegation.

#### Micro-Change Backstop (create-new rows only)

Run immediately before § Create-Intake Dispatch for create-new rows only.

Evaluate the described change using only the micro-change criteria and tie-breaker in `fab-new.md` § Step -1: Micro-Change Backstop.

- **Suppressed** when the conversation already carries an explicit user go-ahead, such as "use fab anyway" or a request to run the pipeline for this work.
- **Triggered** (all three criteria hold, no go-ahead): STOP with exactly:

  ```
  This looks like a direct fix — handle it without fab unless you want a tracked change. Say "use fab anyway" to proceed.
  ```

  Stop without prompting, creating state, or making the fix. A rerun with the user's go-ahead follows the create-new row.

#### Create-Intake Dispatch

Use the `_intake` row in § Dispatch Table after the micro-change check.

1. Prepare the description per § Conversation Context Synthesis.
2. Resolve and dispatch using the prefix-step table.
3. In the worker, read `.agents/skills/_intake/SKILL.md` and run the Create-Intake Procedure in `promptless-defer` mode with the synthesized description. Pass `--skill fab-proceed` in its Step 3. Use `_srad.md` § Critical Rule for deferred decisions.
4. Capture the folder name and deferred Unresolved decisions. Continue with the activation and branch steps from § Dispatch Table. Surface each deferred decision before handoff per § Step Report Format. For the gate's treatment of these decisions, see `_cli-fab.md` § fab score (extended) and `_srad.md` § Critical Rule.

#### fab-switch Dispatch

Run for rows selecting `/fab-switch`.

1. **Resolve and dispatch** per the prefix-step role table above.
2. Dispatch subagent: read `.agents/skills/fab-switch/SKILL.md`, invoke `fab change switch "<change-name>"`
3. Capture the switch confirmation from the subagent result

#### git-branch Dispatch

Run for rows selecting `/git-branch`.

1. **Resolve and dispatch** per the prefix-step role table above.
2. Dispatch subagent: read `.agents/skills/git-branch/SKILL.md`, follow its behavior for the active change
3. Capture the branch creation/checkout result from the subagent result

### Conversation Context Synthesis

When `/fab-proceed` dispatches the `_intake` Create-Intake Procedure (the create-new path), it SHALL synthesize a description from the conversation by extracting:

- **Decisions made** — specific choices with rationale
- **Alternatives rejected** — options considered and why they were ruled out
- **Constraints identified** — boundaries or requirements surfaced
- **Specific values agreed upon** — config structures, API shapes, exact behaviors

Give the procedure enough detail to generate the intake without prompting. Use only conversation evidence and leave bypassed drafts untouched.

### fab-fff Terminal Delegation

Invoke `/fab-fff` via the Skill tool in the current session with no arguments or flags. It owns gate handling, pipeline output, and the closing `Next:` line.

---

## Error Handling

| Condition | Action |
|-----------|--------|
| Empty/thin conversation and no intake | Output: `Nothing to proceed with — start a discussion or run /fab-new (or /fab-draft) first.` Stop. |

Surface sub-skill errors and stop. Skip automatic retries or gate bypasses. If a decision is irresolvable (e.g., an intake cannot be parsed for relevance), stop with a descriptive error without prompting.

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

When § Dispatch Table calls for bypass notes, emit one line per scanned draft in scan order, before step reports:

```
Note: unactivated draft {name} exists — not relevant to current conversation, left untouched.
```

### Step Report Format

Only for steps actually executed:

- `Created intake: {change-name}` (when the `_intake` Create-Intake Procedure ran)
- `Activated: {change-name}` (when `/fab-switch` ran)
- `Branch: {branch-name} ({action})` (when `/git-branch` ran; action = created / checked out / already active)
- `Deferred: {decision summary}` (one line per Unresolved decision the `_intake` subagent recorded as `Deferred — promptless dispatch` — emitted after the step reports, before the handoff line)

When only `/fab-fff` is needed (active change + matching branch), output shows only the detecting-state line and the handoff line before `/fab-fff` output.
