# Plan: Shared Telemetry Ping

**Change**: 261206-75px-shared-telemetry-ping
**Intake**: `intake.md`

> Adopted change — code authored off-pipeline. Apply was skipped; this plan is reverse-engineered from the branch diff to feed hydrate.

## Requirements

### Which binary reports usage

fab-kit reports usage through the toolkit's shared sender, `github.com/sahil87/shll/src/telemetry` v0.1.0, as tool `fab-kit`. Two of its three binaries send: the `fab-go` runtime, which runs every workflow command, and the `fab-kit` manager, which runs the workspace commands. The `fab` router never sends. It hands every command off with a process-replacing exec, so nothing it starts lives to the end of the command, and the process it execs into does.

One use of `fab` produces at most one ping. The router execs into exactly one of the two senders, both send under the one tool name, and the sender keeps one sent-today marker per tool name, so a day one binary has reported is a day the other stays quiet. When the manager runs the runtime as a child (`fab init`, `fab upgrade-repo`), the sender's own reservation holds the second request back while the first is still in flight.

Each binary reports its own build-stamped version. For the runtime that is the kit version the project pins, since that is the code that ran. For the manager it is the version Homebrew installed. Runtimes cached from before this change do not send; on those projects only the manager's commands report.

### How the ping is wired

Each sending binary's `main` goes through one small function, `runCounted(args, command)`. It starts the ping, runs the command, gives the ping its moment, and returns the command's exit code unchanged. The sender decides everything else: at most one ping per UTC day, nothing from a development build, under `CI` or `DO_NOT_TRACK`, after `shll telemetry disable`, before the one-time notice has aged 24 hours, or for a housekeeping invocation.

Every ending of the process waits for the ping. Handlers that pick their own exit code end through `exit(code)`: docs-index exits 1 and 2 and pane open's exit 3 in the runtime, and doctor's failure count in the manager. The two endings inside the manager's `internal` package that never return to `main`, the not-managed exit 3 in `RequireManagedRepo` and the re-exec in `versionGuard`, call the `internal.BeforeExit` hook first, which `runCounted` points at the ping's wait. The wait is at most 300 ms and happens only when a request is in flight.

No command's stdout, help, or exit code changes.

### What is not counted

Beyond the sender's housekeeping list, one invocation is not counted: `fab sync` outside a fab-managed repo. `wt` runs `fab sync` as the default init of every worktree it creates, in any repo, and there it does nothing and exits 3. The manager checks for a managed repo before starting the ping for `sync`. `fab sync` inside a managed repo counts, including one whose version pin cannot be read. Commands are not excluded for being frequent.

### The demo rig

The `just demo` rig runs binaries stamped with the real kit version in a throwaway home. Its environment sets `DO_NOT_TRACK=1`, so rig builds never report and never print the sender's one-time notice.

### Tests and the router guard

Each sending binary's tests drive `runCounted` against a local server through `telemetrytest.Isolate`: once per day and again the next day, nothing under `DO_NOT_TRACK=1`, `CI`, or a development version, nothing for housekeeping, nothing after or during the other binary's ping, and every ending waiting. The manager's tests also cover the `sync` exclusion. A test in the router's package fails if the router or the `internal` package it links ever imports the sender.

### README

The README carries a short Telemetry section: what is sent, how to turn it off, and links to the public numbers and the contract. Deployed kit content says nothing about telemetry.

## Tasks

- [x] Adopted: implementation authored outside the pipeline (see branch `261206-75px-shared-telemetry-ping`, adopted from `telemetry-ping`).

## Acceptance

- [x] Adopted: code already authored; a diff-only review runs in this pipeline.

## Assumptions

0 assumptions.

## Deferred Findings

- scope — `justfile:3-4` — `just build` / `just install` stamp the binaries with the plain release version from `src/kit/VERSION`, so the sender treats a local source build as a release and it reports usage from a contributor's machine. Addressed in part after the review pass: the README no longer claims that development builds never send, and `CONTRIBUTING.md` tells contributors how to opt out. Still open: making local builds silent by default (a dev suffix on local stamps, if `local-versions` resolution allows it).
- should-fix — `docs/memory/distribution/kit-architecture.md:249-250,533-536` — memory still says `RequireManagedRepo` and doctor end through a bare `os.Exit`, and that the not-managed path is deliberately untested. They now end through `internal.BeforeExit` + `exitProcess` / `exit()`, and `TestRequireManagedRepo_NotManaged` covers that path. No memory file records the telemetry behavior yet: which binaries send, the shared `fab-kit` tool name, the `sync` exclusion, and the demo rig's `DO_NOT_TRACK`. Hydrate should cover this.
