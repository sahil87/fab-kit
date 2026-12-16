# Plan: Delegate `fab-kit update` to `shll` and Publish `checksums.txt`

**Change**: 261216-nlww-shll-update-delegate-and-checksums
**Intake**: `intake.md`

## Requirements

### Distribution: `fab-kit update` Delegation & Fallback

#### R1: Delegate Managed Installs Up to `shll update fab-kit`
`internal.Update` SHALL classify whether the running `fab-kit` binary is shll-managed (via `isShllPath(rawExe, resolvedExe)` checking for `"/shll/libexec/"` or `"/shll/bin/"` on slash-normalized paths, behind package-var seam `isShllInstalled`) or Homebrew-installed (existing `isBrewInstalled` seam checking symlink-resolved path for `"/Cellar/"`). When `shll` is found on `PATH` (via package-var seam `lookPathShll`) AND (`isShllInstalled()` OR `isBrewInstalled()`), `Update` MUST execute `shll update fab-kit` via `exec.CommandContext`, streaming `Stdin`/`Stdout`/`Stderr` cleanly, ignoring `skipBrewUpdate` (never passing `--skip-brew-update` to `shll`), and returning `cmd.Run()` directly.

- **GIVEN** `fab-kit` is installed under `shll/libexec` or `shll/bin` and `shll` is on `PATH`
- **WHEN** `fab-kit update` (with or without `--skip-brew-update`) runs
- **THEN** it executes `shll update fab-kit` with inherited stdio, never invokes `brew`, and returns `shll`'s outcome

- **GIVEN** `fab-kit` is installed under `/Cellar/` and `shll` is on `PATH`
- **WHEN** `fab-kit update` runs
- **THEN** it delegates to `shll update fab-kit` (so `shll` migrates the install off Homebrew) and never invokes `brew`

#### R2: Preserve `/Cellar/` Homebrew Fallback and Fail Loudly on Broken `shll` Installs
When `shll` is NOT on `PATH`:
- If `isShllInstalled()` is true, `Update` MUST return a genuine non-zero operational error (NOT `ErrNotBrewInstalled`) explaining that `fab-kit` is managed by `shll` but `shll` was not found on `PATH`, without invoking `brew`.
- If `isBrewInstalled()` is true (and `!isShllInstalled()`), `Update` MUST execute the existing `/Cellar/` Homebrew fallback verbatim (`brew update --quiet` unless `skipBrewUpdate`, `brew info --json=v2 fab-kit`, exit `0` without `brew upgrade` when `latest == currentVersion`, unbounded `brew upgrade fab-kit` with inherited stdout/stderr and no timeout or `SIGKILL`).

- **GIVEN** `fab-kit` is installed under `/Cellar/` and `shll` is absent from `PATH`
- **WHEN** `fab-kit update` runs with `--skip-brew-update`
- **THEN** it skips `brew update`, runs `brew info` and (when outdated) `brew upgrade fab-kit` unbounded, and exits `0` on success or already-up-to-date

- **GIVEN** `fab-kit` is installed under `shll/libexec` or `shll/bin` and `shll` is absent from `PATH`
- **WHEN** `fab-kit update` runs
- **THEN** it exits non-zero with an actionable error naming `shll` and `PATH`, without invoking `brew` or degrading to exit `0`

#### R3: Degrade Cleanly on Unmanaged/Dev Builds While Preserving `versionGuard`
When neither `isShllInstalled()` nor `isBrewInstalled()` holds (regardless of whether `shll` is on `PATH`), `internal.Update` MUST print manual-update guidance naming both `shll` and Homebrew and return the `ErrNotBrewInstalled` sentinel. `updateCmd`'s `RunE` MUST map `errors.Is(err, internal.ErrNotBrewInstalled)` to `nil` (exit `0`), while `versionGuard` (`src/go/fab-kit/internal/sync.go`) continues to fail on too-old unmanaged binaries using the sentinel and prints updated guidance referencing `shll update fab-kit` alongside `brew upgrade fab-kit`.

- **GIVEN** `fab-kit` is a dev or hand-placed binary outside `shll/` and `/Cellar/`
- **WHEN** `fab-kit update` runs (whether `shll` is on `PATH` or not)
- **THEN** `internal.Update` returns `ErrNotBrewInstalled` and the `fab-kit update` CLI exits `0` with manual-update guidance

- **GIVEN** a project pins `fab_version` newer than a dev/unmanaged `fab-kit` binary
- **WHEN** `versionGuard` runs during `fab sync`
- **THEN** `versionGuard` fails with actionable manual-update guidance referencing `shll update fab-kit` and `brew upgrade fab-kit`

#### R4: CLI Surface Compatibility & Exit Code Propagation
`fab-kit update` MUST retain `--skip-brew-update` in its flags and `--help` output, update its `Short` description in both `internal.LifecycleCommands` (`src/go/fab-kit/internal/lifecycle.go`) and `updateCmd()` (`src/go/fab-kit/cmd/fab-kit/main.go`) to `"Update fab-kit itself"`, and propagate `*exec.ExitError` exit codes verbatim from `execute()` without printing a duplicate `ERROR:` wrapper line.

- **GIVEN** `shll update fab-kit` exits with status `2`
- **WHEN** `fab-kit update` delegates to `shll`
- **THEN** `fab-kit update` exits with status `2` without printing an extra `ERROR: exit status 2` wrapper

- **GIVEN** a user or older `shll` runs `fab-kit update --help`
- **WHEN** help text is printed
- **THEN** `--skip-brew-update` appears in the output and `TestRegisteredCommandsMatchLifecycleTable` passes

### Distribution: Release Checksums

#### R5: Publish `checksums.txt` and `SHA256SUMS` Covering All Platform Archives
`.github/workflows/release.yml` MUST generate `dist/checksums.txt` via `(cd dist && LC_ALL=C sha256sum *.tar.gz > checksums.txt)` covering all 8 platform archives (`brew-*.tar.gz` and `kit-*.tar.gz`), copy it to `dist/SHA256SUMS` for backward compatibility with existing `fab-kit` `Download`, and attach both `dist/checksums.txt` and `dist/SHA256SUMS` in `gh release create`.

- **GIVEN** `just package-kit` and `just package-brew` have produced the 8 `dist/*.tar.gz` archives
- **WHEN** the release workflow's checksum and release steps execute
- **THEN** both `checksums.txt` and `SHA256SUMS` are uploaded to the GitHub Release containing SHA-256 digests for all 4 `brew-*.tar.gz` and all 4 `kit-*.tar.gz` archives

### Documentation: CLI Reference

#### R6: Update Canonical CLI Reference Partial
`src/kit/skills/_cli-fab-lifecycle.md` (§ Workspace Command Exit Semantics, `fab update [--skip-brew-update]` row) MUST be updated to reflect `shll update fab-kit` delegation, `/Cellar/` Homebrew fallback when `shll` is absent, broken-`shll` non-zero error, unmanaged exit-`0` degradation, and `--skip-brew-update` compatibility no-op semantics, without editing deployed `.agents/skills/` or `.claude/skills/` copies directly.

- **GIVEN** `fab-kit update` behavior changed in the Go binary
- **WHEN** `_cli-fab-lifecycle.md` is consulted
- **THEN** the `fab update [--skip-brew-update]` contract accurately describes delegation, fallback, degradation, and exit codes

### Non-Goals

- Adding a standalone GitHub Release downloader or `--post-swap` hook to `fab-kit` — `shll` owns downloads and `fab-kit` has no daemon/post-swap side effects.
- Removing `SHA256SUMS` or changing `src/go/fab-kit/internal/download.go`'s `SHA256SUMS` fetch URL — existing installed `fab-kit` binaries depend on `SHA256SUMS`.
- Touching any sibling repo (`gig`, `wt`, `idea`, `tu`, `hop`, `hexokit`, `shll`) — this change implements Step U1 (`fab-kit`) only.

### Design Decisions

#### Publish identical `checksums.txt` and `SHA256SUMS` covering `*.tar.gz`
**Decision**: Generate `dist/checksums.txt` with `LC_ALL=C sha256sum *.tar.gz > checksums.txt` (covering all 4 `brew-*.tar.gz` and all 4 `kit-*.tar.gz` archives) and copy it to `dist/SHA256SUMS`, uploading both assets to each GitHub Release.
**Why**: `shll standards update` requires `checksums.txt` covering `*.tar.gz` for `shll`'s fail-closed direct-download fallback, while already-installed `fab-kit` binaries fetch `SHA256SUMS` verbatim in `internal/download.go` (whose `parseChecksums` map lookup ignores unrelated `brew-*` lines).
**Rejected**: Renaming `SHA256SUMS` to `checksums.txt` (breaks older `fab-kit` binaries' `Download` with a 404 warning); maintaining two divergent sums files (unnecessary duplication).
*Introduced by*: 261216-nlww-shll-update-delegate-and-checksums

#### Propagate `shll` exit code verbatim and fail loudly when `shll`-managed binary lacks `shll` on `PATH`
**Decision**: Return `exec.CommandContext`'s error directly from `internal.Update` and teach `cmd/fab-kit`'s `execute()` to return `exitErr.ExitCode()` for `*exec.ExitError` without an extra `ERROR:` prefix; when `isShllInstalled()` is true and `lookPathShll()` fails, return a genuine non-zero error instead of `ErrNotBrewInstalled`.
**Why**: Conforms to Plan Step U1 ("streaming stdio cleanly and returning its exit code") and `shll standards update` (exit non-zero on genuine operational failure, degrade to exit 0 only on unmanaged/dev binaries).
**Rejected**: Flattening all delegated failures to exit `1` with `ERROR: exit status N` noise; treating a `shll`-managed binary with missing `shll` as a dev build (hides a broken `PATH`).
*Introduced by*: 261216-nlww-shll-update-delegate-and-checksums

## Tasks

### Phase 1: Core Implementation

- [x] T001 Implement `isShllPath`, `isShllInstalled`, `lookPathShll`, and the `shll update fab-kit` delegation + `/Cellar/` Homebrew fallback + unmanaged degradation matrix in `src/go/fab-kit/internal/update.go`, with comprehensive unit tests in `src/go/fab-kit/internal/update_test.go` <!-- R1, R2, R3 -->
- [x] T002 Update `LifecycleCommands` Short in `src/go/fab-kit/internal/lifecycle.go`, update `updateCmd` and `*exec.ExitError` exit-code propagation in `src/go/fab-kit/cmd/fab-kit/main.go`, update `versionGuard` guidance and seams in `src/go/fab-kit/internal/sync.go` and `src/go/fab-kit/internal/sync_test.go`, and add CLI exit/help tests in `src/go/fab-kit/cmd/fab-kit/main_test.go` <!-- R2, R3, R4 -->

### Phase 2: Release Packaging & CLI Reference

- [x] T003 [P] Update `.github/workflows/release.yml` to generate `dist/checksums.txt` (`LC_ALL=C sha256sum *.tar.gz > checksums.txt`) and `dist/SHA256SUMS` covering all `brew-*.tar.gz` and `kit-*.tar.gz` archives and attach both to `gh release create` <!-- R5 -->
- [x] T004 [P] Update `src/kit/skills/_cli-fab-lifecycle.md` (§ Workspace Command Exit Semantics `fab update [--skip-brew-update]` row) to document `shll` delegation, `/Cellar/` Homebrew fallback, missing-`shll` error, unmanaged exit-`0` degradation, and `--skip-brew-update` no-op semantics <!-- R6 -->

### Phase 3: Verification & Demo Input

- [x] T005 Add `docs/demos/update-shll-delegate.demo` exercising `fab update --help` and unmanaged `fab-kit update` for Before/After PR evidence and run `just test` across both Go modules <!-- R1, R2, R3, R4, R6 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `internal.Update` delegates to `shll update fab-kit` with inherited stdio (and without passing `--skip-brew-update`) whenever `shll` is on `PATH` and the binary is shll-managed (`shll/libexec` or `shll/bin`) or Homebrew-installed (`/Cellar/`)
- [x] A-002 R2: When `shll` is absent from `PATH`, `/Cellar/` installs execute the existing unbounded Homebrew fallback honoring `skipBrewUpdate`, while shll-managed installs return a non-zero operational error naming `shll` and `PATH`
- [x] A-003 R3: Unmanaged/dev binaries print manual-update guidance naming `shll` and Homebrew, return `ErrNotBrewInstalled` from `internal.Update` (blocking `versionGuard`), and exit `0` from `fab-kit update`
- [x] A-004 R4: `LifecycleCommands` and `updateCmd` share `Short: "Update fab-kit itself"`, `--skip-brew-update` stays accepted and present in `update --help`, and `execute()` propagates `*exec.ExitError` exit codes verbatim without duplicate `ERROR:` noise
- [x] A-005 R5: `.github/workflows/release.yml` generates `dist/checksums.txt` (`LC_ALL=C sha256sum *.tar.gz > checksums.txt`) and `dist/SHA256SUMS` covering both `brew-*.tar.gz` and `kit-*.tar.gz` and uploads both in `gh release create`
- [x] A-006 R6: `src/kit/skills/_cli-fab-lifecycle.md` accurately documents the updated `fab update [--skip-brew-update]` contract

### Behavioral Correctness

- [x] A-007 R1: A Homebrew-installed binary with `shll` on `PATH` delegates to `shll update fab-kit` instead of calling `brew`, enabling migration off Homebrew
- [x] A-008 R3: An unmanaged/dev binary never delegates to `shll update fab-kit` even when `shll` is on `PATH`

### Scenario Coverage

- [x] A-009 R1: Unit tests exercise `isShllPath` across `shll/libexec`, `shll/bin`, `/Cellar/`, and dev paths, plus `shll` delegation for both shll-managed and brew-managed installs
- [x] A-010 R2: Unit tests exercise `/Cellar/` Homebrew fallback (`skipBrewUpdate` true/false and already-up-to-date) and shll-managed missing-`shll` operational error
- [x] A-011 R4: Unit tests verify `shll` non-zero exit code propagation (e.g., exit `2`), `update --help` containing `--skip-brew-update`, and `TestRegisteredCommandsMatchLifecycleTable`

### Edge Cases & Error Handling

- [x] A-012 R3: `versionGuard` unit tests (`sync_test.go`) isolate `isShllInstalled` and `lookPathShll` so host `shll` presence never leaks into tests, and confirm unmanaged too-old binaries fail with updated guidance

### Code Quality

- [x] A-013 Pattern consistency: New package-var seams (`isShllInstalled`, `lookPathShll`) follow the existing `isBrewInstalled` / `installedBinaryVersion` pattern in `src/go/fab-kit/internal/update.go`
- [x] A-014 No unnecessary duplication: Existing Homebrew fallback logic and `ErrNotBrewInstalled` / `versionGuard` contracts are reused rather than duplicated
- [x] A-015 Canonical source only: Only `src/kit/skills/_cli-fab-lifecycle.md` is edited (no edits to deployed `.agents/skills/` or `.claude/skills/` copies)
- [x] A-016 Test integrity & passing suite: `just test` passes across both Go modules (`src/go/fab` and `src/go/fab-kit`) with no implementation hacks to accommodate fixtures

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `isShllPath(rawExe, resolvedExe)` checking slash-normalized paths for `"/shll/libexec/"` or `"/shll/bin/"` | Covers both symlinked `shll/bin/fab-kit` and resolved `shll/libexec/fab-kit/<ver>/fab-kit` targets across default XDG and custom `SHLL_HOME` paths | S:90 R:95 A:95 D:95 |
| 2 | Certain | Keep `ErrNotBrewInstalled` as the exported sentinel name (updating its error message to `"fab-kit was not installed via shll or Homebrew"`) | Preserves source compatibility across `internal`, `cmd/fab-kit`, and `sync_test.go` while accurately reflecting both managed channels | S:85 R:95 A:95 D:90 |
| 3 | Confident | Copy `dist/checksums.txt` to `dist/SHA256SUMS` in `.github/workflows/release.yml` so both files contain identical digests for all 8 `*.tar.gz` archives | Satisfies `shll standards update` (`checksums.txt` for `brew-*.tar.gz`) and existing `fab-kit` `Download` (`SHA256SUMS` for `kit-*.tar.gz`) with zero divergence | S:90 R:90 A:95 D:90 |

3 assumptions (2 certain, 1 confident, 0 tentative).
