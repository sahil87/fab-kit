# Plan: Accept gig Boolean Toggle Literals in Env Contract

**Change**: 261218-8t21-accept-gig-env-toggles
**Intake**: `intake.md`

## Requirements

### Runtime: gig Env Contract (`internal/gig`)

#### R1: Accept boolean toggle literals alongside `$NAME` references in `ValidateEnv`
`ValidateEnv` in `src/go/fab/internal/gig/compose.go` SHALL accept every env entry whose name is a valid shell identifier (`^[A-Za-z_][A-Za-z0-9_]*$`) and whose value matches either a `$NAME` reference (`^\$[A-Za-z_][A-Za-z0-9_]*$`) or one of the four closed lowercase boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`). Any other value — including arbitrary literal strings, case variants (`"TRUE"`, `"True"`, `"FALSE"`), non-boolean numbers (`"2"`), `"yes"`/`"no"`, empty strings `""`, braced `"${B}"`, and command substitutions (`"$(id)"`) — MUST be rejected with an error naming the offending env variable key and the allowed grammar (`$NAME reference or boolean toggle ("0", "1", "true", "false")`) without echoing the rejected value.

- **GIVEN** a gig `who --json` answer containing `"env": { "PI_CLIPBOARD_OSC52": "1" }` (or any combination of `"0"`, `"1"`, `"true"`, `"false"` and `$NAME` refs)
- **WHEN** `gig.Client.Who` validates the answer via `gig.ValidateEnv`
- **THEN** validation succeeds and returns the answer with `Env` intact

- **GIVEN** a gig `who --json` answer containing `"env": { "SECRET_KEY": "sk-live-secret-123" }` or `"env": { "FLAG": "TRUE" }` or `"env": { "TOKEN": "$(touch pwned)" }`
- **WHEN** `gig.Client.Who` validates the answer via `gig.ValidateEnv`
- **THEN** validation fails with an error naming the variable key (`SECRET_KEY` / `FLAG` / `TOKEN`) and `$NAME reference or boolean toggle ("0", "1", "true", "false")`
- **AND** the error text MUST NOT echo the rejected value

#### R2: Safe shell rendering and end-to-end delivery of toggle literals
`EnvPrefix` SHALL render `$NAME` references double-quoted (`NAME="$REF" `) for expansion in the inner interactive shell and SHALL render all non-`$NAME` values (including boolean toggle literals `"0"`, `"1"`, `"true"`, `"false"`) single-quoted via `shellquote.Single` (`NAME='1' `) so no unwanted shell expansion occurs. Every downstream consumer (`fab dispatch resolve -o yaml`, `fab dispatch start`, `fab dispatch open`, `fab pane open`, `fab batch new`/`switch`, `fab setup check`) MUST propagate toggle literals cleanly, preserving YAML string typing in `result.env` and passing the unquoted literal value to launched subprocesses inside `spawn.WithInteractiveShell`.

- **GIVEN** a gig answer with `Env: {"PI_CLIPBOARD_OSC52": "1", "TOKEN": "$OUT_SRC"}`
- **WHEN** `fab dispatch resolve session -o yaml` runs
- **THEN** it exits `0`, `result.env` contains `PI_CLIPBOARD_OSC52: "1"` and `TOKEN: $OUT_SRC`, and `dispatch.command` starts with `PI_CLIPBOARD_OSC52='1' TOKEN="$OUT_SRC" `

- **GIVEN** a headless stage launch (`fab dispatch start`) with `Env: {"PI_CLIPBOARD_OSC52": "1", "TOKEN": "$OUT_SRC"}` and `OUT_SRC=secret` in the environment
- **WHEN** the detached worker executes inside `spawn.WithInteractiveShell`
- **THEN** the worker process observes `PI_CLIPBOARD_OSC52=1` and `TOKEN=secret` with no shell expansion on the toggle literal

#### R3: Unit and integration test coverage
Unit tests in `src/go/fab/internal/gig/gig_test.go` and integration tests in `src/go/fab/cmd/fab/dispatch_gig_test.go` and `src/go/fab/cmd/fab/dispatch_resolve_test.go` SHALL verify `$NAME` refs, all four boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`), mixed env maps, rejected arbitrary/case-variant/empty/injection literals (asserting value redaction), `EnvPrefix`/`StartLine`/`RunLine` rendering, `fab dispatch resolve -o yaml` output, and live subprocess execution through `fab dispatch start`.

- **GIVEN** the updated `internal/gig` and `cmd/fab` test suites
- **WHEN** `go test ./internal/gig/... ./cmd/fab/...` runs in `src/go/fab`
- **THEN** all new and existing tests pass

#### R4: Canonical skill CLI-reference prose alignment
Canonical skill sources `src/kit/skills/_cli-fab-pane.md` and `src/kit/skills/_cli-agents.md` SHALL document that gig's `env` map carries both `$NAME` references and boolean toggle literals (e.g., `NAME="$REF"` and `NAME='1'`), never editing deployed `.agents/skills/` or `.claude/skills/` copies directly.

- **GIVEN** the canonical skill files under `src/kit/skills/`
- **WHEN** a reader consults `_cli-fab-pane.md` (§ fab dispatch resolve and § Interactive-shell launch) or `_cli-agents.md` (§ Spawn Composition)
- **THEN** the prose accurately reflects both `$NAME` references and boolean toggle literals without citing fab-kit-only paths

### Design Decisions

#### Closed Four-Value Boolean Toggle Allowlist with Value Redaction on Rejection
**Decision**: Mirror gig v0.5.22's exact closed set `{"0", "1", "true", "false"}` via an unexported `isEnvToggle` helper in `src/go/fab/internal/gig/compose.go`, keep `EnvPrefix` single-quoting non-`$NAME` values through `shellquote.Single`, and omit the raw rejected value from `ValidateEnv`'s value-mismatch error message.
**Why**: Keeps fab aligned 1:1 with gig's `clis.IsEnvToggle` contract so 1-bit feature flags such as `PI_CLIPBOARD_OSC52="1"` work everywhere without admitting hardcoded secrets or shell-injection payloads; omitting the rejected value prevents secret leakage into stderr/logs if a misconfigured gig ever emits a literal secret, while single-quoting preserves defense-in-depth inside `WithInteractiveShell`.
**Rejected**: Accepting arbitrary literal strings (admits hardcoded secrets); relaxing matching to case-insensitive booleans or arbitrary integers (diverges from gig's closed set); echoing `%q` of the rejected value in stderr (risks printing a leaked secret).
*Introduced by*: 261218-8t21-accept-gig-env-toggles

## Tasks

### Phase 2: Core Implementation

- [x] T001 Update `src/go/fab/internal/gig/compose.go` to add `isEnvToggle` (`"0"`, `"1"`, `"true"`, `"false"`), accept `$NAME` refs or boolean toggles in `ValidateEnv`, omit the rejected value from the value-mismatch error while naming the key and allowed grammar, and update `ValidateEnv`/`EnvPrefix` doc comments. <!-- R1 -->

### Phase 3: Integration & Edge Cases

- [x] T002 Expand unit tests in `src/go/fab/internal/gig/gig_test.go` for `ValidateEnv`, `Client.Who`, `EnvPrefix`, `StartLine`, and `RunLine` covering `$NAME` refs, all four boolean toggles, mixed env maps, rejected arbitrary/case-variant/empty/injection literals, and value redaction in errors. <!-- R3 -->
- [x] T003 Add integration tests in `src/go/fab/cmd/fab/dispatch_gig_test.go` and `src/go/fab/cmd/fab/dispatch_resolve_test.go` covering `fab dispatch resolve -o yaml` and headless `fab dispatch start` subprocess env delivery with toggle literals alongside `$NAME` refs, and verify live against installed gig v0.5.22 (`fab dispatch resolve session -o yaml` and `fab dispatch resolve fast -o yaml`). <!-- R2 -->

### Phase 4: Polish

- [x] T004 [P] Update canonical skill reference prose in `src/kit/skills/_cli-fab-pane.md` and `src/kit/skills/_cli-agents.md` to reflect gig's `$NAME` references and boolean toggle literals. <!-- R4 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `ValidateEnv` in `src/go/fab/internal/gig/compose.go` accepts `$NAME` references (`^\$[A-Za-z_][A-Za-z0-9_]*$`) and the four lowercase boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`), while rejecting invalid env names and all other values.
- [x] A-002 R2: `EnvPrefix` renders `$NAME` refs as `NAME="$REF" ` and non-`$NAME` values (including boolean toggles) single-quoted via `shellquote.Single` (`NAME='1' `), with `fab dispatch resolve -o yaml` and headless `fab dispatch start` delivering toggle literals cleanly to YAML and subprocesses.
- [x] A-003 R3: Unit and integration tests in `src/go/fab/internal/gig/gig_test.go`, `src/go/fab/cmd/fab/dispatch_gig_test.go`, and `src/go/fab/cmd/fab/dispatch_resolve_test.go` cover `$NAME` refs, boolean toggle literals, mixed env maps, and rejected literals, and `just test` passes.
- [x] A-004 R4: `src/kit/skills/_cli-fab-pane.md` and `src/kit/skills/_cli-agents.md` accurately describe both `$NAME` references and boolean toggle literals without editing deployed `.agents/skills/` or `.claude/skills/`.

### Behavioral Correctness

- [x] A-005 R2: Built `fab` resolves `fab dispatch resolve session -o yaml` and `fab dispatch resolve fast -o yaml` cleanly (exit `0`) under gig v0.5.22 (`pi-gemini` / `PI_CLIPBOARD_OSC52="1"`).

### Scenario Coverage

- [x] A-006 R1: `Client.Who` accepts a canned gig envelope with `PI_CLIPBOARD_OSC52: "1"` and rejects envelopes with arbitrary or shell-injection literals.
- [x] A-007 R2: A headless subprocess launched through `fab dispatch start` observes both an expanded `$NAME` variable and a toggle literal (`PI_CLIPBOARD_OSC52=1`) inside `spawn.WithInteractiveShell`.

### Edge Cases & Error Handling

- [x] A-008 R1: `ValidateEnv` rejects case variants (`"TRUE"`, `"True"`, `"FALSE"`), non-boolean numbers (`"2"`), `"yes"`/`"no"`, empty strings `""`, braced `"${B}"`, and command substitutions (`"$(touch pwned)"`), naming only the key and allowed grammar without echoing the rejected value.

### Security

- [x] A-009 R1: Arbitrary secret strings in gig's `env` map remain rejected by `ValidateEnv`, never appear in the returned error message, and non-`$NAME` values in `EnvPrefix` remain single-quoted to prevent shell expansion.

### Code Quality

- [x] A-010 Pattern consistency: New code follows naming, comment, and test patterns of `internal/gig` and `cmd/fab`.
- [x] A-011 No unnecessary duplication: Existing `shellquote.Single`, `envValueRE`, and `gigtest` helpers are reused without duplicating logic.
- [x] A-012 Canonical source & CLI-reference rule: Only canonical `src/kit/skills/*.md` files are modified (no edits under `.agents/skills/` or `.claude/skills/`), owning CLI-reference partial `_cli-fab-pane.md` is updated alongside Go changes, and no fab-kit-only paths are cited from deployed kit content.

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Accept exactly `"0"`, `"1"`, `"true"`, `"false"` in `isEnvToggle` alongside `envValueRE` | Directly mirrors gig v0.5.22 `clis.IsEnvToggle` and intake Decision #1 | S:95 R:90 A:95 D:95 |
| 2 | Confident | Redact rejected value from `ValidateEnv` error message (`gig answered with env %s, which is not a $NAME reference or boolean toggle ("0", "1", "true", "false"); update gig or fab`) | Prevents accidental secret leakage in stderr/logs while preserving key name and `"$NAME reference"` substring tested by existing unit tests | S:65 R:95 A:80 D:70 |

2 assumptions (1 certain, 1 confident, 0 tentative).
