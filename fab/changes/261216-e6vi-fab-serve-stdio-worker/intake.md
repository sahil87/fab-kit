# Intake: Hidden `fab serve --stdio` NDJSON v1 Worker

**Change**: 261216-e6vi-fab-serve-stdio-worker
**Created**: 2026-12-16

## Origin

> Execute step F1 (Add hidden fab serve --stdio NDJSON v1 worker in src/go/fab/ + os.Exit audit + tests) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-zero-overhead-ipc-and-custom-tmux.md. Read the whole plan first (Decisions, Frozen Contract, Rules, and F1 Spec bind you), then implement only F1.

Initiated as Wave 1 unit **F1** from the cross-repo zero-overhead IPC plan (`26-12-16-zero-overhead-ipc-and-custom-tmux.md`). All architectural decisions and the NDJSON v1 wire protocol are frozen in the plan doc; F1 ships independently in `fab-kit` with zero cross-repo release gates and full backward compatibility.

## Why

HexoKit orchestrates `fab` alongside `gig`, `hop`, and `wt` as external Go binaries (preserving independent binary upgrades without Go module coupling). Today every daemon call to `fab` — such as `fab config show --origin --json`, `fab config explain --json`, per-key `fab config show`, and `fab resolve --folder` — spawns a cold `fab` → `fab-go` process chain, paying 3–50 ms of cold `fork+exec` overhead per call and multiplying latency across serial chains.

Without a persistent stdio worker mode, HexoKit's new `internal/stdioexec` worker pool (plan unit `P1`) has to fall back to cold `exec.CommandContext` for `fab`. Adding a hidden, stateless `fab serve --stdio` NDJSON v1 worker drops steady-state RPC latency to ~0.2–0.5 ms over a persistent pipe while preserving exact CLI semantics, exit codes, and independent binary upgradeability.

A standalone ~100-line stdlib implementation of the frozen NDJSON v1 contract is chosen over a shared Go module dependency so all Wave 1 repos (`hexokit`, `gig`, `fab-kit`, `hop`, `wt`) ship in parallel with zero `GOPROXY` coupling. Worker-internal caching is explicitly deferred; each request executes against a fresh `newRootCmd()` tree with full stdio/cwd/env/timeout isolation.

## What Changes

### 1. Hidden `fab serve --stdio` NDJSON v1 Worker (`src/go/fab/cmd/fab/serve_stdio.go`)

Add a hidden Cobra subcommand `serveCmd()` registered on `newRootCmd()` in `src/go/fab/cmd/fab/main.go`. Because `serve` is not in `internal.LifecycleCommands`, the `fab` router (`src/go/fab-kit/cmd/fab/main.go`) already routes `fab serve --stdio` directly to `fab-go` via `syscall.Exec` with zero router changes.

#### CLI Invocation Contract
- Hidden Cobra subcommand: `Use: "serve"`, `Hidden: true`, `SilenceUsage: true`, `SilenceErrors: true`, `Args: cobra.NoArgs`.
- Flag: `--stdio` (`bool`, default `false`).
- If `--stdio` is absent, reject with exit code `2` (usage error) and a clear error message on stderr (`ERROR: --stdio flag is required`).
- Must NOT appear in `fab --help` or `fab help-dump` output (`buildNode` in `help_dump.go` filters all `Hidden: true` commands; `TestNoTopLevelCommandCollidesWithRouterAllowlist` continues to pass).
- Uses only Go stdlib (no `net/http` or `crypto/tls`, preserving `TestRuntimeLinksNoNetworkStack`).

#### Framing & Stream Isolation
- Immediately on entry into `serve --stdio`:
  - Save original `protoIn := os.Stdin` and `protoOut := os.Stdout`.
  - Redirect `os.Stdout = os.Stderr` (restored via `defer` on exit) before entering the request loop so stray writes outside a request can never corrupt NDJSON framing.
- Read requests from `bufio.NewReaderSize(protoIn, 64*1024)` using bounded line reading capped at **16 MiB** per line (never `bufio.Scanner`'s 64 KiB default; enforce the 16 MiB cap so an oversized line cannot OOM the worker).
- Every wire message is a single compact JSON object followed by `\n`.

#### Startup Banner (Worker → Client, Line 1)
Emitted immediately on `protoOut` and flushed before reading stdin:

```json
{"protocol":1,"tool":"fab","version":"<main.version>"}
```

```go
type serveBanner struct {
    Protocol int    `json:"protocol"`
    Tool     string `json:"tool"`
    Version  string `json:"version"`
}
```

#### Request & Response Envelopes

```go
type serveRequest struct {
    ID        uint64   `json:"id"`
    Args      []string `json:"args"`
    Dir       string   `json:"dir,omitempty"`
    Stdin     []byte   `json:"stdin_b64,omitempty"`
    EnvUnset  []string `json:"env_unset,omitempty"`
    TimeoutMS int      `json:"timeout_ms,omitempty"`
}

type serveResponse struct {
    ID       uint64 `json:"id"`
    ExitCode int    `json:"exit_code"`
    Stdout   []byte `json:"stdout_b64,omitempty"`
    Stderr   []byte `json:"stderr_b64,omitempty"`
}
```

Go's `encoding/json` marshals/unmarshals `[]byte` as standard base64 automatically, giving byte-exact fidelity for arbitrary binary/ANSI/non-UTF-8 payloads.

#### Per-Request Execution Semantics (Sequential, 1 Request at a Time)
1. **Recursive guard**: If `len(req.Args) > 0 && req.Args[0] == "serve"`, respond immediately with `exit_code: 2` and stderr `"serve cannot be invoked recursively"`.
2. **Stdio capture**: Create `os.Pipe()` pairs for stdout and stderr with concurrent drain goroutines capped at **16 MiB** (continue draining and discarding beyond 16 MiB so pipes never deadlock), plus an `os.Pipe()` for stdin fed from `req.Stdin` in a goroutine and closed. Swap `os.Stdin`, `os.Stdout`, and `os.Stderr` for the duration of the request so BOTH `cmd.InOrStdin()`/`cmd.OutOrStdout()`/`cmd.ErrOrStderr()` AND raw `fmt.Println`/`os.Stdout`/`os.Stderr` (including `internal/config.warnf`) AND inherited child subprocess output are captured cleanly. Close write ends before waiting on drain goroutines, and restore `os.Stdin`/`os.Stdout`/`os.Stderr` in `defer`.
3. **Working directory**: If `req.Dir != ""`, save current working directory via `os.Getwd()`, call `os.Chdir(req.Dir)` (on error → respond `exit_code: 1`, stderr `err.Error()`), and restore original cwd in `defer`.
4. **Environment unset**: For each name in `req.EnvUnset`, save `(old, existed := os.LookupEnv(name))`, call `os.Unsetenv(name)`, and restore original values/absence in `defer`.
5. **Context & timeout**: If `req.TimeoutMS > 0`, derive `ctx, cancel := context.WithTimeout(context.Background(), time.Duration(req.TimeoutMS)*time.Millisecond)` (with `defer cancel()`); otherwise use `context.Background()`.
6. **Fresh command tree**: Construct a brand-new `newRootCmd()` per request via shared `runWithContext(ctx, args, inR, outW, errW)`, binding `SetArgs(req.Args)`, `SetIn`, `SetOut`, `SetErr`, `SetContext(ctx)`, `InitDefaultHelpCmd()`, `InitDefaultCompletionCmd()`, `markRunReached`, and executing `root.ExecuteContext(ctx)` with the exact same exit-code mapping as `main()`.
7. **Malformed request lines**: Skip blank/whitespace-only lines. On JSON decode error or line exceeding 16 MiB, emit `{"id":0,"exit_code":2,"stderr_b64":...}` and continue reading.
8. **Panic containment**: Wrap per-request execution with `defer recover()`. On panic, emit a response with `id: req.ID`, `exit_code: 1`, and panic message on stderr, flush `protoOut`, and terminate the worker process with exit code `1` (by returning `&exitCodeError{code: 1}` from `serve`'s `RunE`) so the client respawns a clean worker rather than reusing potentially corrupted state.
9. **Clean shutdown**: On EOF from `protoIn` (after processing any final non-empty line lacking a trailing newline), flush and exit `0`.

### 2. `os.Exit` / `exit()` Audit & `exitCodeError` Refactor (`src/go/fab/cmd/fab/`)

Full audit of `src/go/fab/` found exactly **5** non-test in-handler process-exit calls (all routed through `exit(code)` in `telemetry.go`; zero direct `os.Exit`, `log.Fatal`, or `syscall.Exit` outside `main.go:124`):

1. `src/go/fab/cmd/fab/memory_index.go:317` — `exit(2)` (tier-2 destructive loss; stderr already written when `!jsonOut`, intentionally silent on stderr when `jsonOut`)
2. `src/go/fab/cmd/fab/memory_index.go:325` — `exit(1)` (tier-1 benign drift with `--json`; JSON already written to stdout, intentionally silent on stderr)
3. `src/go/fab/cmd/fab/memory_index.go:342` — `exit(1)` (tier-0 malformed with `--json`; JSON already written to stdout, intentionally silent on stderr)
4. `src/go/fab/cmd/fab/pane_open.go:104` — `exit(3)` (unreachable tmux server; `Error: ...` already written to `cmd.ErrOrStderr()`)
5. `src/go/fab/cmd/fab/pane_open.go:115` — `exit(3)` (`OpenPlainPane` failure; `Error: ...` already written to `cmd.ErrOrStderr()`)

Replace all 5 calls with returning a typed `exitCodeError` defined in `src/go/fab/cmd/fab/main.go`:

```go
// exitCodeError carries an explicit CLI exit code returned from a command
// handler without calling os.Exit, keeping subcommands safe inside
// `fab serve --stdio`. When msg is empty, runWithContext prints nothing
// (the handler already wrote its output/diagnostics).
type exitCodeError struct {
    code int
    msg  string
}

func (e *exitCodeError) Error() string { return e.msg }
```

In `runWithContext(ctx, args, inR, outW, errW)` (wrapped by existing `run(args, outW, errW)` passing `context.Background()` and `os.Stdin`):
- Check `errors.As(err, &ec)` before the generic `ERROR: %s\n` print: if `ec.msg != ""`, print `fmt.Fprintf(errW, "ERROR: %s\n", ec.msg)`; return `ec.code`.
- Existing behavior for normal operational errors (`reached == true` → `1`), usage errors (`reached == false` → `2`), and success (`0`) remains byte-for-byte identical.
- Update `TestDocsIndexMachineHelper` in `src/go/fab/cmd/fab/docs_index_test.go` to execute via `run(append([]string{"docs-index"}, ...), os.Stdout, os.Stderr)` instead of raw `docsIndexCmd().Execute()` so the subprocess test observes `exitCodeError` exit codes (`1` and `2`) the same way `main()` does.
- Remove the now-unused `exit(code)` helper and `exitProcess` seam in `src/go/fab/cmd/fab/telemetry.go` (all exits now flow cleanly back through `runCounted` → `ping.Wait()` → `os.Exit` in `main()`), and update `TestExitWaitsForThePing` in `src/go/fab/cmd/fab/telemetry_test.go` to assert that `runCounted` waits for the ping when a command returns a non-zero `exitCodeError` through `run()`.

### 3. CLI Reference Update (`src/kit/skills/_cli-fab.md`)

Per Constitution Additional Constraints ("CLI ⇒ docs + tests"), add a row for hidden `fab serve --stdio` in `src/kit/skills/_cli-fab.md` § Other Commands right beside `fab help-dump`:

| Command | Purpose |
|---------|---------|
| `fab serve --stdio` | Hidden NDJSON v1 stdio worker for persistent IPC clients (`--stdio` required; exit 2 otherwise). |

### 4. Tests (`src/go/fab/cmd/fab/serve_stdio_test.go`)

Add comprehensive tests (run under `go test -race ./...`):
- **Banner handshake**: First line is valid JSON with `protocol == 1`, `tool == "fab"`, and `version == main.version`.
- **Missing `--stdio` rejection**: `fab serve` without `--stdio` exits `2` with diagnostic on stderr.
- **Hidden / help-dump / router collision**: `serve` is absent from `fab --help` and `fab help-dump` JSON output, and `TestNoTopLevelCommandCollidesWithRouterAllowlist` passes.
- **Round-trip commands** over a real pipe/subprocess worker:
  - `--version` (exit `0`, stdout contains version)
  - `config show --origin --json` (exit `0`, valid JSON)
  - `config explain --json` (exit `0`, valid JSON)
  - `resolve --folder` with `dir` pointing at a temp fab repo containing an active change (exit `0`, returns expected folder name, cwd restored afterwards)
  - Non-zero operational exit code (`exit_code: 1`, e.g., `resolve nonexistent-change`)
  - Non-zero usage exit code (`exit_code: 2`, e.g., unknown flag or `score` with missing arg)
  - Domain-specific exit code via `exitCodeError` inside the worker (e.g., `docs-index --check --json` tier-1 exit `1` and tier-2 exit `2` without killing the worker — subsequent request on the same worker still succeeds!)
  - `env_unset` removes named env vars during the request and restores them afterward
  - `stdin_b64` passes binary/text stdin to the request
  - `dir` pointing to a nonexistent directory returns `exit_code: 1` with stderr and leaves worker healthy
  - Recursive `serve` rejection (`args: ["serve", "--stdio"]` → `exit_code: 2`, stderr `"serve cannot be invoked recursively"`, worker stays alive)
  - Large payload (>128 KiB stdout/request, proving no 64 KiB `bufio.Scanner` truncation)
  - Timeout cancellation (`timeout_ms`)
  - Panic containment (recovers panic, sends `exit_code: 1` with panic stderr, flushes, and exits worker with code `1`)
  - Clean EOF shutdown (closing client stdin causes worker to exit `0`)
- **Benchmark**: Steady-state round-trip benchmark over the pipe (`BenchmarkServeStdioRoundTrip`) demonstrating sub-millisecond latency.

## Affected Memory

- `distribution/kit-architecture`: (modify) Document hidden `fab serve --stdio` NDJSON v1 worker command in the `fab-go` command inventory, and update the exit-code / telemetry wiring description to reflect that all `fab-go` subcommand exit codes now return via typed `exitCodeError` instead of in-handler `exit(code)` / `os.Exit` calls.

## Impact

- `src/go/fab/cmd/fab/serve_stdio.go` (new)
- `src/go/fab/cmd/fab/serve_stdio_test.go` (new)
- `src/go/fab/cmd/fab/main.go` (register `serveCmd()`, add `exitCodeError` and `runWithContext()`)
- `src/go/fab/cmd/fab/memory_index.go` (replace 3 `exit(N)` calls with `&exitCodeError{code: N}`)
- `src/go/fab/cmd/fab/pane_open.go` (replace 2 `exit(3)` calls with `&exitCodeError{code: 3}`)
- `src/go/fab/cmd/fab/telemetry.go` (remove unused `exit()`/`exitProcess` seam)
- `src/go/fab/cmd/fab/docs_index_test.go` (update `TestDocsIndexMachineHelper` to route through `run()`)
- `src/go/fab/cmd/fab/telemetry_test.go` (update `TestExitWaitsForThePing` for `exitCodeError` path)
- `src/kit/skills/_cli-fab.md` (add hidden `fab serve --stdio` entry under § Other Commands)
- `src/go/fab-kit/` — untouched (`serve` already routes through negative-match `execFabGo`; verify both Go modules pass `go test -race ./...`)

## Open Questions

None — all decisions and the wire contract are locked by the cross-repo IPC plan and verified against the live `fab-kit` codebase.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Conform verbatim to the frozen NDJSON v1 wire contract (`serve --stdio`, banner `{"protocol":1,"tool":"fab","version":version}`, 16 MiB line/capture cap, base64 `[]byte` fields, sequential execution, recursive `serve` exit 2, panic exit 1, EOF exit 0) | Locked in plan doc Decisions Already Taken and Frozen Contract | S:95 R:95 A:95 D:95 |
| 2 | Certain | Register hidden `serve` only in `src/go/fab/cmd/fab/` (`newRootCmd()`) with zero changes to `src/go/fab-kit/cmd/fab/main.go` | Plan doc F1 spec targets `src/go/fab/` and router negative-match routing already dispatches non-lifecycle commands to `fab-go` | S:95 R:95 A:95 D:95 |
| 3 | Certain | Replace all 5 in-handler `exit(N)` calls (`memory_index.go:317,325,342`, `pane_open.go:104,115`) with typed `exitCodeError` handled in `runWithContext()` and update `TestDocsIndexMachineHelper` to call `run()` | Exhaustive audit of `src/go/fab/` confirmed these are the only 5 non-main process exits; returning errors preserves exact stdout/stderr/exit codes while keeping the worker alive | S:90 R:90 A:95 D:95 |
| 4 | Certain | Add `fab serve --stdio` row to `src/kit/skills/_cli-fab.md` § Other Commands and update `docs/memory/distribution/kit-architecture.md` during hydrate | Constitution Additional Constraints mandate updating the owning CLI reference partial (`_cli-fab.md`) and tests for any `fab` CLI command change | S:90 R:95 A:95 D:95 |
| 5 | Confident | Reject missing `--stdio` via `&exitCodeError{code: 2, msg: "--stdio flag is required"}` and handle malformed/oversized request lines by returning `id: 0, exit_code: 2` while keeping the worker loop alive (ignoring blank lines) | Matches the frozen contract's exit-2 usage error requirement and standard NDJSON framing resilience without crashing the persistent worker on a bad frame | S:70 R:85 A:80 D:75 |
| 6 | Confident | Remove the unused `exit(code)` / `exitProcess` helper from `src/go/fab/cmd/fab/telemetry.go` once all 5 callers migrate to `exitCodeError`, keeping `runCounted` in `main()` unchanged and updating `TestExitWaitsForThePing` to exercise `exitCodeError` through `run()` | Eliminates dead `os.Exit` wrapper code while preserving `runCounted`'s `ping.Wait()` guarantee for every exit code and keeping `telemetry.go` consistent with `kit-architecture.md` | S:65 R:85 A:80 D:75 |

6 assumptions (4 certain, 2 confident, 0 tentative, 0 unresolved).
