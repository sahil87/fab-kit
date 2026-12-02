# Intake: Dispatch min_rows Default 18

**Change**: 261202-7l6i-dispatch-min-rows-default-18
**Created**: 2026-12-02

## Origin

Conversational — dispatched by `/fab-proceed` (promptless-defer) from a user discussion that had already settled the decision. The user's request, synthesized:

> Lower the built-in default of `dispatch.min_rows` from **20 to 18**. Nothing else about the geometry floor changes.

Key decisions reached in the conversation (user-made):

1. **Pure defaults bump** — `dispatch.min_rows: 20 → 18` in `src/go/fab/defaults.yaml`. `min_cols: 50`, `column_width: 45`, `mode: native`, `reap_done: true` unchanged.
2. **Value 18, not 19** — 19 is the exact minimum that would have passed the observed case (39 / 2 = 19); the user chose 18 for one row of margin, after the trade-offs below were put to them.
3. **Alternatives rejected** — keep the default at 20 and have users set it per machine (`fab config set --system dispatch.min_rows 18`) or make their window taller. Both remain valid per-user workarounds, but the user wants the default itself changed.
4. **Footprint** — mirror the archived precedent `260909-tdij-pane-geometry-defaults-45-50` (the `column_width` 40→45 / `min_cols` 60→50 bump): a pure defaults bump plus a doc sweep whose class is defined up front by a repo-wide grep and re-run before finishing apply. That change explicitly left `min_rows` at 20; it has been 20 since the floor was introduced in `260906-cxe0-pane-dispatch-geometry-floor`.

## Why

**The observed case.** In a pane-mode pipeline run in another repo, the review worker opened in its own tmux window (`fab-<id>-review`) instead of as a pane in the worker column. Diagnosis:

- The apply worker's pane is deliberately kept alive until review passes — it is the rework resume target (`_preamble.md` § CLI-Adapter Dispatch step 3, stage-aware reap) — so the review worker is **always a stacking split under the apply pane**.
- `SplitBelowFloor` / `plannedWorkerSize` (`src/go/fab/internal/dispatch/pane_mode.go`) price a stacking split at `cols = sibling pane width`, `rows = sibling pane height / 2`.
- The apply pane was ~39 rows tall and ~70 cols wide. Width passed (70 ≥ 50). Rows: 39 / 2 = 19 < 20 → demoted to a manually-sized window (`pane.OpenManualWindow`, 200×50). It missed **by one row**, on an ordinary desktop browser-hosted terminal — not the phone-shrunk window the floor was designed for.

**Structural consequence.** Because apply is held open through review, a review pane needs the worker column to be ≥ 2 × `min_rows` rows tall. With 20 that is **40 rows**; with 18 it is **36 rows**. At 20 the floor demotes the review stage on very ordinary terminal heights, which defeats the "workers as panes beside the agent you are watching" design for exactly the stage pair that always stacks.

**If we don't fix it.** Every user whose worker column is 36–39 rows tall sees review (and any other stacked worker) pop out into a separate window on every run, and must discover and override `dispatch.min_rows` machine-wide to get the documented pane behaviour.

**Why this approach.** The floor's height half is already a policy knob with a single value source; changing its default is entirely within existing policy — no Go logic, no formula change, no new keys, no migration (it is a default; an explicit override in any project or system config keeps winning).

## What Changes

### 1. The single value source — `src/go/fab/defaults.yaml`

```yaml
dispatch:
  mode: native
  column_width: 45
  min_cols: 50
  min_rows: 18   # was 20
  reap_done: true
```

This is the **only** place the value is defined. `internal/config`'s `init()` assigns it into `config.DefaultDispatchMinRows` (a var carrying no literal); `internal/configref`'s `dispatch.min_rows` row takes its `Default` from that var. No Go file holds a literal copy of the *value* — but see §4 for the prose `Description` string.

### 2. ZERO Go logic change

`src/go/fab/internal/dispatch/pane_mode.go` (`SplitBelowFloor`, `plannedWorkerSize`, `splitPlacement`) and `src/go/fab/internal/pane/create.go` (`splitArgs`, `OpenManualWindow`, the `ManualWindowCols`/`ManualWindowRows` 200×50 constants) stay byte-for-byte identical. The pricing formulas (carve = `window_width × column_width / 100` cols × window height; stack = sibling width × sibling height / 2, Go integer division), "a dimension exactly at the floor passes", "width is named when both dimensions fail", and the fail-open probe are untouched.

Resulting behaviour with the new default (integer division):

| Case | Priced rows | vs floor 18 (was 20) | Outcome |
|------|-------------|----------------------|---------|
| Stack under a 39-row apply pane (the observed case) | 39 / 2 = 19 | ≥ 18 | **splits** (was: demoted, 19 < 20) |
| Stack under a 36-row sibling | 18 | = 18 | splits (exactly at the floor passes) — the new minimum column height for a stacked worker |
| Stack under a 35-row sibling | 17 | < 18 | demotes: `window WxH too short for a stacked split (17 rows < 18): opening worker in its own window` |
| Carve in an 18-row window | 18 (full window height) | = 18 | carves a column (was: own window, 18 < 20) |
| Carve in a 17-row window | 17 | < 18 | demotes as before |

Effects discussed with the user:

- Stacked workers split whenever the sibling pane is **≥ 36 rows** (was 40).
- The first (carving) worker: a window only 18 rows tall now gets a carved column rather than its own window (carving is priced at the window's full height).
- tmux spends one row on the separator of an even `-v` split, so a 36-row sibling actually yields panes of **17 and 18 rows** while the floor prices the new worker as 18. The pricing formula is NOT changed to account for this (out of scope — formulas unchanged).
- **NOT verified**: how the agent TUIs (Claude Code, Codex) behave at 17–18 rows. Flagged in discussion as "worth one manual look"; the user proceeded with 18 regardless. This is recorded as an open, unverified point (see Open Questions) — no result is claimed.

### 3. Pinned drift-guard tests (values only; `go test ./...` under `src/go/fab` must pass)

- `src/go/fab/internal/config/defaults_test.go` — `TestDefaultsFileDispatchBlockIsPinned` (the pin lives in `internal/config` now, not `internal/agent` as in the tdij precedent): `d.MinRows != 20` → `!= 18`, and the message `…, min_rows 20` → `min_rows 18`. `TestConfigDispatchDefaultsMatchDefaultsFile` compares the injected var to the parsed file with no literals — passes unchanged and is the wiring guard.
- `src/go/fab/cmd/fab/dispatch_open_test.go` — `TestDispatchOpen_BelowFloorDemotesToSizedWindow` doc comment "below the 50x20 floor" → "below the 50x18 floor". Its 80x24 window demotes on **width** (36 cols < 50), and 24 ≥ 18 rows, so `wantWarning` (`window 80x24 too narrow for a 45% column (36 cols < 50): …`) is unchanged.
- `src/go/fab/internal/configupgrade/configupgrade_test.go` — renders the expected fence from `config.DefaultDispatchMinRows` (no literal); unchanged, but `TestGeneratedSystemParagraphCatalogIncludesCurrentRenderer` will fail until §5's digest is appended.
- `src/go/fab/internal/config/config_test.go` — project/system `min_rows` literals are `25` and `30`, both distinct from the new default 18 — leave them.
- **Not in the class** (leave untouched): `src/go/fab/internal/dispatch/dispatch_test.go`'s `SplitBelowFloor` table cases pass explicit `minRows` arguments (`…, 35, 80, 20`, `19 rows < 20`, `15 rows < 20`, `200x20`, `127x16`) — they exercise the pure function, not the default; tdij precedent left the equivalent explicit-argument cases alone.

### 4. Go prose string (no behaviour)

- `src/go/fab/internal/configref/configref.go` — the `dispatch.min_rows` row's `Description` ends with the literal "Default 20." → "Default 18." (rendered by `fab config explain`/`show`; prose, not the value source — tdij changed the sibling "Default 60." → "Default 50." the same way).

### 5. New fence-advert digest — `src/go/fab/internal/configupgrade/configupgrade.go`

`knownGeneratedSystemParagraphDigests` is the append-only, byte-exact catalog of every paragraph `fab config init --system` has ever rendered. The dispatch advert paragraph embeds `#   min_rows: <default>`, so the new default produces a new paragraph identity. Procedure (tdij / PR #654 precedent):

1. After editing `defaults.yaml`, run `go test ./internal/configupgrade -run TestGeneratedSystemParagraphCatalogIncludesCurrentRenderer` under `src/go/fab`; copy the reported missing digest.
2. Demote the existing two-line comment (`// Current dispatch advert with the column_width 45 / min_cols 50 defaults` / `// (260909-tdij).`) to historical wording (drop "Current", e.g. `// Dispatch advert with the column_width 45 / min_cols 50 / min_rows 20 defaults (260909-tdij).`).
3. Append directly after it: `// Current dispatch advert with the min_rows 18 default (261202-7l6i).` plus the digest line. **Never remove an older digest.**

### 6. Canonical skill sources (`src/kit/skills/`, never the deployed copies)

- `src/kit/skills/_preamble.md` § Always Load, the `fab/project/config.yaml` bullet (~line 54): "the split geometry floor; defaults `50`/`20`" → "defaults `50`/`18`".
- `src/kit/skills/_cli-fab-pane.md` § fab dispatch (the two-tier tmux hierarchy / Geometry floor paragraph, ~line 250): "`dispatch.min_cols`/`dispatch.min_rows` (defaults 50/20)" → "(defaults 50/18)".
- `src/kit/skills/_cli-fab.md` — re-verified: it does **not** state the `min_rows` value (only mentions the key); no edit.

`.agents/skills/` and `.claude/skills/` are regenerated by `fab sync` and are not edited (Constitution V).

### 7. Memory restatements (`docs/memory/`)

`docs/memory/runtime/dispatch.md` § Split placement:
- "defaults **50 cols × 20 rows**" → "**50 cols × 18 rows**".
- Scenario "a below-floor split demotes to a manually-sized window": GIVEN "floor 50x20" → "floor 50x18". The example `100x16` window and its warning `window 100x16 too narrow for a 45% column (45 cols < 50)` stay **unchanged** — verified: 16 < 18 still fails height too, so the "both dimensions fail, width is named" property of the example still holds.

`docs/memory/_shared/configuration.md`:
- Line ~34, the `fab config explain --json` (ff2v) paragraph: "`dispatch.min_rows`: `20`" → "`18`".
- § `dispatch` bullet "**`min_cols` / `min_rows`** (ints, defaults `50` / `20` …" → "`50` / `18`".
- § Design Decisions → "Dispatch Scalars Carry Their Typed Defaults" and "Dispatch Defaults Are Init-Injected from `defaults.yaml`": the value lists `min_rows: 20` → `min_rows: 18`. Hydrate MAY append `261202-7l6i-dispatch-min-rows-default-18` to their *Introduced by*/*Updated by* lines and MAY record the stacked-review rationale (apply held through review ⇒ worker column must be ≥ 2 × `min_rows`) as a one-line note.

### 8. Spec restatements (`docs/specs/`, value-only — the design intent is unchanged)

- `docs/specs/architecture.md` config walkthrough: "`dispatch.min_cols` / `dispatch.min_rows` (optional, defaults 50/20)" → "50/18"; the YAML block `min_rows: 20` → `min_rows: 18`.
- `docs/specs/config.md`: the two enumerations of the five dispatch defaults (`min_rows: 20` at ~line 76; "`dispatch.min_rows`' `20`" at ~line 102) → `18`.
- `docs/specs/glossary.md`: the `dispatch.min_cols` / `dispatch.min_rows` row "defaults `50`/`20`" → "`50`/`18`".
- `docs/specs/harness-adapters.md` § pane adapter (~line 210): "geometry floor** (defaults 50/20)" → "(defaults 50/18)".

### 9. The regenerated project fence — `fab/project/config.yaml`

The commented dispatch advert inside the `>>> fab reference (kit 2.31.2) >>>` fence must read `#   min_rows: 18`. Per tdij precedent: regenerate with `fab config upgrade` from a **locally built** binary (`go build ./cmd/fab` under `src/go/fab`), since the installed `fab` (2.32.0) renders its own embedded default; if that run changes anything beyond the one value line (e.g. the fence header version), revert the noise and keep only `#   min_rows: 18` — release commits own the header. Equivalent: hand-edit that one line to the identical renderer output.

### 10. Sibling-sweep definition (code-quality.md § Sibling Sweeps)

The class was defined **up front** by a repo-wide grep on `9cf118ae` (excluding `.git`, `.agents`, `.claude`, `fab/changes`, `docs/**/archive`) for `min_rows: 20`, `min_rows.{0,40}20`, `50/20`, `` `50`/`20` ``, `` `50` / `20` ``, `50x20`, `× 20 rows`, `20 rows`, `< 20)`, `Default 20.`, `MinRows != 20`. Every in-class hit is enumerated in §§1–9. Out-of-class hits: `dispatch_test.go` explicit arguments (§3), and unrelated SRAD "composite < 20" / "80/50/20" prose (`_srad.md`, `_cli-fab.md`, `docs/specs/srad.md`, `docs/specs/glossary.md:116`, `docs/memory/pipeline/*`, `score_test.go`). No hits in `README.md`, `docs/site/`, testdata/golden files, or `fab/backlog.md`. Before finishing apply, **re-run the same grep** and confirm only the out-of-class hits and the historical `configupgrade.go` digest comment remain.

### Out of scope

- `min_cols` (50), `column_width` (45), `mode`, `reap_done`, or any other `defaults.yaml` value.
- The `ManualWindowCols`/`ManualWindowRows` constants (200×50).
- The pricing formulas in `plannedWorkerSize` (including any separator-row correction for even `-v` splits).
- New config keys; a config migration (it is a default — explicit overrides keep winning; the fence advert is commented-out reference text).
- The user's `~/.fab-kit/config.yaml` system fence (regenerated by the user's own `fab config upgrade` after release).
- A release/version bump.

## Affected Memory

- `runtime/dispatch`: (modify) § Split placement — floor default **50 cols × 18 rows**; the below-floor scenario's GIVEN floor `50x18` (example `100x16` window and warning unchanged)
- `_shared/configuration`: (modify) the ff2v `fab config explain --json` default list, § `dispatch` `min_cols`/`min_rows` bullet (`50` / `18`), and the value lists in the two Design Decisions entries ("Dispatch Scalars Carry Their Typed Defaults", "Dispatch Defaults Are Init-Injected from `defaults.yaml`")

## Impact

**Code (value/prose only, no logic):** `src/go/fab/defaults.yaml`; `src/go/fab/internal/configref/configref.go` (Description prose); `src/go/fab/internal/configupgrade/configupgrade.go` (one appended digest + comment demotion).

**Tests:** `src/go/fab/internal/config/defaults_test.go`, `src/go/fab/cmd/fab/dispatch_open_test.go` (comment only). Verification: from `src/go/fab`, scope first to `go test ./internal/config ./internal/configref ./internal/configupgrade ./internal/dispatch ./internal/pane ./cmd/fab`, then `go test ./...`. Constitution VII: tests are updated to the new spec value, not the implementation bent to the tests.

**Kit skills:** `src/kit/skills/_preamble.md`, `src/kit/skills/_cli-fab-pane.md` (prose-only value restatements; no flow/tool/sub-agent change; no CLI signature change).

**Docs:** `docs/memory/runtime/dispatch.md`, `docs/memory/_shared/configuration.md`, `docs/specs/architecture.md`, `docs/specs/config.md`, `docs/specs/glossary.md`, `docs/specs/harness-adapters.md`.

**Generated:** `fab/project/config.yaml` fence (one commented value line).

**Runtime effect:** only pane-mode dispatches whose priced worker height is 18 or 19 rows change outcome (they now split instead of demoting): stacks under 36–39-row siblings, and carves in 18–19-row windows. Users with an explicit `dispatch.min_rows` override are unaffected.

## Open Questions

- Unverified (non-blocking, user proceeded regardless): how Claude Code and Codex TUIs render and stay usable at 17–18 rows — the even `-v` split under a 36-row sibling yields a 17-row and an 18-row pane. Worth one manual look after the change lands; if a TUI dead-ends there, the per-user `fab config set --system dispatch.min_rows <n>` override remains the escape hatch.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | New default is exactly `dispatch.min_rows: 18`; `min_cols` 50, `column_width` 45, `mode`, `reap_done` unchanged | Discussed — user chose 18 explicitly (one row of margin over 19) after trade-offs; `defaults.yaml` is the single value source | S:95 R:90 A:95 D:95 |
| 2 | Certain | Zero Go logic change — pricing formulas, `SplitBelowFloor`, manual-window 200×50 constants, and split argv untouched; no new keys, no migration | Discussed — user scoped it to a default change; tdij precedent is the same pure-bump shape | S:95 R:90 A:95 D:95 |
| 3 | Certain | Rejected alternatives: keep 20 + per-user `fab config set --system dispatch.min_rows 18` / taller window; and 19 | Discussed — user wants the default itself changed; 19 is the bare minimum for the observed case, 18 chosen for margin | S:90 R:90 A:90 D:90 |
| 4 | Certain | Sweep class = the up-front grep hits enumerated in What Changes §§1–9, mirroring 260909-tdij; re-run the grep before finishing apply | code-quality.md § Sibling Sweeps + tdij precedent; grep on 9cf118ae re-verified the user's list (adds configuration.md:34, configref Description, dispatch_open_test comment; drops `_cli-fab.md`) | S:85 R:90 A:90 D:85 |
| 5 | Certain | `dispatch_test.go` explicit-argument `SplitBelowFloor` cases (`…, 20` minRows args, `19 rows < 20`, `15 rows < 20`) stay untouched | They test the pure function with literal arguments, not the default; tdij left the equivalent cases alone | S:85 R:90 A:95 D:90 |
| 6 | Certain | The memory/spec `100x16 … (45 cols < 50)` example and the `dispatch_open_test` 80x24 warning stay unchanged; only floor values change | Arithmetic: 16 < 18 still fails both dimensions (width named); 80x24 demotes on width and 24 ≥ 18 | S:80 R:90 A:95 D:85 |
| 7 | Certain | Append a new configupgrade digest (obtained from the failing catalog test after the `defaults.yaml` edit); demote the tdij "Current …" comment; never remove a digest | Append-only catalog contract in the source; identical mechanics to tdij / PR #654 | S:85 R:90 A:90 D:90 |
| 8 | Certain | Project fence in `fab/project/config.yaml`: change only `#   min_rows: 18` (locally built `fab config upgrade` or the identical hand edit); header stays `kit 2.31.2` | tdij precedent — fence diff limited to the value lines; installed fab 2.32.0 renders its own embedded default | S:75 R:90 A:85 D:80 |
| 9 | Certain | Change type `chore` (explicit override, matching tdij) | Defaults/config bump, no new capability; flat 3.0 gate is type-independent | S:70 R:95 A:85 D:80 |
| 10 | Confident | TUI usability at 17–18 rows is recorded as an unverified open point, not a blocker and not a task with a claimed result | Discussed — flagged "worth one manual look", user proceeded with 18 regardless; no evidence either way | S:80 R:75 A:55 D:70 |
| 11 | Confident | Hydrate updates the two memory files by value substitution; appending `261202-7l6i` to the Design Decisions *Introduced by*/*Updated by* lines and a one-line stacked-review (≥ 2 × `min_rows`) rationale note is optional | tdij substituted values only; a traceability line is cheap and reversible | S:65 R:95 A:80 D:70 |

11 assumptions (9 certain, 2 confident, 0 tentative, 0 unresolved).
