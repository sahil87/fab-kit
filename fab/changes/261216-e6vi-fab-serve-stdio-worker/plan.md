# Plan: Hidden `fab serve --stdio` NDJSON v1 Worker

**Change**: 261216-e6vi-fab-serve-stdio-worker
**Intake**: `intake.md`

## Requirements

### Distribution: `fab-go` NDJSON v1 Stdio Worker

#### R1: Hidden `fab serve --stdio` Subcommand & Startup Banner
`fab-go` SHALL register a hidden `serve` Cobra subcommand (`Hidden: true`, `SilenceUsage: true`, `SilenceErrors: true`, `Args: cobra.NoArgs`) with a boolean `--stdio` flag on `newRootCmd()` in `src/go/fab/cmd/fab/main.go`. Invoking `fab serve` without `--stdio` MUST exit with code `2` and print a diagnostic error to stderr. `serve` MUST NOT appear in `fab --help`, `fab help-dump` JSON output, or collide with the router's `LifecycleCommands` allowlist. Immediately on entering `serve --stdio`, the worker MUST save original `os.Stdin`/`os.Stdout`, redirect `os.Stdout` to `os.Stderr` outside request execution, and emit and flush a compact single-line JSON banner `{"protocol":1,"tool":"fab","version":"<version>"}` followed by `\n` before reading stdin.

- **GIVEN** `fab serve --stdio` is started with connected stdin/stdout pipes
- **WHEN** the worker initializes
- **THEN** line 1 on stdout is `{"protocol":1,"tool":"fab","version":"<main.version>"}\n`, flushed before reading stdin
- **AND** `fab --help` and `fab help-dump` do not list `serve`

- **GIVEN** a caller invokes `fab serve` without `--stdio`
- **WHEN** `run()` executes the command
- **THEN** the process exits with code `2` and writes `ERROR: --stdio flag is required\n` to stderr

#### R2: NDJSON v1 Request Framing & Per-Request Execution Semantics
`fab serve --stdio` SHALL read newline-delimited JSON requests from original stdin using `bufio.NewReaderSize(protoIn, 64*1024)` with a hard 16 MiB per-line cap (never `bufio.Scanner`'s 64 KiB default) and process them sequentially, one at a time, writing one compact JSON response per line to original stdout and flushing immediately. Requests SHALL conform to `{id, args, dir?, stdin_b64?, env_unset?, timeout_ms?}` and responses to `{id, exit_code, stdout_b64?, stderr_b64?}` using Go's base64 `[]byte` JSON encoding for byte-exact fidelity. Each request MUST execute against a fresh `newRootCmd()` tree with:
1. Recursive guard: if `len(req.Args) > 0 && req.Args[0] == "serve"`, respond immediately with `exit_code: 2` and stderr `"serve cannot be invoked recursively"`.
2. Stdio isolation: `os.Pipe()` pairs for stdin, stdout, and stderr (with concurrent drain goroutines capped at 16 MiB while discarding any excess to prevent deadlock), swapping `os.Stdin`/`os.Stdout`/`os.Stderr` and binding `SetIn`/`SetOut`/`SetErr`, restoring all three in `defer`.
3. Working directory isolation: when `req.Dir != ""`, `os.Chdir(req.Dir)` (responding `exit_code: 1` with error on failure) and restore original cwd in `defer`.
4. Environment unset: for each name in `req.EnvUnset`, save `(old, existed := os.LookupEnv(name))`, `os.Unsetenv(name)`, and restore in `defer`.
5. Timeout context: when `req.TimeoutMS > 0`, derive `context.WithTimeout` and pass it via `root.ExecuteContext(ctx)`.
6. Exact CLI exit-code parity with `main()`.

- **GIVEN** a running `fab serve --stdio` worker
- **WHEN** the client sends sequential requests for `--version`, `config show --origin --json`, `config explain --json`, and `resolve --folder` with `dir` pointing to a temp fab repo
- **THEN** each response echoes the request `id`, returns `exit_code: 0`, and carries exact base64-encoded stdout/stderr
- **AND** original working directory and unset environment variables are restored after every request

- **GIVEN** a running `fab serve --stdio` worker
- **WHEN** the client sends a request with `args: ["serve", "--stdio"]`
- **THEN** the worker immediately responds with `exit_code: 2` and stderr `"serve cannot be invoked recursively"` and remains alive for subsequent requests

#### R3: Resilience, Panic Containment & Clean Shutdown
`fab serve --stdio` MUST ignore blank/whitespace-only input lines, respond with `id: 0`, `exit_code: 2`, and a diagnostic stderr on malformed JSON or lines exceeding 16 MiB without terminating the worker, recover any panic inside per-request execution by writing and flushing `{id: req.ID, exit_code: 1, stderr_b64: ...}` and exiting the worker with exit code `1`, and exit cleanly with code `0` on stdin EOF (processing any final non-empty unterminated line first).

- **GIVEN** a running `fab serve --stdio` worker
- **WHEN** a request handler panics during execution
- **THEN** the worker writes and flushes a response with the request `id`, `exit_code: 1`, and panic details on stderr, then exits with process code `1`

- **GIVEN** a running `fab serve --stdio` worker
- **WHEN** the client closes stdin (EOF)
- **THEN** the worker exits cleanly with process code `0`

#### R4: Zero In-Handler `os.Exit` / `exit()` Calls in `fab-go`
No subcommand handler in `src/go/fab/` SHALL call `os.Exit` or `exit(code)` directly. All 5 existing in-handler `exit(N)` sites (`memory_index.go:317,325,342` and `pane_open.go:104,115`) MUST return a typed `*exitCodeError` handled centrally in `runWithContext()` (`src/go/fab/cmd/fab/main.go`), preserving exact existing stdout, stderr, and exit codes (`0`, `1`, `2`, `3`) while keeping `fab serve --stdio` alive across non-zero subcommand outcomes. The now-unused `exit(code)` / `exitProcess` helper in `src/go/fab/cmd/fab/telemetry.go` SHALL be removed and `telemetry_test.go` + `docs_index_test.go` updated to exercise the `run()` / `exitCodeError` path.

- **GIVEN** a running `fab serve --stdio` worker
- **WHEN** the client invokes `docs-index --check --json` on a repo with tier-1 drift (exit `1`) or tier-2 destructive loss (exit `2`)
- **THEN** the worker responds with the exact JSON stdout, empty stderr, and `exit_code: 1` or `2` without terminating
- **AND** a subsequent request on the same worker succeeds

#### R5: CLI Reference & Toolkit Standards Conformance
The owning CLI reference partial `src/kit/skills/_cli-fab.md` (§ Other Commands) MUST document the hidden `fab serve --stdio` command alongside `fab help-dump`. `fab-go` MUST introduce no network dependencies (`TestRuntimeLinksNoNetworkStack` passes), preserve `help-dump` conformance (`help_dump_test.go`), preserve router-allowlist non-collision (`lifecycle_collision_test.go`, `clifab_doc_test.go`), and pass `kit_portability_test.go`.

- **GIVEN** `src/kit/skills/_cli-fab.md` is updated with `fab serve --stdio`
- **WHEN** `go test -race ./...` runs in both `src/go/fab` and `src/go/fab-kit`
- **THEN** all unit, integration, portability, collision, help-dump, and network-stack tests pass

### Design Decisions

#### Standalone Frozen NDJSON v1 Implementation
**Decision**: Implement the NDJSON v1 worker directly in `src/go/fab/cmd/fab/serve_stdio.go` using Go stdlib only, with no shared Go module dependency across repos.
**Why**: Eliminates `GOPROXY` release gates so `hexokit`, `gig`, `fab-kit`, `hop`, and `wt` ship in parallel in Wave 1 while keeping `fab-go` dependency-free (no `net/http` or external packages).
**Rejected**: Shared Go protocol module across sibling repos — adds cross-repo version-tag coupling and blocks parallel Wave 1 execution.
*Introduced by*: 261216-e6vi-fab-serve-stdio-worker

#### Typed `exitCodeError` Instead of In-Handler `exit(code)`
**Decision**: Replace the 5 `exit(N)` calls in `memory_index.go` and `pane_open.go` with returning `&exitCodeError{code: N}` handled in `runWithContext()`.
**Why**: Any in-handler `os.Exit` would terminate the persistent `fab serve --stdio` worker process on valid domain exit codes (`docs-index` 1/2, `pane open` 3). Returning a typed error keeps normal CLI exit codes, stdout/stderr, and `runCounted`'s `ping.Wait()` identical while making every subcommand worker-safe.
**Rejected**: Intercepting `exitProcess` with a `panic` sentinel inside `serve` — fragile, obscures control flow, and leaves dead process-killing semantics in handlers.
*Introduced by*: 261216-e6vi-fab-serve-stdio-worker

### Non-Goals

- Worker-internal caching (config/status/index caches) — explicitly deferred to a future change; workers remain stateless per request.
- Changes to the `fab` router (`src/go/fab-kit/cmd/fab/main.go`) or `fab-kit` workspace lifecycle commands — `serve` already routes to `fab-go` via negative-match dispatch.

## Tasks

### Phase 1: Core Error & Exit-Code Refactor

- [x] T001 Add `exitCodeError` and `runWithContext(ctx, args, inR, outW, errW)` in `src/go/fab/cmd/fab/main.go`, replace the 5 `exit(N)` calls in `src/go/fab/cmd/fab/memory_index.go` (lines 317, 325, 342) and `src/go/fab/cmd/fab/pane_open.go` (lines 104, 115) with `&exitCodeError{code: N}`, remove unused `exit()`/`exitProcess` in `src/go/fab/cmd/fab/telemetry.go`, and update `TestDocsIndexMachineHelper` (`src/go/fab/cmd/fab/docs_index_test.go`) and `TestExitWaitsForThePing` (`src/go/fab/cmd/fab/telemetry_test.go`) <!-- R4 -->

### Phase 2: NDJSON v1 Stdio Worker Implementation

- [x] T002 Implement hidden `serveCmd()` and the NDJSON v1 worker loop (banner, 16 MiB bounded line reader, stream isolation, `os.Pipe()` stdio capture with 16 MiB cap, `dir` + `env_unset` + `timeout_ms`, recursive `serve` guard, malformed frame handling, panic recovery with worker exit `1`, EOF exit `0`) in `src/go/fab/cmd/fab/serve_stdio.go` and register `serveCmd()` on `newRootCmd()` in `src/go/fab/cmd/fab/main.go` <!-- R1 -->

### Phase 3: Tests & Verification

- [x] T003 Add comprehensive unit, subprocess integration, edge-case, and benchmark tests in `src/go/fab/cmd/fab/serve_stdio_test.go` covering banner, missing `--stdio` exit `2`, hidden/`help-dump`/router-collision exclusion, `--version`, `config show --origin --json`, `config explain --json`, `resolve --folder` with `dir`, operational/usage/domain exit codes (including `docs-index --check --json` without worker exit), `env_unset`, `stdin_b64`, nonexistent `dir`, recursive `serve`, >128 KiB payload, `timeout_ms`, malformed JSON, panic containment, EOF exit `0`, and `BenchmarkServeStdioRoundTrip`, then verify `go test -race ./...` in both `src/go/fab` and `src/go/fab-kit` <!-- R2 -->

### Phase 4: CLI Documentation

- [x] T004 [P] Document hidden `fab serve --stdio` in `src/kit/skills/_cli-fab.md` § Other Commands alongside `fab help-dump` and verify `clifab_doc_test.go`, `kit_portability_test.go`, and `lifecycle_collision_test.go` pass <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `fab serve --stdio` is registered as a hidden Cobra command (`Hidden: true`), excluded from `fab --help` and `fab help-dump`, rejects missing `--stdio` with exit code `2`, redirects `os.Stdout` to `os.Stderr` outside requests, and immediately flushes `{"protocol":1,"tool":"fab","version":"<version>"}\n` on startup
- [x] A-002 R2: `fab serve --stdio` executes sequential NDJSON v1 requests against a fresh `newRootCmd()` with full `os.Pipe()` stdio capture (16 MiB cap), `dir` switching + restore, `env_unset` save/restore, `timeout_ms` context cancellation, base64 `[]byte` payloads, and exact CLI exit-code parity
- [x] A-003 R3: `fab serve --stdio` ignores blank lines, returns `id: 0, exit_code: 2` on malformed or >16 MiB lines without crashing, recovers panics by emitting `exit_code: 1` and exiting the worker with code `1`, and exits `0` on clean stdin EOF
- [x] A-004 R4: Zero non-test `os.Exit` or `exit(code)` calls remain outside `main()` in `src/go/fab/`; all 5 previous sites in `memory_index.go` and `pane_open.go` return `*exitCodeError` with unchanged stdout, stderr, and exit codes (`0`/`1`/`2`/`3`)
- [x] A-005 R5: `src/kit/skills/_cli-fab.md` § Other Commands documents `fab serve --stdio`, and `go test -race ./...` passes in both `src/go/fab` and `src/go/fab-kit` (including `TestRuntimeLinksNoNetworkStack`, `TestNoTopLevelCommandCollidesWithRouterAllowlist`, `TestRouterDocMatchesLifecycleCommands`, and `kit_portability_test.go`)

### Behavioral Correctness

- [x] A-006 R4: `docs-index --check --json` tier-1 (exit `1`) and tier-2 (exit `2`) and `pane open` unreachable tmux (exit `3`) preserve exact CLI exit codes and stdout/stderr bytes both standalone and inside `fab serve --stdio` (where the worker stays alive afterward)
- [x] A-007 R2: `config show --origin --json`, `config explain --json`, `--version`, and `resolve --folder` (with `dir` pointing at a temp fab repo) succeed round-trip over `fab serve --stdio`

### Scenario Coverage

- [x] A-008 R2: `serve_stdio_test.go` exercises `env_unset`, `stdin_b64`, nonexistent `dir`, >128 KiB payload, `timeout_ms`, and `BenchmarkServeStdioRoundTrip`
- [x] A-009 R3: `serve_stdio_test.go` exercises recursive `serve` rejection (`exit_code: 2`, exact stderr `"serve cannot be invoked recursively"`), malformed JSON handling, panic containment (worker response + exit `1`), and EOF exit `0`

### Edge Cases & Error Handling

- [x] A-010 R2: Stdout/stderr pipe draining discards bytes beyond the 16 MiB capture cap without deadlocking the child/handler goroutine
- [x] A-011 R4: `runCounted` in `telemetry.go` still calls `ping.Wait()` before process exit when a command exits via `exitCodeError`

### Code Quality

- [x] A-012 Pattern consistency: New code in `serve_stdio.go` and `serve_stdio_test.go` follows existing `cmd/fab` naming, error-handling, and Cobra command-constructor conventions
- [x] A-013 No unnecessary duplication: `serve_stdio.go` reuses `runWithContext()` / `newRootCmd()` from `main.go` rather than duplicating Cobra setup or exit-code classification
- [x] A-014 Focused functions & named constants: Functions stay focused (avoiding god functions >50 lines without clear reason) and wire limits (16 MiB, 64 KiB buffer, protocol version 1) use named constants (`fab/project/code-quality.md`)
- [x] A-015 Canonical skill source only: Documentation edits touch `src/kit/skills/_cli-fab.md`, never deployed copies under `.agents/skills/` or `.claude/skills/`, and cite no fab-kit-only paths

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Deferred Findings

- should-fix — `src/go/fab/cmd/fab/telemetry_test.go:421-426` — `TestExitWaitsForThePing` exercises `run([]string{"score", "--nope"}, ...)` (a Cobra pre-RunE usage error) rather than an actual `*exitCodeError` path such as `run([]string{"serve"}, ...)` when verifying `runCounted` waits for the telemetry ping.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Conform verbatim to the frozen NDJSON v1 wire contract (`serve --stdio`, banner `{"protocol":1,"tool":"fab","version":version}`, 16 MiB line/capture cap, base64 `[]byte` fields, sequential execution, recursive `serve` exit 2, panic exit 1, EOF exit 0) | Locked in plan doc Decisions Already Taken and Frozen Contract | S:95 R:95 A:95 D:95 |
| 2 | Certain | Register hidden `serve` only in `src/go/fab/cmd/fab/` (`newRootCmd()`) with zero changes to `src/go/fab-kit/cmd/fab/main.go` | Plan doc F1 spec targets `src/go/fab/` and router negative-match routing already dispatches non-lifecycle commands to `fab-go` | S:95 R:95 A:95 D:95 |
| 3 | Certain | Replace all 5 in-handler `exit(N)` calls (`memory_index.go:317,325,342`, `pane_open.go:104,115`) with typed `exitCodeError` handled in `runWithContext()` and update `TestDocsIndexMachineHelper` to call `run()` | Exhaustive audit of `src/go/fab/` confirmed these are the only 5 non-main process exits; returning errors preserves exact stdout/stderr/exit codes while keeping the worker alive | S:90 R:90 A:95 D:95 |
| 4 | Certain | Add `fab serve --stdio` row to `src/kit/skills/_cli-fab.md` § Other Commands and update `docs/memory/distribution/kit-architecture.md` during hydrate | Constitution Additional Constraints mandate updating the owning CLI reference partial (`_cli-fab.md`) and tests for any `fab` CLI command change | S:90 R:95 A:95 D:95 |
| 5 | Confident | Reject missing `--stdio` via `&exitCodeError{code: 2, msg: "--stdio flag is required"}` and handle malformed/oversized request lines by returning `id: 0, exit_code: 2` while keeping the worker loop alive (ignoring blank lines) | Matches the frozen contract's exit-2 usage error requirement and standard NDJSON framing resilience without crashing the persistent worker on a bad frame | S:70 R:85 A:80 D:75 |
| 6 | Confident | Remove unused `exit(code)` / `exitProcess` from `src/go/fab/cmd/fab/telemetry.go` once all 5 callers migrate to `exitCodeError`, keeping `runCounted` in `main()` unchanged and updating `TestExitWaitsForThePing` to exercise `exitCodeError` through `run()` | Eliminates dead `os.Exit` wrapper code while preserving `runCounted`'s `ping.Wait()` guarantee for every exit code | S:65 R:85 A:80 D:75 |

6 assumptions (4 certain, 2 confident, 0 tentative).
