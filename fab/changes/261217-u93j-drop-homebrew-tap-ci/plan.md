# Plan: Drop Homebrew Tap CI & Formula Helpers

**Change**: 261217-u93j-drop-homebrew-tap-ci
**Intake**: `intake.md`

## Requirements

### Distribution: Release Workflow & Homebrew Formula Retirement

#### R1: Remove Homebrew formula generation and tap push from release CI
`.github/workflows/release.yml` MUST NOT contain the `Generate Homebrew formula` step, the `Update Homebrew tap` step, or any reference to `HOMEBREW_TAP_TOKEN`. The workflow MUST preserve `Build all targets` (`just build-all '-X main.telemetryRelease=true'`), `Package brew archives` (`just package-brew`), `Generate checksums` (`dist/checksums.txt` and `dist/SHA256SUMS`), and `Create GitHub Release` (uploading all 4 `kit-*.tar.gz`, `checksums.txt`, `SHA256SUMS`, and all 4 `brew-*.tar.gz`) as the final step of `jobs.release`.

- **GIVEN** a `v*` tag push or `workflow_dispatch` release run
- **WHEN** `.github/workflows/release.yml` executes
- **THEN** the workflow runs `just test`, builds all targets with the telemetry release stamp, packages `kit-*` and `brew-*` archives, generates `checksums.txt` and `SHA256SUMS`, generates release notes, and creates the GitHub Release without generating a Homebrew formula or pushing to `sahil87/homebrew-tap`

#### R2: Delete Homebrew formula template
`.github/formula-template.rb` MUST be removed from the repository.

- **GIVEN** the repository working tree
- **WHEN** checking `.github/`
- **THEN** `.github/formula-template.rb` does not exist

#### R3: Remove `brew-formula` build recipe and helper script
`justfile` MUST NOT define the `brew-formula` recipe and `scripts/just/brew-formula.sh` MUST be removed from the repository. `justfile` MUST preserve the `package-brew` recipe, the `dist` recipe's dependency on `package-brew`, and `scripts/just/package-brew.sh`.

- **GIVEN** a developer or CI runner inspecting `justfile` and `scripts/just/`
- **WHEN** checking release recipes and scripts
- **THEN** `brew-formula` and `scripts/just/brew-formula.sh` do not exist
- **AND** `package-brew`, `scripts/just/package-brew.sh`, and `dist` remain intact for `shll` direct installs

#### R4: Release test suite and reference hygiene pass
`just test` MUST exit 0 across both `src/go/fab` and `src/go/fab-kit` (including `TestOnlyTheReleaseWorkflowSetsTheReleaseStamp`), and no active repository file outside `docs/memory/`, historical `docs/specs/findings/`, and `fab/changes/` MAY reference `brew-formula`, `formula-template.rb`, or `HOMEBREW_TAP_TOKEN`.

- **GIVEN** the updated `.github/`, `scripts/`, and `justfile`
- **WHEN** running `just test` and grepping active repository files
- **THEN** all Go tests pass
- **AND** zero stale active references to `brew-formula`, `formula-template.rb`, or `HOMEBREW_TAP_TOKEN` remain

### Non-Goals

- Modifying Go runtime code in `src/go/` (including `internal/update.go`'s `/Cellar/` Homebrew fallback and `batch` install hints) — out of scope for T1.
- Removing `just package-brew`, `scripts/just/package-brew.sh`, or `dist/brew-*.tar.gz` release assets — `shll` direct installs download and verify these archives against `checksums.txt`.
- Deleting the unused `HOMEBREW_TAP_TOKEN` GitHub Actions secret — post-merge maintainer housekeeping after Wave 2 PRs merge.
- Editing `README.md`, `docs/site/install.md`, or historical `docs/specs/findings/binary-review-2026-06-12.md` — no active automatic tap-push references exist in `README.md` or `docs/site/install.md`, and findings docs are immutable historical records.

### Design Decisions

#### Retire Homebrew tap CI while preserving `brew-*` release archives
**Decision**: Remove `Generate Homebrew formula` and `Update Homebrew tap` from `.github/workflows/release.yml`, delete `.github/formula-template.rb` and `scripts/just/brew-formula.sh`, and remove the `brew-formula` recipe from `justfile`, while keeping `just package-brew` and `dist/brew-*.tar.gz` + `checksums.txt` release uploads intact.
**Why**: `shll v0.3.10+` installs and upgrades `fab-kit` directly from GitHub Releases using `brew-{os}-{arch}.tar.gz` and `checksums.txt`, and `sahil87/homebrew-tap` is frozen read-only at `shll 0.3.12` + `hexokit 3.44.0` as a migration bridge. Dropping tap pushes eliminates cross-repo CI fragility and `HOMEBREW_TAP_TOKEN` secret overhead across all 8 repos without breaking `shll` installs.
**Rejected**: Also removing `package-brew` / `brew-*.tar.gz` (would break `shll` direct installs and upgrades); keeping formula generation without tap push (dead CI step generating an unused `dist/fab-kit.rb`).
*Introduced by*: 261217-u93j-drop-homebrew-tap-ci

### Deprecated Requirements

#### Automated Homebrew formula generation and tap publishing
**Reason**: Superseded by direct GitHub Release installation via `shll` (`brew-{os}-{arch}.tar.gz` + `checksums.txt`); `sahil87/homebrew-tap` is frozen as a read-only migration bridge.
**Migration**: Users install and update via `shll` (`curl -fsSL https://shll.ai/install | sh` / `shll update fab-kit`), which downloads release archives and verifies `checksums.txt` directly from GitHub Releases.

## Tasks

### Phase 2: Core Implementation

- [x] T001 [P] Remove the `Generate Homebrew formula` and `Update Homebrew tap` steps from `.github/workflows/release.yml` while preserving `Build all targets` (`-X main.telemetryRelease=true`), `Package brew archives`, `Generate checksums`, and `Create GitHub Release` <!-- R1 -->
- [x] T002 [P] Delete `.github/formula-template.rb` <!-- R2 -->
- [x] T003 [P] Remove the `brew-formula` recipe from `justfile` and delete `scripts/just/brew-formula.sh` while preserving `package-brew` and `dist` <!-- R3 -->

### Phase 3: Integration & Edge Cases

- [x] T004 Run `just test` and verify no stale references to `brew-formula`, `formula-template.rb`, or `HOMEBREW_TAP_TOKEN` remain in active repository files <!-- R4 -->

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `.github/workflows/release.yml` ends at `Create GitHub Release` and preserves `Build all targets` (`'-X main.telemetryRelease=true'`), `Package brew archives`, `Generate checksums` (`checksums.txt` + `SHA256SUMS`), and all 10 release assets
- [ ] A-002 R2: `.github/formula-template.rb` does not exist in the repository
- [ ] A-003 R3: `justfile` omits `brew-formula`, `scripts/just/brew-formula.sh` does not exist, and `package-brew` / `scripts/just/package-brew.sh` / `dist` remain intact
- [ ] A-004 R4: `just test` exits 0 across both `src/go/fab` and `src/go/fab-kit`

### Removal Verification

- [ ] A-005 R1: `.github/workflows/release.yml` contains no `Generate Homebrew formula` step, no `Update Homebrew tap` step, and no `HOMEBREW_TAP_TOKEN` reference
- [ ] A-006 R4: No active repo file (outside `docs/memory/`, historical `docs/specs/findings/`, and `fab/changes/`) references `brew-formula`, `formula-template.rb`, or `HOMEBREW_TAP_TOKEN`

### Scenario Coverage

- [ ] A-007 R1: `TestOnlyTheReleaseWorkflowSetsTheReleaseStamp` passes against the updated `.github/`, `scripts/`, and `justfile`

### Code Quality

- [ ] A-008 Pattern consistency: Remaining `.github/workflows/release.yml` steps and `justfile` recipes preserve surrounding formatting, comments, and conventions
- [ ] A-009 No unnecessary duplication: No leftover dead recipe, script, or template fragments remain

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

0 assumptions.
