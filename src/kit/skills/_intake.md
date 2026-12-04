---
name: _intake
description: "Shared Create-Intake Procedure (Steps 0–9) for fab-new, fab-draft, and fab-proceed, parameterized by questioning mode (interactive | promptless-defer). Owns the Intake Generation Procedure, plus interactive pre-flight, arguments, output, and error handling for fab-new and fab-draft."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Shared Create-Intake Procedure

> This shared pre-boundary procedure receives one consumer-bound parameter:
>
> | `{questioning-mode}` | Consumers | Step 8 behavior |
> |----------------------|-----------|-----------------|
> | `interactive` | `/fab-new`, `/fab-draft` | Ask via SRAD; no fixed cap, conversational mode at 5+ Unresolved |
> | `promptless-defer` | `/fab-proceed` create-new dispatch | Record would-be questions as deferred Unresolved rows per `_srad.md` |
>
> Step 8 is the only fork in the procedure. **Call sites retain** the decision whether to create an intake and their own post-procedure actions, including `/fab-new` activation and branch Steps 10–11.
>
> Pre-flight, Arguments, Output, and Error Handling below apply to the interactive consumers, `/fab-new` and `/fab-draft`. A `promptless-defer` dispatch receives a synthesized description, skips these interactive sections (including the description prompt and output block), and follows its caller's output and error handling.
>
> Step 5 uses the Intake Generation Procedure below. Consumers declare or load `_srad.md` for Step 8. This partial carries no `helpers:` frontmatter.

## Contents

- Pre-flight
- Arguments
- Create-Intake Procedure (Steps 0–9)
- Intake Generation Procedure
- Output
- Error Handling

---

## Pre-flight

1. Verify `fab/project/config.yaml` and `fab/project/constitution.md` exist
2. **If either missing, STOP**: `fab/ is not initialized. Run /fab-setup first to bootstrap the project.`

---

## Arguments

- **`<description>`** *(required)* — natural language, Linear ticket ID (`DEV-988`), or backlog ID (`90g5`)

If no description: ask *"What change do you want to make?"*

---

## Create-Intake Procedure (Steps 0–9)

### Step 0: Parse Input

Detect input type (check in order):

1. **Linear ticket ID** (`[A-Z]+-\d+`) — fetch via `mcp__claude_ai_Linear__get_issue`; extract title, description, state, labels, branchName. On failure, fall back to natural language.
2. **Backlog ID** (`[a-z0-9]{4}`) — read `fab/backlog.md`, search for `\[{id}\]`. Check for an optional `[ISSUE_ID]` bracket immediately after (e.g., `[ni3o] [DEV-1011]`); if found, extract and fetch per #1. Store backlog ID for folder name.
3. **Natural language** — use as-is

### Step 1: Generate Slug

Generate a 2-6 word slug (lowercase, hyphen-joined, no articles/prepositions) from the description. The slug SHALL NOT include the Linear issue ID — it contains only the descriptive portion (e.g., `add-oauth`). This slug is passed to `fab change new` as the `--slug` value.

### Step 2: Gap Analysis

Check for existing mechanisms or scope concerns covering the idea. If covered: present findings, let user decide. If not: proceed.

### Step 3: Create Change

**Re-run / collision check** (only when a backlog or Linear ID was detected in Step 0): before creating, check whether a non-archived change already exists for that ID. The mechanism differs by ID type:

- **Backlog ID** (4-char — embedded in the folder-name prefix): `fab resolve --id {id} --or-none` — then compare its stdout (the canonical 4-char ID of the matched change, or `(none)` when nothing matches) for **equality** with `{id}`. `(none)` ⇒ no existing change for this ID (it can never equal a 4-char ID, so the compare naturally rejects it). Only an exact ID match names an existing change for this ID; resolution is substring-based, so `{id}` occurring inside another change's *slug* also resolves — with a different canonical ID — and MUST NOT route to resume. On an exact match, get the folder name via `fab resolve --folder {id}`.
- **Linear ID** (never in folder names — slugs exclude issue IDs; the ID is recorded only in `.status.yaml` `issues` arrays): `grep -lw "{ISSUE_ID}" fab/changes/*/.status.yaml 2>/dev/null` — `-w` anchors on word boundaries so `DEV-123` does not match `DEV-1234`; the single-level glob naturally excludes `fab/changes/archive/`; a match's parent folder is the existing change.

If a check finds an existing change, do NOT create a duplicate — **route to resume**: report `Change {name} already exists for [{id}].` and point the user to `/fab-switch {name}` then `/fab-continue` (whose intake-`active` dispatch row regenerates a missing intake, recovering an interrupted creation). STOP. (For backlog IDs, `fab change new`'s `Change ID already in use` error remains the safety net if this check is skipped; Linear re-runs have no CLI safety net — no `--change-id` is passed — so this scan is the only collision guard.)

**Natural-language re-run semantics**: a natural-language description intentionally creates a **new change on every run** (fresh random ID) — there is no dedup for NL input.

Run `fab change new` with appropriate flags:
- `--slug <slug>` — the slug from Step 1 (descriptive only, no issue ID)
- `--change-id <4char>` — only if a backlog ID was detected in Step 0 (the 4-char backlog ID becomes the change ID)
- `--skill <name>` — `fab-new`, `fab-draft`, or `fab-proceed` for its create-new dispatch
- `--log-args <description>` — the original description text

Capture the folder name from stdout. The command handles date generation, random ID generation (if no `--change-id`), collision detection, directory creation, `created_by` detection, `.status.yaml` initialization, and command logging under the skill's name when `--log-args` is provided.

If a Linear ticket was detected in Step 0, record the issue ID via `fab status`:
`fab status add-issue {name} DEV-988` (using the actual detected ID).

### Step 4: Conversation Context Mining

This step is the load-bearing **context-flush at the boundary**: intake is the single context-bearing boundary in the pipeline (everything after it runs as a dispatched subagent reading only the intake artifact). Capturing the live conversation's decisions here is what transfers that context across the boundary — it is not merely a scoring optimization.

Before generating the intake, scan the current conversation for prior discussion of this change's topic — whether from `/fab-discuss`, `/fab-incognito`, free-form exploration, or any conversation that preceded the invoking skill's invocation. Extract:

- **Decisions made** — specific choices with rationale (e.g., "OAuth2 over SAML because no enterprise requirement")
- **Alternatives rejected** — options considered and why they were ruled out
- **Constraints identified** — boundaries or requirements surfaced during discussion
- **Specific values agreed upon** — config structures, API shapes, exact behaviors

Encode extracted decisions as Certain or Confident assumptions in the intake's Assumptions table with rationale referencing the discussion (e.g., "Discussed — user chose X over Y"). These feed directly into SRAD scoring and reduce downstream ambiguity.

If no prior discussion exists in the conversation, skip this step — behavior is identical to a cold invocation.

### Step 5: Generate `intake.md`

Load context per `_preamble.md` Layer 1 and follow the [Intake Generation Procedure](#intake-generation-procedure). Incorporate any decisions extracted in Step 4.

### Step 6: Verify Change Type

`change_type` is recomputed by `fab status refresh` (self-healed at the transition seams — `fab status advance`/`finish`, `fab preflight`), using word-boundary keyword regexes evaluated in order — `fix` → `refactor` (incl. "redesign") → `docs` → `test` → `ci` → `chore` — defaulting to `feat`. Do NOT run a manual keyword inference: refresh only re-infers when `change_type_source` is absent or `inferred`, so an explicit override sticks.

1. **Verify** the result by reading `change_type` from the change's `.status.yaml` (e.g., `grep '^change_type:' fab/changes/{name}/.status.yaml`) — `fab preflight` does not emit this field
2. **Override only if wrong**: `fab status set-change-type {name} <type>` — this marks `change_type_source: explicit`, which `fab status refresh` never overwrites

### Step 7: Confidence

1. Run `fab score --stage intake <change>` in normal mode, never `--check-gate`; it persists the authoritative intake score to `.status.yaml` without an `indicative` flag.
2. Display stdout's score and breakdown; `/fab-switch`, `/fab-status`, `fab change list`, and the flat 3.0 intake gate consume the persisted score without recomputation.
3. Use the output format `Confidence: {score} / 5.0 ({N} decisions)`.

### Step 8: SRAD-Based Question Selection *(the parameterized step)*

This is the sole step that varies by `{questioning-mode}`.

- **`{questioning-mode} = interactive`** (used by `/fab-new`, `/fab-draft`): Apply SRAD (`_srad.md`). No fixed question cap — SRAD scoring determines count. Zero questions for clear inputs. **Conversational mode**: when 5+ Unresolved, ask one at a time until resolved or user signals done.

- **`{questioning-mode} = promptless-defer`** (used by `/fab-proceed`'s dispatch): apply `_srad.md` § Critical Rule's promptless-dispatch carve-out instead of asking. Return every deferred Unresolved row in the subagent result so `/fab-proceed` can surface it.

### Step 9: Advance Intake to Ready

After all intake work is complete (generation, type verification, confidence, questions), advance intake to `ready`:

```bash
fab status advance {name} intake
```

This signals that the intake artifact exists and is open for `/fab-clarify` refinement. What happens next is the **call site's** responsibility (activate + branch, or stop at ready, or hand the deferred decisions to the dispatcher) — see the consumer's own tail.

---

## Intake Generation Procedure

> **Generation rule**: The intake is a state transfer document — the downstream apply-entry agent
> (which co-generates `plan.md`) has NO shared context beyond this file and the always-loaded
> config/constitution/memory. Every section must contain enough concrete detail (examples, code blocks,
> specific values, exact behavior descriptions) for an agent with no conversation history to generate a
> complete plan (requirements + tasks + acceptance). If a design decision was discussed with specific
> values — include them verbatim. Do not summarize or abstract.

1. Read the template from `$(fab kit-path)/templates/intake.md`
2. Fill in metadata fields:
   - `{CHANGE_NAME}`: Human-readable name from the description
   - `{YYMMDD-XXXX-slug}`: The change folder name
   - `{DATE}`: Today's date
3. For each section (Origin, Why, What Changes, Affected Memory, Impact, Open Questions):
   - Write substantively — no placeholder text, no single-sentence descriptions
   - Include concrete examples: code blocks, YAML snippets, specific file paths, exact behavior
   - The "What Changes" section should be the most detailed — use subsections per change area
   - If a design includes specific values (config structure, template content, validation questions), reproduce them in full
4. Append `## Assumptions` exactly per `_srad.md` § Assumptions Summary Block (including its artifact-vs-output zero rule)
5. Write the completed intake to `fab/changes/{name}/intake.md`

---

## Output

Use this shared block. Insert any consumer-specific lines after `Confidence:` and before the Assumptions summary.

```
{if Linear: "Fetching Linear issue DEV-988...\n"}
{if backlog: "Reading fab/backlog.md for [90g5]...\nFound: DEV-988 ...\n"}
Created fab/changes/{name}/

## Intake: {Change Name}

{intake content}

Intake complete.

Confidence: {score} / 5.0 ({N} decisions)

{if assumptions: "## Assumptions\n\n| # | Grade | Decision | Rationale | Scores |\n..."}

Next: {per state table — intake state, with the consumer’s activation convention}
```

> Follow `_srad.md` § Assumptions Summary Block for how to render and persist the summary.

---

## Error Handling

| Condition | Action |
|-----------|--------|
| Config/constitution missing | Abort: "Run /fab-setup first." |
| No description | Ask for one |
| Intake template missing | Abort: "Kit may be corrupted." |
| `fab change new` collision (`Change ID already in use` — backlog IDs only; Linear collisions are caught by Step 3's issues-array scan) | Route to resume: point to `/fab-switch {existing-name}` then `/fab-continue` — do not retry creation (Step 3's collision check normally catches this first) |
| `fab change new` failure (other) | Surface stderr output to user and stop |
| Linear ticket not found / API error | Warn, treat as natural language |
| Backlog ID not found | Abort with guidance |
| `fab/backlog.md` missing | Abort: "Use natural language or Linear ID instead." |
