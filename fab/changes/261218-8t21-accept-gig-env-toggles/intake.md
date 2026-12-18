# Intake: Accept gig Boolean Toggle Literals in Env Contract

**Change**: 261218-8t21-accept-gig-env-toggles
**Created**: 2026-12-18

## Origin

> Fix fab <-> gig env contract breakage blocking fab dispatch resolve under gig v0.5.22 (pi-gemini / PI_CLIPBOARD_OSC52="1").
>
> Problem & Reproduction:
> - fab 2.35.2 + gig v0.5.22 (preset pi-gemini, cli: pi).
> - `fab dispatch resolve session -o yaml` exits 1 with: `ERROR: gig answered with env PI_CLIPBOARD_OSC52="1", which is not a $NAME reference; update gig or fab`
> - `gig who session --json` returns: `"env": { "PI_CLIPBOARD_OSC52": "1" }`
>
> Root Cause:
> 1. gig v0.5.22 (change `261218-c91v-pi-osc52-clipboard-env`) extended its env contract to allow non-secret boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"` — see `clis.IsEnvToggle` / `clis.IsEnvRef`) alongside `$NAME` references, and shipped `env: { PI_CLIPBOARD_OSC52: "1" }` in `pi.yaml`.
> 2. In fab-kit, `src/go/fab/internal/gig/compose.go` rejects anything not matching `^\$[A-Za-z_][A-Za-z0-9_]*$` inside `ValidateEnv` (lines 31-46), even though `EnvPrefix` (lines 53-70) already safely handles non-`$NAME` values via `shellquote.Single(...)`.
>
> What to do:
> 1. Inspect `src/go/fab/internal/gig/compose.go` and audit all other places in fab-kit that validate, parse, render, or pass gig's env map (pane, headless, native dispatch, docs/memory).
> 2. Align fab's `ValidateEnv` (and any other env consumers) with gig's contract: accept boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`) alongside `$NAME` references while continuing to reject arbitrary literal strings so secrets stay blocked.
> 3. Verify shell rendering / subprocess env passing for toggle literals (no unwanted shell expansion) and confirm `fab dispatch resolve session -o yaml` and `fab dispatch resolve fast -o yaml` succeed under gig v0.5.22 with `pi-gemini`.
> 4. Add unit/integration tests covering `$NAME` refs, boolean toggle literals, and rejected arbitrary literals, then fix and ship via the repo's normal workflow.

One-shot invocation via `/fab-new`; codebase audit performed during intake generation confirmed all env validation, rendering, dispatch, pane, batch, setupcheck, skill-reference, and memory touchpoints.

## Why

1. **Broken dispatch under gig v0.5.22**: Starting with gig v0.5.22, the shipped `pi` CLI definition emits `"env": { "PI_CLIPBOARD_OSC52": "1" }` in `gig who <role> --json`. Because every fab resolution and launch path (`fab dispatch resolve`, `fab dispatch start`, `fab dispatch open`, `fab dispatch restart`, `fab pane open`, `fab batch new`/`switch`, and `fab setup check`) calls `gig.Client.Who`, which enforces `gig.ValidateEnv(a.Env)`, every fab dispatch and setup probe fails with exit 1 whenever a role resolves to `pi` (e.g., preset `pi-gemini`).
2. **Consequence if unfixed**: Users on gig v0.5.22+ using `pi` (or any custom CLI definition using gig's boolean toggle env entries) are completely blocked from resolving stages/roles or launching pane/headless/batch workers via fab.
3. **Why align on the closed 4-value toggle set**: gig deliberately restricted literal env values to the closed lowercase set `{"0", "1", "true", "false"}` so 1-bit feature toggles can live in the existing `env: map[string]string` envelope without opening the door to hardcoded secrets or shell-injection payloads. Mirroring that exact allowlist in `ValidateEnv` restores interoperability immediately while preserving fab's secret-blocking and shell-safety guarantees.

## What Changes

### 1. Codebase Audit of All `gig` Env Consumers

A full audit of `src/go/` and `src/kit/` confirms that `internal/gig` is the **single validation and rendering choke point** for gig's `env` map:

- **Validation**: `gig.Client.Who` (`src/go/fab/internal/gig/gig.go:204`) calls `gig.ValidateEnv(a.Env)` (`src/go/fab/internal/gig/compose.go:31-46`). No other package validates `Answer.Env`.
- **Rendering**: `gig.EnvPrefix(a.Env)` (`src/go/fab/internal/gig/compose.go:53-70`), called by `gig.StartLine` and `gig.RunLine` (`compose.go:75-96`), renders `$NAME` values as `KEY="$NAME" ` (double-quoted for inner-shell expansion) and non-`$NAME` values as `KEY='val' ` via `shellquote.Single`.
- **All consumers flow through `Who` + `StartLine`/`RunLine` (or `resultDocFrom`)**:
  - `src/go/fab/cmd/fab/dispatch_resolve.go`: `resultDocFrom(a)` passes `a.Env` verbatim into `result.env` in YAML (`map[string]string`, so `"1"` encodes as YAML string `"1"`), and `resolution.go` calls `gig.StartLine`/`gig.RunLine` for `dispatch.command`.
  - `src/go/fab/cmd/fab/dispatch_start.go`: calls `Who` → `modeCommand` (`StartLine`/`RunLine`) → `dispatch.WrapperArgv` (`spawn.WithInteractiveShell`) for headless or `launchPane` (`spawn.WithInteractiveShell`) for pane.
  - `src/go/fab/cmd/fab/pane_open.go`: calls `Who` → `gig.StartLine` → `spawn.WithInteractiveShell`.
  - `src/go/fab/cmd/fab/batch.go`: calls `Who` → `gig.StartLine` → `spawn.WithInteractiveShell(spawn.WithShellFallback(...))`.
  - `src/go/fab/internal/setupcheck/setupcheck.go` & `probes.go`: calls `Who` (automatically fixed once `ValidateEnv` accepts toggles).

### 2. Align `ValidateEnv` and Doc Comments in `src/go/fab/internal/gig/compose.go`

- Add a helper `isEnvToggle(val string) bool` matching gig's closed four-value lowercase boolean toggle allowlist:
  ```go
  func isEnvToggle(val string) bool {
      switch val {
      case "0", "1", "true", "false":
          return true
      }
      return false
  }
  ```
- Update `ValidateEnv(env map[string]string) error`:
  - Keep `envNameRE` (`^[A-Za-z_][A-Za-z0-9_]*$`) unchanged.
  - Accept a value when `envValueRE.MatchString(val) || isEnvToggle(val)`.
  - Reject any other value — including arbitrary literals (`"literal"`, `"sk-secret"`, `"2"`, `"yes"`, `"TRUE"`, `"False"`, `""`), shell command substitutions (`"$(touch pwned)"`), or braced forms (`"${B}"`) — with an error naming the key and the allowed forms without echoing the rejected value:
    ```go
    return fmt.Errorf("gig answered with env %s, which is not a $NAME reference or boolean toggle (\"0\", \"1\", \"true\", \"false\"); update gig or fab", n)
    ```
    Omitting the raw value avoids leaking a secret into stderr/logs if a misconfigured or custom `gig` emits a secret literal, while preserving the key name and `"$NAME reference"` substring.
- Update `EnvPrefix` and `ValidateEnv` doc comments in `src/go/fab/internal/gig/compose.go`:
  - `EnvPrefix`'s implementation stays unchanged (`envValueRE.MatchString` → `NAME="$REF" `, otherwise `NAME='val' ` via `shellquote.Single`).
  - Document clearly that boolean toggle literals render single-quoted (`PI_CLIPBOARD_OSC52='1' `) so no shell expansion occurs, and that any other non-`$NAME` value is refused by `ValidateEnv` and single-quoted by `EnvPrefix` as defense in depth.

### 3. Shell Rendering & Subprocess Execution Verification

- Confirm that toggle literals survive `EnvPrefix` → `StartLine`/`RunLine` → `spawn.WithInteractiveShell` (`${SHELL:-/bin/sh} -i -c '...'`) and headless `dispatch.WrapperArgv` cleanly:
  - `EnvPrefix(map[string]string{"PI_CLIPBOARD_OSC52": "1", "TOKEN": "$SRC"})` produces `PI_CLIPBOARD_OSC52='1' TOKEN="$SRC" `.
  - Inside `WithInteractiveShell`, `shellquote.Single` escapes `'` to `'\''`, and the inner POSIX shell unquotes `PI_CLIPBOARD_OSC52='1'` so the child process observes `PI_CLIPBOARD_OSC52=1` verbatim with zero expansion.
- Verify live against installed gig v0.5.22 (`pi-gemini`):
  - Build the updated `fab` binary and run `fab dispatch resolve session -o yaml` and `fab dispatch resolve fast -o yaml`, confirming exit 0, `result.env` containing `PI_CLIPBOARD_OSC52: "1"`, and `dispatch.command` prefixed with `PI_CLIPBOARD_OSC52='1' `.

### 4. Unit and Integration Tests

- **`src/go/fab/internal/gig/gig_test.go`**:
  - Extend `TestValidateEnv` to accept all four toggle literals (`"0"`, `"1"`, `"true"`, `"false"`) both alone and mixed with `$NAME` references, and continue rejecting case variants (`"TRUE"`, `"True"`, `"FALSE"`), non-boolean numbers (`"2"`, `"-1"`), `"yes"`/`"no"`, empty string `""`, arbitrary literals, braced `${B}`, and shell injection strings.
  - Update `TestWho_RefusesEnvThatIsNotAReference` (and add a companion test verifying `Client.Who` accepts toggle literals such as `PI_CLIPBOARD_OSC52: "1"` and does not echo rejected secret values in the error).
  - Add/extend `EnvPrefix` / `StartLine` / `RunLine` tests covering mixed `$NAME` + toggle literal env maps (verifying sorted order, double-quoted `$NAME`, single-quoted toggle literal, and defense-in-depth quoting for arbitrary non-refs).
- **`src/go/fab/cmd/fab/dispatch_gig_test.go`** (and `dispatch_resolve_test.go`):
  - Add an end-to-end headless launch test (`TestDispatchStart_GigEnvToggleLiteral` or extending `TestDispatchStart_GigEnvPrefixesTheCommand`) proving a subprocess launched through `fab dispatch start` receives both an expanded `$NAME` env var and a toggle literal (`PI_CLIPBOARD_OSC52=1`) verbatim inside the interactive-shell wrapper.
  - Add a `fab dispatch resolve -o yaml` test with a toggle literal in `a.Env` (e.g. `PI_CLIPBOARD_OSC52: "1"`), asserting exit 0, YAML `result.env` preserves the string `"1"`, and `dispatch.command` includes `PI_CLIPBOARD_OSC52='1' `.

### 5. Canonical Skill Reference Prose Updates

- **`src/kit/skills/_cli-fab-pane.md`**:
  - Line 157: update env prefix description from `with env prefixes such as NAME="$REF"` to mention boolean toggle literals alongside `$NAME` references (e.g. `NAME="$REF"` and `NAME='1'`).
  - Line 193: note that the interactive shell resolves gig `$NAME` environment references and passes gig boolean toggle literals.
- **`src/kit/skills/_cli-agents.md`**:
  - Line 39: update `environment references` wording to cover `$NAME` references and boolean toggle literals where gig's `env` map is referenced.

## Affected Memory

- `runtime/clis-and-profiles`: (modify) Update the `One gig client, CLI + JSON only` requirement bullet describing gig's `env` validation contract to accept the four lowercase boolean toggle literals (`"0"`, `"1"`, `"true"`, `"false"`) alongside `$NAME` references, noting single-quoted rendering and secret-redacted rejection errors, and record the design decision.
- `runtime/agent-primitives`: (modify) Update the Spawn composition mention of gig's `env` entries (`$NAME` refs) to also reflect boolean toggle literals.

## Impact

- **Go packages**: `src/go/fab/internal/gig` (`compose.go`, `gig_test.go`), `src/go/fab/cmd/fab` (`dispatch_gig_test.go`, `dispatch_resolve_test.go`).
- **Kit skills**: `src/kit/skills/_cli-fab-pane.md`, `src/kit/skills/_cli-agents.md` (canonical sources only; never edit `.agents/skills/` or `.claude/skills/` directly).
- **Backward compatibility**: Strictly additive — every previously valid `$NAME` env map remains valid with identical rendering; only the four gig-sanctioned boolean toggle literals transition from rejected to accepted.
- **PR evidence**: Observable CLI behavior changes (`fab dispatch resolve` accepting toggle env entries and error output on invalid literals); prepare a `docs/demos/` demo or capture `just demo <name> --before` evidence at ship time per `fab/project/context.md`.

## Open Questions

None — gig's v0.5.22 contract (`clis.IsEnvToggle` / `clis.IsEnvRef`) and fab's single validation/rendering choke point (`internal/gig/compose.go`) leave no open design ambiguities.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Accept exactly the closed four-value lowercase boolean toggle set (`"0"`, `"1"`, `"true"`, `"false"`) alongside `^\$[A-Za-z_][A-Za-z0-9_]*$` in `ValidateEnv`; reject case variants (`"TRUE"`, `"False"`), `"yes"`/`"no"`, other digits, and empty strings | Explicitly specified in prompt and verified verbatim against gig v0.5.22's `clis.IsEnvToggle` in `src/internal/clis/raw.go` | S:95 R:90 A:95 D:95 |
| 2 | Certain | Keep `EnvPrefix` single-quoting all non-`$NAME` values via `shellquote.Single` (e.g., `PI_CLIPBOARD_OSC52='1' `) rather than emitting unquoted tokens | Prompt notes `EnvPrefix` already safely handles non-`$NAME` values via `shellquote.Single`; preserves defense-in-depth, keeps `TestEnvPrefix_NeverExpandsANonReference` intact, and unquotes identically in POSIX shells inside `WithInteractiveShell` | S:80 R:90 A:90 D:85 |
| 3 | Confident | Omit the raw rejected value from `ValidateEnv`'s value-mismatch error message, naming only the env variable key and allowed grammar (`$NAME reference or boolean toggle ("0", "1", "true", "false")`) | Aligns with the secret-blocking rationale (prevents leaking an arbitrary secret emitted by a broken/custom `gig` into stderr/logs) and satisfies existing test assertions in `TestWho_RefusesEnvThatIsNotAReference` (which check key name and `"$NAME reference"`) | S:65 R:95 A:80 D:70 |
| 4 | Certain | Keep `isEnvToggle` unexported inside `src/go/fab/internal/gig/compose.go` alongside `envNameRE`/`envValueRE`, leaving `ValidateEnv` as the exported validation entry point | Repo-wide audit confirmed `Client.Who` is the sole env validation choke point across dispatch, pane, batch, and setupcheck; no external package needs a toggle predicate | S:75 R:95 A:95 D:90 |
| 5 | Certain | Update canonical skill prose in `src/kit/skills/_cli-fab-pane.md` and `src/kit/skills/_cli-agents.md` where gig `env` is described as references-only | Constitution Additional Constraints require keeping the owning CLI reference partial (`_cli-fab-pane.md`) accurate alongside Go changes; `_cli-agents.md` shares the same spawn-composition claim | S:70 R:95 A:90 D:85 |

5 assumptions (4 certain, 1 confident, 0 tentative, 0 unresolved).
