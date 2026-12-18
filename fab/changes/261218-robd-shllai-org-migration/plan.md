# Plan: Migrate fab-kit to shllai GitHub Org and shll.ai/install

**Change**: 261218-robd-shllai-org-migration
**Intake**: `intake.md`

## Requirements

### Distribution: Release Downloads & Standalone Installer

#### R1: Release Downloader Targets `shllai/fab-kit`
`src/go/fab-kit/internal/download.go` MUST set `const githubRepo = "shllai/fab-kit"` so release metadata (`LatestVersion`), checksum fetches (`fetchChecksums`), and kit archive downloads (`Download`) query `shllai/fab-kit` directly without relying on GitHub 301 transfer redirects. Unit tests MUST assert `githubRepo == "shllai/fab-kit"` and pass against the updated paths.

- **GIVEN** `fab-kit` queries GitHub for the latest release or downloads a release archive and `SHA256SUMS`
- **WHEN** `LatestVersion()`, `fetchChecksums()`, or `Download()` builds its request URL
- **THEN** the URL targets `shllai/fab-kit` (not `sahil87/fab-kit`)
- **AND** `go test ./internal/...` in `src/go/fab-kit` passes including an explicit `githubRepo` regression test

#### R2: Standalone Installer Resolves Latest Release Reliably on `shllai/fab-kit`
`scripts/install.sh` MUST set `REPO="shllai/fab-kit"`, update its header usage URL to `https://raw.githubusercontent.com/shllai/fab-kit/main/scripts/install.sh`, and resolve `latest_tag` using `curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest"` piped to POSIX-portable `sed` (replacing broken `%{redirect_url}` and GNU-only `grep -oP`).

- **GIVEN** a user runs `scripts/install.sh` on Linux or macOS
- **WHEN** the script queries `https://github.com/shllai/fab-kit/releases/latest`
- **THEN** `curl` follows redirects to `.../releases/tag/vX.Y.Z` and prints `%{url_effective}`
- **AND** POSIX `sed` extracts `X.Y.Z` cleanly without GNU `grep -P`, and `bash -n scripts/install.sh` exits 0

### Distribution: Update Guidance & Companion CLI Hints

#### R3: `fab update` Unmanaged Guidance Uses `https://shll.ai/install`
`src/go/fab-kit/internal/update.go` MUST print `https://shll.ai/install` (never `https://hexokit.com/install`) when `Update()` runs on a binary managed by neither `shll` nor Homebrew, while preserving legacy Homebrew detection (`isBrewInstalled`, `brewFormula`) and fallback (`updateViaBrew`) unchanged. Unit tests MUST assert the unmanaged stdout contains `https://shll.ai/install` and excludes `hexokit.com/install`.

- **GIVEN** `fab-kit` was not installed via `shll` or Homebrew (`isShllInstalled() == false` and `isBrewInstalled() == false`)
- **WHEN** `Update(currentVersion, skipBrewUpdate)` executes
- **THEN** it prints `Upgrade it however you installed it, or install the toolkit via https://shll.ai/install` and returns `ErrNotBrewInstalled`
- **AND** Homebrew-managed and `shll`-managed update paths remain unchanged

#### R4: Missing-`wt` Batch Hints Direct Users to `shll install wt` and `https://shll.ai/install`
`src/go/fab/cmd/fab/batch_new.go`, `src/go/fab/cmd/fab/batch_switch.go`, their unit tests, and the canonical kit reference `src/kit/skills/_cli-external.md` MUST replace `brew install sahil87/tap/wt` with `shll install wt (see https://shll.ai/install)`.

- **GIVEN** `wt` is not on `PATH` inside a tmux session
- **WHEN** a user runs `fab batch new` or `fab batch switch`
- **THEN** the command exits non-zero with `wt is required for 'fab batch new' — install it via: shll install wt (see https://shll.ai/install)` (respectively `'fab batch switch'`)
- **AND** `src/kit/skills/_cli-external.md` documents the exact updated diagnostic (with no direct edits under `.agents/skills/` or `.claude/skills/`)

### Documentation: Org Migration & Synced References

#### R5: Docs, Synced References, and Constitution Reflect `shllai/*` and Drop Stale Homebrew Prose
`README.md`, `docs/site/{install,workflows,fkf,skill}.md`, synced copies `src/kit/reference/fkf.md` and `src/go/fab/cmd/fab/skill.md`, `scripts/sync-skill.sh` comment, and `fab/project/constitution.md` (`### Toolkit Standards`) MUST replace active `sahil87/{fab-kit,wt,idea,shll}` links with `shllai/{fab-kit,wt,idea,shll-cli}` and drop stale Homebrew toolkit install/upgrade prose (`via Homebrew` / `brew upgrade fab-kit`), keeping third-party utility `brew install` instructions intact and synced files byte-identical to their sources.

- **GIVEN** the updated `README.md`, `docs/site/*.md`, synced kit/embed copies, and `fab/project/constitution.md`
- **WHEN** `just test` runs (including `fkf_sync_test.go` and `skill_test.go`) and a repo-wide grep inspects active source/docs
- **THEN** both Go modules' test suites pass with zero drift between `docs/site/{fkf,skill}.md` and their synced copies
- **AND** no unintended `sahil87` or `hexokit.com/install` references remain in active source, scripts, kit files, README, `docs/site/`, or constitution

### Non-Goals

- Go module paths (`src/go/fab/go.mod`, `src/go/fab-kit/go.mod`, `go.sum`) and `github.com/sahil87/shll/src/telemetry v0.2.1` imports — deferred to a coordinated cross-repo lockstep release per Plan Decisions.
- Legacy Homebrew detection/fallback (`brewFormula`, `isBrewInstalled`, `updateViaBrew`) — kept intact for legacy Cellar installs.
- Historical records (`docs/findings/*`, `docs/wiki/*`, `src/kit/migrations/2.29.0-to-2.30.0.md`, `fab/backlog.md`, `fab/plans/*`, `docs/memory/distribution/log*.md`) — preserved as historical snapshots.

## Tasks

### Phase 1: Core Implementation

- [x] T001 [P] Update `githubRepo` to `"shllai/fab-kit"` in `src/go/fab-kit/internal/download.go` and add an explicit `githubRepo` regression test in `src/go/fab-kit/internal/download_test.go` <!-- R1 -->
- [x] T002 [P] Update `REPO`, header URL, and `%{url_effective}` + POSIX `sed` latest-tag resolution in `scripts/install.sh`, and verify syntax and live tag resolution <!-- R2 -->
- [x] T003 [P] Update unmanaged install guidance URL to `https://shll.ai/install` in `src/go/fab-kit/internal/update.go` (preserving legacy Homebrew fallback) and add stdout assertion in `src/go/fab-kit/internal/update_test.go` <!-- R3 -->
- [x] T004 [P] Update missing-`wt` batch error hints and comments in `src/go/fab/cmd/fab/batch_new.go`, `src/go/fab/cmd/fab/batch_switch.go`, tests in `src/go/fab/cmd/fab/batch_new_test.go` and `src/go/fab/cmd/fab/batch_switch_test.go`, and canonical skill helper `src/kit/skills/_cli-external.md` <!-- R4 -->

### Phase 2: Docs, Sync & Verification

- [x] T005 Update `README.md`, `docs/site/{install,workflows,fkf,skill}.md`, `scripts/sync-skill.sh`, and `fab/project/constitution.md`, run `scripts/sync-fkf.sh` and `scripts/sync-skill.sh` to refresh `src/kit/reference/fkf.md` and `src/go/fab/cmd/fab/skill.md`, then run `just test` and verify no stale references remain <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `src/go/fab-kit/internal/download.go` sets `const githubRepo = "shllai/fab-kit"` and `download_test.go` explicitly tests it
- [x] A-002 R2: `scripts/install.sh` uses `REPO="shllai/fab-kit"`, updated usage URL, and `%{url_effective}` + POSIX `sed` tag extraction that resolves live against `shllai/fab-kit`
- [x] A-003 R3: `src/go/fab-kit/internal/update.go` prints `https://shll.ai/install` on unmanaged installs while leaving legacy Homebrew fallback (`brewFormula`, `isBrewInstalled`, `updateViaBrew`) intact, verified by `update_test.go`
- [x] A-004 R4: `batch_new.go`, `batch_switch.go`, `batch_new_test.go`, `batch_switch_test.go`, and `src/kit/skills/_cli-external.md` all use `install it via: shll install wt (see https://shll.ai/install)`
- [x] A-005 R5: `README.md`, `docs/site/{install,workflows,fkf,skill}.md`, `src/kit/reference/fkf.md`, `src/go/fab/cmd/fab/skill.md`, `scripts/sync-skill.sh`, and `fab/project/constitution.md` point to `shllai/*` (`shllai/shll-cli` for `shll`) and drop stale Homebrew toolkit install/upgrade prose

### Behavioral Correctness

- [x] A-006 R1: Go module paths (`src/go/{fab,fab-kit}/go.mod`, `go.sum`) and `github.com/sahil87/shll/src/telemetry` imports remain completely unchanged
- [x] A-007 R5: `src/kit/reference/fkf.md` and `src/go/fab/cmd/fab/skill.md` are byte-identical to `docs/site/fkf.md` and `docs/site/skill.md` (`fkf_sync_test.go` and `skill_test.go` pass)

### Scenario Coverage

- [x] A-008 R1: `just test` passes cleanly across both `src/go/fab` and `src/go/fab-kit` modules
- [x] A-009 R2: `bash -n scripts/install.sh` passes and the `curl ... %{url_effective} | sed ...` pipeline returns a valid semver against `https://github.com/shllai/fab-kit/releases/latest`

### Edge Cases & Error Handling

- [x] A-010 R3: Unmanaged `Update()` returns `ErrNotBrewInstalled` and stdout contains `https://shll.ai/install` without `hexokit.com/install`
- [x] A-011 R4: Both `fab batch new` and `fab batch switch` fail upfront with the exact updated `wt` hint when `wt` is absent from `PATH`

### Code Quality

- [x] A-012 Pattern consistency: Edits follow surrounding Go, Bash, and Markdown conventions with no unnecessary duplication
- [x] A-013 Canonical sources only: No direct edits were made under `.agents/skills/` or `.claude/skills/`; kit edits live in `src/kit/`
- [x] A-014 Deployed-content citation rule: `src/kit/**` edits introduce no fab-kit-only doc path citations (Constitution V)

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None — this change migrates repository/install URLs and updates existing diagnostics without making existing code redundant.

## Deferred Findings

- should-fix — `src/go/fab-kit/internal/update_test.go:288-302` — `reuse-existing-utility`: `TestUpdate_NotBrewInstalledReturnsSentinel` open-codes 15 lines of `os.Pipe()` stdout capture (without `defer` restoring `os.Stdout`) instead of reusing the package-local `captureStdout(t, fn)` helper in `src/go/fab-kit/internal/upgrade_test.go:88`.
- scope — `docs/specs/companions.md:3-30, docs/specs/architecture.md:434-452` — `README.md` links to `docs/specs/companions.md`, which (along with `docs/specs/architecture.md`) still cites `sahil87/wt`, `sahil87/idea`, `sahil87/tap/*`, and the old `brew install sahil87/tap/wt` diagnostic; consider updating in a follow-up.
- scope — `src/go/fab-kit/cmd/fab-kit/doctor.go:111, src/go/fab-kit/internal/init.go:185, src/go/fab/internal/pane/gate_rk.go:62-64` — Other active CLI hints still recommend `brew install fab-kit`, `brew upgrade fab-kit`, and `brew install`/`brew upgrade hexokit`; outside F1 scope, consider aligning with `shll` / `https://shll.ai/install` in a follow-up.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Execute in LIGHT lane (5 tasks ≤ 5) | Co-generated plan has 5 focused tasks covering the 5 areas in the F1 Brief | S:95 R:95 A:95 D:95 |
| 2 | Confident | Use `shll install wt (see https://shll.ai/install)` uniformly in `batch_new.go`, `batch_switch.go`, `_cli-external.md`, and `docs/site/install.md` | Directly carries forward intake assumption #3; single-line diagnostic matches existing style and guides both existing `shll` users and new users | S:80 R:90 A:85 D:75 |

2 assumptions (1 certain, 1 confident, 0 tentative).
