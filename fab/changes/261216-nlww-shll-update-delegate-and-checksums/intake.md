# Intake: Delegate `fab-kit update` to `shll` and Publish `checksums.txt`

**Change**: 261216-nlww-shll-update-delegate-and-checksums
**Created**: 2026-12-16

## Origin

> Execute step U1 (Flip fab-kit update to delegate up to shll update fab-kit keeping /Cellar/ brew fallback when shll absent + include brew-*.tar.gz in release checksums.txt) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-fast-host-link-and-direct-install.md. Read the whole plan first (Decisions and Rules bind you), then implement only the U1 Brief.

Initiated as a one-shot execution of Step **U1** from the cross-repo plan `/home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-fast-host-link-and-direct-install.md` (Wave 4, after `RS1` shipped `shll` Option 2 direct GitHub Release installs in `shll v0.3.10`). Bound by the plan's **Decisions Already Taken** (Option 2 direct installs in `shll`, flipped `<tool> update` → `shll update <tool>` delegation, `/Cellar/` Homebrew fallback only when `shll` is absent) and the live toolkit standard `shll standards update`.

## Why

1. **Standalone `fab update` / `fab-kit update` and `versionGuard` break on direct `shll` installs.**
   With `shll` Option 2 (`v0.3.10`), toolkit binaries install directly from GitHub Releases into `${XDG_DATA_HOME:-$HOME/.local/share}/shll/` (`libexec/fab-kit/<version>/` + `bin/fab-kit`, `bin/fab`) with zero Homebrew dependency. Today `src/go/fab-kit/internal/update.go` only recognizes `/Cellar/` Homebrew installs (`isBrewInstalled`) and rejects every other binary with `ErrNotBrewInstalled`. On direct `shll` installs, `fab update` refuses to upgrade and `fab sync`'s `versionGuard` auto-update fails instead of upgrading and re-execing. On legacy Homebrew installs where `shll` is already present, `fab update` keeps upgrading via Homebrew instead of letting `shll update fab-kit` migrate the tool to direct installs.
2. **Release checksums omit `brew-*.tar.gz` and `checksums.txt`.**
   `.github/workflows/release.yml` currently generates `SHA256SUMS` over `kit-*.tar.gz` only and publishes no `checksums.txt`. `shll`'s roster downloads `brew-{os}-{arch}.tar.gz` for `fab-kit` and verifies digests fail-closed (GitHub Release API `digest` first, falling back to `checksums.txt` / `SHA256SUMS` whenever the GitHub API is rate-limited via `hexokit.com/versions.json`). Without `checksums.txt` covering `brew-*.tar.gz`, `shll`'s fallback path fails closed on `fab-kit`.
3. **Why delegate up to `shll update fab-kit` instead of adding a downloader to `fab-kit`?**
   Conforms to `shll standards update` (toolkit principle №7: compose, don't reinvent): `shll` owns the single GitHub Release download, SHA256 verification, atomic `rename(2)` swap, and legacy Homebrew tap cleanup engine across all seven CLI roster tools. Keeping the `/Cellar/` Homebrew fallback only when `shll` is absent preserves standalone Homebrew-only hosts without duplicating installer logic.

## What Changes

### 1. Flip `fab-kit update` to Delegate Up to `shll update fab-kit` (`src/go/fab-kit/internal/update.go`)

Add install-channel classification and `shll` delegation while preserving existing test-seam conventions:

- **Path classifiers and seams**:
  - Keep `isBrewInstalled` (package-level `var` seam resolving `os.Executable()` symlinks and checking for `"/Cellar/"`).
  - Add `isShllInstalled` (package-level `var` seam checking whether the binary is managed by `shll`) backed by a pure testable helper `isShllPath(rawExe, resolvedExe string) bool`: returns `true` when `filepath.ToSlash` of either `rawExe` or `resolvedExe` contains `"/shll/libexec/"` or `"/shll/bin/"`. Checking both raw and symlink-resolved paths handles `shll/bin/fab-kit` symlinks, `shll/libexec/fab-kit/<ver>/fab-kit` targets, and custom `SHLL_HOME` roots ending in `/shll`.
  - Add `lookPathShll` (package-level `var` seam defaulting to `func() (string, error) { return exec.LookPath("shll") }`) so unit tests never depend on whether `shll` happens to be installed on the developer/CI machine.
- **Dispatch matrix in `Update(currentVersion string, skipBrewUpdate bool) error`** (delegating to `UpdateContext(context.Background(), currentVersion, skipBrewUpdate)` or directly using `exec.CommandContext(context.Background(), ...)`):
  1. **`shll` on `PATH` AND (`isShllInstalled()` || `isBrewInstalled()`)**:
     - Run `exec.CommandContext(ctx, shllPath, "update", "fab-kit")` with `cmd.Stdin = os.Stdin`, `cmd.Stdout = os.Stdout`, `cmd.Stderr = os.Stderr` (prompt-free per `shll standards update`, streaming stdio cleanly).
     - Do **not** pass `--skip-brew-update` to `shll update fab-kit` (`shll update` does not accept `--skip-brew-update`; it is a compatibility no-op on the delegation path).
     - Return `cmd.Run()` directly (preserving `*exec.ExitError` so the CLI layer can propagate `shll`'s exact exit code).
  2. **`shll` NOT on `PATH` AND `isShllInstalled()`**:
     - Return a genuine operational error (non-zero exit, NOT the unmanaged sentinel): e.g. `fmt.Errorf("fab-kit v%s is managed by shll, but shll was not found on PATH — add ~/.local/share/shll/bin to PATH or reinstall shll", currentVersion)`. Do not fall through to Homebrew or exit `0`.
  3. **`shll` NOT on `PATH` AND `isBrewInstalled()`**:
     - Keep the existing Homebrew fallback verbatim: print `Current version: v%s`, run `brew update --quiet` unless `skipBrewUpdate`, query `brewLatestVersion()` (`brew info --json=v2 fab-kit`), return `nil` on `latest == currentVersion` (`Already up to date (v%s).`), otherwise run unbounded `brew upgrade fab-kit` with inherited stdout/stderr (no timeout wrapper, no `SIGKILL` path).
  4. **Neither `isShllInstalled()` nor `isBrewInstalled()` (dev build / hand-placed binary — regardless of `shll` on `PATH`)**:
     - Print clear degradation guidance:
       ```text
       fab-kit v<currentVersion> was not installed via shll or Homebrew.
       Upgrade it however you installed it, or install the toolkit via https://hexokit.com/install
       ```
     - Return `ErrNotBrewInstalled` (keep the exported sentinel name — optionally add `ErrNotManagedInstall = ErrNotBrewInstalled` or update its doc comment/message to `"fab-kit was not installed via shll or Homebrew"` — so `versionGuard` and existing callers continue to match with `errors.Is`).
- **Keep `installedBinaryVersion` unchanged**: `exec.LookPath("fab-kit")` → `fab-kit --version` works identically after `shll update fab-kit` atomically swaps `shll/libexec/fab-kit/current` and after `brew upgrade`.

### 2. CLI Surface, Exit Code Propagation & `LifecycleCommands` (`src/go/fab-kit/cmd/fab-kit/main.go`, `src/go/fab-kit/internal/lifecycle.go`)

- **Command Short description**: update `"Update fab-kit itself via Homebrew"` → `"Update fab-kit itself"` in **both** `src/go/fab-kit/internal/lifecycle.go` (`LifecycleCommands`) and `src/go/fab-kit/cmd/fab-kit/main.go` (`updateCmd()`) so `TestRegisteredCommandsMatchLifecycleTable` remains green.
- **Compatibility flag `--skip-brew-update`**: keep registered on `updateCmd()` and visible in `fab-kit update --help` (pinned by `TestUpdateHelpMentionsSkipBrewUpdate`). Update its flag description to explain it is a no-op when delegating to `shll` and skips `brew update` only on the Homebrew fallback path.
- **Degrade exit `0` at command layer only**: keep mapping `errors.Is(err, internal.ErrNotBrewInstalled)` → `nil` in `updateCmd()`'s `RunE` so dev/unmanaged installs exit `0` per `shll standards update`, while `internal.Update` keeps returning the sentinel for `versionGuard`.
- **Propagate `shll` exit code verbatim**: in `execute()` (`src/go/fab-kit/cmd/fab-kit/main.go`), check `var exitErr *exec.ExitError; if errors.As(err, &exitErr)` and return `exitErr.ExitCode()` (without printing a duplicate `ERROR: exit status N` line, since `shll` already wrote its diagnostics to inherited stderr). Non-`ExitError` errors continue printing `ERROR: %s\n` and returning `1`.

### 3. `versionGuard` Guidance Messages (`src/go/fab-kit/internal/sync.go`)

- `versionGuard` already delegates to `Update(systemVersion, false)` and verifies post-state via `installedBinaryVersion()` + `reexecFabKit`, which works identically for `shll` and Homebrew installs.
- Update `manualHint` and the post-update still-older error message in `src/go/fab-kit/internal/sync.go` so they reference `shll update fab-kit` alongside `brew upgrade fab-kit` (preserving the word `"manually"` asserted by `TestVersionGuard_NotBrewInstalledFails`), and avoid assuming the lag is Homebrew-only.
- Update `overrideGuardSeams` in `src/go/fab-kit/internal/sync_test.go` to also stub `isShllInstalled` (false) and `lookPathShll` (not found) so tests are completely isolated from whether `shll` is installed on the host machine.

### 4. Release Checksums (`checksums.txt` + `SHA256SUMS`) in `.github/workflows/release.yml`

- Replace the `Generate SHA256SUMS` step (`(cd dist && sha256sum kit-*.tar.gz > SHA256SUMS)`) with:
  ```yaml
  # Checksums for all platform archives (brew-* verified by shll direct
  # installs; kit-* verified by the shim's Download before extraction).
  # Both checksums.txt (shll update standard) and SHA256SUMS (consumed by
  # fab-kit's Download) are published with identical digests.
  - name: Generate checksums
    run: |
      (cd dist && LC_ALL=C sha256sum *.tar.gz > checksums.txt)
      cp dist/checksums.txt dist/SHA256SUMS
  ```
- Attach `dist/checksums.txt` alongside `dist/SHA256SUMS` and all 8 platform `.tar.gz` archives (`kit-*.tar.gz` + `brew-*.tar.gz`) in the `gh release create` step.
- Existing `fab-kit` binaries' `Download` (`src/go/fab-kit/internal/download.go`) fetches `SHA256SUMS` and parses it via `parseChecksums` into a `map[filename]hex` lookup for `kit-{os}-{arch}.tar.gz`, so the additional `brew-*.tar.gz` entries are completely backward-compatible.

### 5. CLI Reference & Tests

- **CLI Reference (`src/kit/skills/_cli-fab-lifecycle.md`)**: per Constitution Additional Constraints, update the `fab update [--skip-brew-update]` row in `§ Workspace Command Exit Semantics` to document `shll update fab-kit` delegation (for `shll`- and Homebrew-managed installs when `shll` is on `PATH`), `/Cellar/` Homebrew fallback when `shll` is absent, non-zero error when `shll`-managed with `shll` missing from `PATH`, exit-`0` degradation on unmanaged/dev installs, and `--skip-brew-update` being a compatibility no-op under `shll`.
- **Tests (`src/go/fab-kit/internal/update_test.go`, `src/go/fab-kit/cmd/fab-kit/main_test.go`, `src/go/fab-kit/internal/sync_test.go`)**:
  - `shll` on `PATH` + `isShllInstalled=true` → invokes `shll update fab-kit` (no `brew`, no `--skip-brew-update` forwarded), streams stdout/stderr, returns `nil`.
  - `shll` on `PATH` + `isBrewInstalled=true` → invokes `shll update fab-kit` (migrates off Homebrew, never calls `brew`).
  - `shll` on `PATH` + `shll` exits with non-zero code (e.g., `2`) → returns `*exec.ExitError` with `ExitCode() == 2`, and `execute()` in `cmd/fab-kit` returns `2`.
  - `shll` absent + `isBrewInstalled=true` → runs Homebrew fallback (`skipBrewUpdate` gating, `already-up-to-date` exits `0` without `brew upgrade`).
  - `shll` absent + `isShllInstalled=true` → returns operational error (non-zero, NOT `ErrNotBrewInstalled`, never calls `brew`).
  - Unmanaged/dev binary (`isShllInstalled=false`, `isBrewInstalled=false`), both with and without `shll` on `PATH` → `internal.Update` returns `ErrNotBrewInstalled`; `fab-kit update` command degrades and exits `0`.
  - `isShllPath` unit tests covering `shll/libexec/...`, `shll/bin/...`, `/Cellar/...`, and local dev paths.
  - Existing `TestRegisteredCommandsMatchLifecycleTable`, `TestUpdateHelpMentionsSkipBrewUpdate`, `TestUpdateNotBrewInstalledExitsZero`, and `sync_test.go` `versionGuard` tests pass.
- **Verification**: `just test` (both Go modules) passes; observable CLI change (`fab update --help` / `fab-kit update`) captured with `just demo` Before/After transcript for PR evidence.

## Affected Memory

- `distribution/distribution`: (modify) Update `§ fab update Exit Semantics`, `§ CI Workflow (.github/workflows/release.yml)`, `§ Release Archive Contents`, `§ Toolkit Standards Conformance` (`update` row), and Design Decisions for `shll update fab-kit` delegation, `/Cellar/` Homebrew fallback when `shll` is absent, and `checksums.txt` + `SHA256SUMS` covering `brew-*.tar.gz` and `kit-*.tar.gz`.
- `distribution/kit-architecture`: (modify) Update `fab-kit` `update` subcommand description and `§ Post-State Version Guard` where Homebrew-only update assumptions are documented.

## Impact

- `src/go/fab-kit/internal/update.go` & `src/go/fab-kit/internal/update_test.go`
- `src/go/fab-kit/internal/lifecycle.go`
- `src/go/fab-kit/internal/sync.go` & `src/go/fab-kit/internal/sync_test.go`
- `src/go/fab-kit/cmd/fab-kit/main.go` & `src/go/fab-kit/cmd/fab-kit/main_test.go`
- `.github/workflows/release.yml`
- `src/kit/skills/_cli-fab-lifecycle.md`
- `docs/memory/distribution/distribution.md` & `docs/memory/distribution/kit-architecture.md`
- `docs/demos/` (optional demo command list for `just demo --before` PR evidence)

## Open Questions

None. Every behavioral detail is bound by Step U1 of `/home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-fast-host-link-and-direct-install.md` and `shll standards update`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Delegate `fab-kit update` to `shll update fab-kit` when `shll` is on `PATH` and the binary is shll-managed (`shll/libexec` or `shll/bin`) or Homebrew-installed (`/Cellar/`), keeping `/Cellar/` Homebrew fallback only when `shll` is absent, and degrading with exit `0` on dev/unmanaged binaries | Explicitly bound by Plan Step U1 and `shll standards update` § Invocation contract | S:95 R:90 A:95 D:95 |
| 2 | Certain | Retain `--skip-brew-update` flag as an accepted no-op when delegating to `shll` and honor it only on the `/Cellar/` Homebrew fallback path | Explicitly required by Plan Step U1 and `shll standards update` § Compatibility flag; `shll update --help` confirms `shll update` does not accept `--skip-brew-update` | S:95 R:95 A:95 D:95 |
| 3 | Certain | Publish both `checksums.txt` (`LC_ALL=C sha256sum *.tar.gz > checksums.txt`) and `SHA256SUMS` (identical copy covering all 8 `brew-*.tar.gz` and `kit-*.tar.gz` archives) in `.github/workflows/release.yml` | `shll standards update` mandates `checksums.txt` covering `*.tar.gz`; existing `fab-kit` binaries' `Download` fetches `SHA256SUMS` by exact filename and `parseChecksums` ignores extra entries | S:90 R:90 A:95 D:90 |
| 4 | Certain | Keep `internal.Update` returning the unmanaged-install sentinel (`ErrNotBrewInstalled`) while `updateCmd` maps it to exit `0` at the command layer | Preserves `versionGuard`'s contract (`docs/memory/distribution/kit-architecture.md` § Post-State Version Guard) while satisfying `shll standards update`'s exit-0 degradation for unmanaged installs | S:85 R:85 A:95 D:90 |
| 5 | Confident | Return a non-zero operational error (not the unmanaged sentinel) when the binary is shll-managed (`shll/libexec` or `shll/bin`) and `shll` is missing from `PATH` | A shll-managed install without `shll` on `PATH` is a broken environment/genuine failure per `shll standards update`, not a dev build; easy to adjust later if sibling lookup is desired | S:75 R:85 A:80 D:75 |
| 6 | Confident | Propagate `shll update fab-kit`'s `*exec.ExitError` exit code verbatim from `cmd/fab-kit/main.go`'s `execute()` without printing a duplicate `ERROR: exit status N` wrapper | Plan Step U1 specifies streaming stdio cleanly and returning `shll`'s exit code; `shll` already writes diagnostics to inherited stderr | S:75 R:85 A:80 D:75 |
| 7 | Certain | Update `LifecycleCommands` and `updateCmd` `Short` to `"Update fab-kit itself"` and broaden `versionGuard`'s manual hint to mention `shll update fab-kit` alongside `brew upgrade fab-kit` | Removes Homebrew-only wording now that `shll` is primary while keeping `TestRegisteredCommandsMatchLifecycleTable` and `TestVersionGuard_NotBrewInstalledFails` consistent | S:75 R:95 A:85 D:80 |

7 assumptions (5 certain, 2 confident, 0 tentative, 0 unresolved).
