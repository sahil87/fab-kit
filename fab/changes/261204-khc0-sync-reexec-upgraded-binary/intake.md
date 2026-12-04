# Intake: Sync Re-Execs the Upgraded fab-kit Binary After Auto-Update

**Change**: 261204-khc0-sync-reexec-upgraded-binary
**Created**: 2026-12-04

## Origin

> fix: fab sync should re-exec the upgraded fab-kit binary after an in-guard auto-update instead of failing with "re-run 'fab sync'".

Conversational — started in a `/fab-discuss` session. The user shared a terminal screenshot: `fab sync` in a project pinned to v2.32.5 while the system had v2.32.4. The run printed `Project needs v2.32.5 but system has v2.32.4. Attempting update...`, ran `brew upgrade` successfully (including brew's `Cleanup` removing `/home/linuxbrew/.linuxbrew/Cellar/fab-kit/2.32.4`), then printed `Updated to v2.32.5.` followed by `ERROR: fab-kit was updated to v2.32.5 — re-run 'fab sync'`. A second manual `fab sync` then succeeded. User question: "If fab sync requires a fab-kit update, it always needs to run twice. Can this be fixed?"

Agent diagnosis + proposal (user said "yes" to starting the change):
- The failure is deliberate in `versionGuard` (`src/go/fab-kit/internal/sync.go`) — after a successful update the in-memory process is still the old binary, so it refuses to continue.
- `docs/memory/distribution/kit-architecture.md` § "Post-State Version Guard with Threaded Binary Version" lists "re-exec'ing the upgraded binary inside the guard" under **Rejected**, with no recorded rationale. The only rationale found anywhere is a verifier note in `docs/specs/findings/binary-review-2026-06-12.md` claiming the guard "cannot re-exec in-process" — which is false: the `fab` router already does `syscall.Exec` into `fab-kit`/`fab-go` (`src/go/fab-kit/cmd/fab/main.go`), and releases are darwin/linux only (justfile `platforms=("darwin/arm64" "darwin/amd64" "linux/arm64" "linux/amd64")`), so `syscall.Exec` is portable across every shipped target.
- Fix: replace the "re-run" error with a one-shot `syscall.Exec` of the newly installed binary, keeping the existing error as the fallback.

## Why

**Problem**: Whenever a project's pinned version (`fab/.fab-version`) is newer than the installed fab-kit, `fab sync` auto-updates via Homebrew and then *always* exits non-zero with `fab-kit was updated to vX — re-run 'fab sync'`. The user must run the same command twice. This hits every machine on every kit bump (e.g., after pulling a `chore: upgrade fab-kit` commit), and also bites unattended callers: `wt create` → `wt init` runs `fab sync` in every new worktree, so a fresh worktree after a kit bump ends up half-initialized (non-zero exit, no skills deployed) until someone notices and re-runs.

**Consequence of not fixing**: persistent friction on every upgrade; scripted/automated callers see a spurious failure exit code for what is actually a successful, self-healed state.

**Why this approach**: The safety property behind the current design — "never continue the current sync on code older than the pinned version" — is preserved exactly: the old process never runs any sync step after the guard trips; it is *replaced* by the new binary, which runs the whole command from scratch. Alternatives considered:
- *Keep fail-and-re-run* (status quo) — safe but the double-run is the complaint.
- *Continue in-process after update* — rejected (and remains rejected): runs old code against a newer pinned kit.
- *Spawn the new binary as a child and propagate its exit code* — works but leaves the stale parent alive, doubles stdio plumbing, and diverges from the router's established `syscall.Exec` pattern. Re-exec is simpler and process-transparent.

## What Changes

### 1. `versionGuard` re-execs on successful post-state (`src/go/fab-kit/internal/sync.go`)

Current tail of the post-state check:

```go
installed, verErr := installedBinaryVersion()
if verErr == nil && compareSemver(fabVersion, installed) <= 0 {
    return fmt.Errorf("fab-kit was updated to v%s — re-run 'fab sync'", installed)
}
```

New behavior in that branch:

```go
if verErr == nil && compareSemver(fabVersion, installed) <= 0 {
    if os.Getenv(reexecEnvVar) == "" {
        fmt.Printf("Re-running with fab-kit v%s...\n", installed)
        // reexecFabKit only returns on failure; success replaces this process.
        if err := reexecFabKit(installed); err != nil {
            fmt.Fprintf(os.Stderr, "WARN: cannot re-exec upgraded fab-kit: %v\n", err)
        }
    }
    return fmt.Errorf("fab-kit was updated to v%s — re-run 'fab sync'", installed)
}
```

with:

```go
// reexecEnvVar marks a process started by versionGuard's re-exec, so the
// guard re-execs at most once (loop guard).
const reexecEnvVar = "FAB_KIT_REEXEC"

// reexecFabKit replaces the current process with the fab-kit binary now on
// PATH, same argv tail, with reexecEnvVar set. Package var = test seam
// (same pattern as installedBinaryVersion / isBrewInstalled).
var reexecFabKit = func(installed string) error {
    bin, err := exec.LookPath("fab-kit")
    if err != nil {
        return err
    }
    argv := append([]string{bin}, os.Args[1:]...)
    env := append(os.Environ(), reexecEnvVar+"="+installed)
    return syscall.Exec(bin, argv, env)
}
```

Exact constraints:
- **Resolve via `exec.LookPath("fab-kit")`, NOT `os.Executable()`** — brew's post-upgrade `Cleanup` deletes the old Cellar directory (visible in the user's screenshot), so the running binary's own path no longer exists; the PATH symlink points at the new Cellar binary (this is the same resolution `installedBinaryVersion()` already uses).
- **argv = `[bin] + os.Args[1:]`** — the `fab` router already execs `fab-kit` with `argv = [bin, args...]`, so `os.Args[1:]` inside fab-kit is exactly the subcommand + flags (e.g. `sync --shim`). The re-exec'd process reruns the full cobra command from the top.
- **Loop guard**: `FAB_KIT_REEXEC` set → never re-exec again; fall through to the existing `re-run 'fab sync'` error. Prevents an infinite exec loop if the PATH binary misreports its version or the guard trips again for any reason.
- **Exec failure** (LookPath miss, `syscall.Exec` error): print a `WARN:` line to stderr and fall through to the existing `re-run 'fab sync'` error — strictly no worse than today.
- All other guard branches (dev bypass, sufficient version, update failed, unverifiable post-state, Homebrew tap release-lag) are **unchanged**.
- `FAB_KIT_PATH` override path is unchanged (guard is skipped entirely there).

### 2. Callers inherit the behavior

`Sync` is reached from three commands: `fab-kit sync` (`cmd/fab-kit/main.go`), `Init` (`internal/init.go`, via `runSync(systemVersion, latest, …)`), and `Upgrade` (`internal/upgrade.go`, via `runSync(systemVersion, targetVersion, …)`). Since the re-exec reruns `os.Args[1:]`, `fab init` / `fab upgrade-repo` rerun the *whole command* on the new binary. This is safe:
- `Init` is idempotent on re-run: `generateProjectConfig` leaves an existing `config.yaml` untouched; the version stamps are rewritten to the same value; `LatestVersion()` re-resolves the same release.
- `Upgrade` stamps `fab/.fab-version` only after sync succeeds, so at re-exec time nothing is stamped yet and the rerun starts clean. (In practice the guard only trips for `upgrade-repo --latest` / an explicit version newer than the binary; the no-arg default targets the installed binary's own version.)
No code changes needed in `init.go` / `upgrade.go`.

### 3. Tests (`src/go/fab-kit/internal/sync_test.go`)

Extend `overrideGuardSeams` (or add a sibling helper) to also stub `reexecFabKit` and restore it on cleanup. Ensure `FAB_KIT_REEXEC` is controlled per test via `t.Setenv`.
- `TestVersionGuard_PostStateUpdatedFailsCurrentSync` → rework into a re-exec test: post-state new enough, `FAB_KIT_REEXEC` unset → the `reexecFabKit` stub is called exactly once with the installed version. (Stub returns an error to emulate "exec returned" so the function can return in-test; assert the fallback error still carries `re-run 'fab sync'`.)
- **New — loop guard**: `FAB_KIT_REEXEC` already set → stub NOT called; error contains `re-run 'fab sync'`.
- **New — exec failure fallback**: stub returns an error → error contains `re-run 'fab sync'` (fallback preserved).
- Existing tests (dev bypass, sufficient version, not-brew, brew release lag, unverifiable post-state) must also assert the re-exec stub is never invoked on those paths — guard against a stray real `syscall.Exec` in the test binary. The default stub in tests should fail the test if called unexpectedly.

### 4. CLI reference (`src/kit/skills/_cli-fab.md`, `sync` row)

The row currently says: "The version guard exits non-zero whenever it trips: either `fab-kit was updated to vX — re-run 'fab sync'` (auto-update landed; the current run still ran old code) or actionable too-old instructions…". Reword to: when the auto-update lands, the guard prints `Re-running with fab-kit vX...` and replaces the process with the upgraded binary (same arguments, at most once — `FAB_KIT_REEXEC` loop guard), so a single `fab sync` completes; `fab-kit was updated to vX — re-run 'fab sync'` remains only as the fallback when the re-exec cannot happen (exec failure, or the guard trips again inside a re-exec'd process). The too-old branches and "never continues on a binary older than the pinned version" stay. This is a behavior-contract change for the command, so the partial MUST be updated (Constitution Additional Constraints).

## Affected Memory

- `distribution/kit-architecture`: (modify) § "Post-State Version Guard with Threaded Binary Version" — replace "installed-now-new-enough → `fab-kit was updated to vX — re-run 'fab sync'`" with the re-exec behavior (LookPath resolution, `FAB_KIT_REEXEC` one-shot loop guard, re-run error as fallback); move "re-exec'ing the upgraded binary inside the guard" out of **Rejected**, recording why it's now chosen (the "cannot re-exec in-process" premise was wrong; router precedent; darwin/linux-only targets) and keep "continue in-process on the old binary" rejected. Also touch the sync pipeline description (step 2 version guard) if it states the guard always fails when tripped.
- `distribution/distribution`: (modify) only if its sync/upgrade-repo/init flow text states the guard fails the run after a successful update — sweep for the old claim.

## Impact

- **Code**: `src/go/fab-kit/internal/sync.go` (versionGuard + new const/seam; new import `syscall`), `src/go/fab-kit/internal/sync_test.go`.
- **Kit docs**: `src/kit/skills/_cli-fab.md` (`sync` row).
- **Memory**: `docs/memory/distribution/kit-architecture.md` (+ possibly `distribution.md`).
- **Affected commands**: `fab sync` / `fab-kit sync`, and transitively `fab init`, `fab upgrade-repo` (and `wt init`, which runs `fab sync`).
- **Platform**: `syscall.Exec` is Unix-only; all release targets are darwin/linux, and the router already depends on it.
- No migration (no user-data restructuring), no new CLI flags or commands.

## Open Questions

- None blocking. (Env var name `FAB_KIT_REEXEC` and the `Re-running with fab-kit vX...` wording are agent-chosen and easily changed.)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Replace the post-update "re-run" error with `syscall.Exec` of the upgraded fab-kit, same argv tail | Discussed — user approved the proposed fix ("yes") | S:90 R:85 A:90 D:85 |
| 2 | Certain | Resolve the new binary with `exec.LookPath("fab-kit")`, not `os.Executable()` | Discussed — brew cleanup deletes the old Cellar dir (seen in screenshot); matches `installedBinaryVersion()` | S:90 R:90 A:95 D:90 |
| 3 | Certain | One-shot loop guard via `FAB_KIT_REEXEC` env var; if set, return the existing re-run error | Discussed — prevents exec loops if post-state misreports | S:85 R:90 A:85 D:80 |
| 4 | Certain | Exec failure falls back to the existing `re-run 'fab sync'` error (plus stderr WARN) | Discussed — strictly no worse than today | S:85 R:90 A:90 D:85 |
| 5 | Certain | Exec behind a package-var seam `reexecFabKit`, stubbed in tests | Discussed; same seam pattern as `installedBinaryVersion`/`isBrewInstalled` | S:85 R:95 A:95 D:90 |
| 6 | Confident | `init`/`upgrade-repo` re-exec the whole command with no extra code | Discussed; verified Init is re-run safe (config.yaml left untouched) and Upgrade stamps only after sync | S:75 R:80 A:80 D:75 |
| 7 | Confident | Flip the kit-architecture.md "Rejected: re-exec" entry, citing the router precedent and darwin/linux-only targets | Discussed — only recorded rationale ("cannot re-exec in-process") was factually wrong | S:80 R:90 A:80 D:80 |
| 8 | Confident | Update `_cli-fab.md` `sync` row — it quotes the re-run message as the success-path outcome | Verified by grep; constitution requires CLI reference updates for behavior changes | S:80 R:90 A:90 D:85 |
| 9 | Confident | Print `Re-running with fab-kit vX...` to stdout before exec | Agent choice — mirrors existing `Updated to vX.` progress line; trivially changeable | S:55 R:95 A:75 D:70 |
| 10 | Confident | Leave `FAB_KIT_REEXEC` set in the re-exec'd process env (no unset) | Harmless for child processes (project sync scripts, direnv); a nested sync would just skip a second re-exec | S:50 R:90 A:70 D:70 |
| 11 | Confident | No Windows fallback needed | Release targets are darwin/linux only (justfile); router already uses `syscall.Exec` | S:70 R:85 A:90 D:85 |

11 assumptions (5 certain, 6 confident, 0 tentative, 0 unresolved).
