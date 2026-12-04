# Plan: Sync Re-Execs the Upgraded fab-kit Binary After Auto-Update

**Change**: 261204-khc0-sync-reexec-upgraded-binary
**Intake**: `intake.md`

## Requirements

### Distribution: Version Guard Re-Exec

#### R1: Re-exec the upgraded binary on successful post-state
When `versionGuard` trips (`fab_version > systemVersion`), the auto-update runs, and the post-state check confirms the `fab-kit` on PATH is now `>= fab_version`, the guard SHALL print `Re-running with fab-kit v{installed}...` to stdout and replace the current process (`syscall.Exec`) with the PATH-resolved `fab-kit` binary, passing `os.Args[1:]` unchanged and the current environment plus `FAB_KIT_REEXEC={installed}`. The old process SHALL NOT run any further sync step.

- **GIVEN** a project pinned to v2.32.5 and a running fab-kit v2.32.4
- **WHEN** `fab sync` auto-updates and `fab-kit --version` on PATH now reports v2.32.5
- **THEN** the process is replaced by the new `fab-kit sync` (same args) and a single invocation completes the sync

#### R2: Resolve the new binary via PATH
The re-exec target MUST be resolved with `exec.LookPath("fab-kit")`, never `os.Executable()` (brew's post-upgrade cleanup deletes the old Cellar directory the running binary lives in).

- **GIVEN** brew cleanup removed the old Cellar dir
- **WHEN** the guard re-execs
- **THEN** it execs the PATH symlink target (the new Cellar binary), not the deleted path

#### R3: One-shot loop guard
When `FAB_KIT_REEXEC` is non-empty in the environment, the guard MUST NOT re-exec again; on the successful-post-state branch it SHALL return the existing `fab-kit was updated to v{installed} — re-run 'fab sync'` error.

- **GIVEN** a process started by a previous re-exec (`FAB_KIT_REEXEC` set)
- **WHEN** the guard trips again and the post-state looks new enough
- **THEN** no exec occurs and the run fails with the `re-run 'fab sync'` error

#### R4: Exec failure falls back to the existing error
If resolving or exec'ing the new binary fails, the guard SHALL print `WARN: cannot re-exec upgraded fab-kit: {err}` to stderr and return the existing `fab-kit was updated to v{installed} — re-run 'fab sync'` error. All other guard branches (dev bypass, sufficient version, update failed, unverifiable post-state, release lag) and the `FAB_KIT_PATH` skip SHALL be unchanged and SHALL never re-exec.

- **GIVEN** the post-state is new enough but `exec.LookPath`/`syscall.Exec` fails
- **WHEN** the guard runs
- **THEN** a WARN line is printed and the run fails with the `re-run 'fab sync'` error

#### R5: Testable seam
The exec SHALL sit behind a package-level function variable `reexecFabKit func(installed string) error` (same seam pattern as `installedBinaryVersion` / `isBrewInstalled`), with the loop-guard variable name held in a named constant `reexecEnvVar = "FAB_KIT_REEXEC"`.

- **GIVEN** unit tests for `versionGuard`
- **WHEN** they stub `reexecFabKit`
- **THEN** no real `syscall.Exec` ever runs in the test binary

### Kit Docs: CLI Reference

#### R6: `sync` row documents re-exec
The `sync` row in `src/kit/skills/_cli-fab-lifecycle.md` (the partial that now owns `sync` after upstream's `_cli-fab.md` split) SHALL describe the re-exec success path (`Re-running with fab-kit vX...`, same arguments, at most once via `FAB_KIT_REEXEC`) and demote `fab-kit was updated to vX — re-run 'fab sync'` to the fallback (exec failure or guard re-tripping inside a re-exec'd process), keeping the "never continues on a binary older than the pinned version" contract and the too-old branches.

- **GIVEN** an agent reading the CLI reference
- **WHEN** it looks up what `fab sync` does after an auto-update
- **THEN** it learns a single run completes, with re-run only as a fallback

### Non-Goals

- No changes to `init.go` / `upgrade.go` — they reach `Sync` via `runSync` and inherit the re-exec (whole command reruns; both are re-run safe).
- No Windows support — release targets are darwin/linux only; the router already uses `syscall.Exec`.
- No unsetting of `FAB_KIT_REEXEC` in the re-exec'd process.

### Design Decisions

#### Re-Exec the Upgraded Binary Instead of Fail-and-Re-Run
**Decision**: after a successful in-guard auto-update, `versionGuard` `syscall.Exec`s the PATH-resolved `fab-kit` with the same argv, at most once (`FAB_KIT_REEXEC`), falling back to the `re-run 'fab sync'` error.
**Why**: the old fail-and-re-run forced every kit bump to cost two invocations and gave unattended callers (`wt init` → `fab sync`) a spurious failure. The safety property — no sync step runs on code older than the pin — is preserved because the old process is replaced, not continued.
**Rejected**: fail-and-re-run (the double-run friction); continuing in-process (old code on a newer pin); spawning the new binary as a child (stale parent, stdio plumbing, diverges from the router's exec pattern). The earlier rejection of re-exec rested on a "cannot re-exec in-process" premise that was false — the `fab` router already execs.
*Introduced by*: 261204-khc0-sync-reexec-upgraded-binary

## Tasks

### Phase 2: Core Implementation

- [x] T001 In `src/go/fab-kit/internal/sync.go`: add `const reexecEnvVar = "FAB_KIT_REEXEC"`, the `reexecFabKit` package-var seam (LookPath → `syscall.Exec(bin, [bin]+os.Args[1:], os.Environ()+FAB_KIT_REEXEC=installed)`), and the re-exec step in `versionGuard`'s successful-post-state branch with loop guard, stdout progress line, stderr WARN on failure, and fallthrough to the existing re-run error; update the `versionGuard` doc comment <!-- R1 R2 R3 R4 R5 --> <!-- rework: syscall.Exec does not dedupe env; an inherited FAB_KIT_REEXEC entry shadows the appended one — build env with exactly one entry -->
- [x] T002 In `src/go/fab-kit/internal/sync_test.go`: extend the guard-seam helper to stub `reexecFabKit` (default stub fails the test if called) and clear `FAB_KIT_REEXEC`; rework `TestVersionGuard_PostStateUpdatedFailsCurrentSync` into a re-exec test; add loop-guard and exec-failure tests; assert no re-exec on the other branches <!-- R1 R3 R4 R5 --> <!-- rework: add exported-empty FAB_KIT_REEXEC regression test via a raw (non-deduping) subprocess -->
- [x] T003 Run `go test ./internal/...` in `src/go/fab-kit` (plus `go vet`) and fix failures <!-- R1 R3 R4 R5 -->

### Phase 4: Polish

- [x] T004 [P] Update the `sync` row in `src/kit/skills/_cli-fab-lifecycle.md` per R6 <!-- R6 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: On successful post-state with `FAB_KIT_REEXEC` unset, `versionGuard` calls `reexecFabKit(installed)` exactly once after printing `Re-running with fab-kit v{installed}...`
  The post-state test counts one call with 1.0.0. The progress line precedes the call in versionGuard.
- [x] A-002 R2: The production `reexecFabKit` resolves the binary with `exec.LookPath("fab-kit")` and passes `[bin] + os.Args[1:]` with `FAB_KIT_REEXEC={installed}` appended to `os.Environ()`
  An isolated `sync --shim` preserved both arguments. The replacement Go process read `FAB_KIT_REEXEC=1.0.0` with the incoming marker both unset and exported empty. The unit test also verified that unrelated variables survive.
- [x] A-003 R5: `reexecFabKit` is a package var and `reexecEnvVar` a named constant
  sync.go declares the constant and package-level function variable.
- [x] A-004 R6: `_cli-fab-lifecycle.md` `sync` row describes re-exec as the success path and the re-run message as the fallback
  The lifecycle reference describes the success path, one-shot marker, fallback, and too-old outcomes.

### Behavioral Correctness

- [x] A-005 R1: The guard no longer unconditionally returns the re-run error when the update landed; the re-run error is only reached when exec is skipped or fails
  The subprocess received control through the production exec call. The pre-set marker and simulated exec error reached the fallback.

### Scenario Coverage

- [x] A-006 R1: A test asserts the stub is invoked once with the installed version
  TestVersionGuard_PostStateUpdatedReexecs passed.
- [x] A-007 R3: A test asserts no invocation when `FAB_KIT_REEXEC` is set, with the `re-run 'fab sync'` error returned
  TestVersionGuard_ReexecLoopGuard passed with the fail-on-call stub and the expected fallback.
- [x] A-008 R4: A test asserts the `re-run 'fab sync'` error when the stub returns an error
  TestVersionGuard_ReexecFailureFallsBack passed.

### Edge Cases & Error Handling

- [x] A-009 R4: Dev bypass, sufficient version, not-brew, release-lag, and unverifiable-post-state tests run with a stub that fails on call, proving those paths never re-exec
  The five guard-path tests passed with the fail-on-call stub installed.

### Code Quality

- [x] A-010 Pattern consistency: the seam mirrors `installedBinaryVersion`/`isBrewInstalled`; the exec mirrors `execFabKit` in `cmd/fab/main.go`
  The seam follows update.go's package-variable pattern and the router's argv and syscall.Exec convention.
- [x] A-011 No unnecessary duplication: LookPath/exec logic stays a small seam; no duplicated version-parsing
  The seam uses the existing post-state version and contains no additional version parsing.
- [x] A-012 No magic strings: env var name is the `reexecEnvVar` constant
  Production code and tests reference the named constant.
- [x] A-013 Go changes ship tests: `sync_test.go` updated in the same change and `go test ./internal/...` passes
  The added tests are in sync_test.go. go test -count=1 ./internal/... passed.
- [x] A-014 CLI ⇒ docs: the owning CLI reference partial is updated for the changed `sync` behavior
  The sync row in the owning lifecycle partial describes the changed behavior.

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None. The existing fallback still handles a failed exec or a repeated guard trip.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | `sync` row lives in `_cli-fab-lifecycle.md` after upstream's split (#738) | Verified by grep after rebase onto v2.32.6 | S:90 R:95 A:95 D:95 |
| 2 | Confident | Stub signature `func(installed string) error` (installed version passed for the env value) | Keeps the env value testable; trivially changeable | S:70 R:95 A:85 D:75 |
| 3 | Confident | Memory updates (kit-architecture.md DD, distribution.md sweep) are left to hydrate, not apply tasks | Pipeline convention — hydrate owns docs/memory | S:80 R:90 A:90 D:85 |

3 assumptions (1 certain, 2 confident, 0 tentative).
