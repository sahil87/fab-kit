# Intake: Migrate fab-kit to shllai GitHub Org and shll.ai/install

**Change**: 261218-robd-shllai-org-migration
**Created**: 2026-12-18

## Origin

> Execute step F1 (Migrate download.go, fix scripts/install.sh, switch update.go & wt hints to shll.ai/install & update docs to shllai/*) of the plan at /home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md. Read the whole plan first (Decisions and Rules bind you), then implement only the F1 Brief.

One-shot invocation of `/fab-new` executing Step **F1** of the cross-repo `sahil87` → `shllai` GitHub organization migration plan (`/home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md`, written 2026-12-18). All architectural decisions and cross-repo guardrails are pre-decided in the plan's **Decisions Already Taken** and **Rules** sections and captured verbatim below.

## Why

All shll toolkit repositories were transferred from `github.com/sahil87/*` to `github.com/shllai/*` (with `sahil87/shll` renamed to `shllai/shll-cli`, `sahil87/hexokit-site` renamed to `shllai/hexokit-website`, and `sahil87/homebrew-tap` deprecated and frozen under `sahil87`).

In `fab-kit`, four concrete issues remain:

1. **Runtime release downloads rely on GitHub 301 transfer redirects**: `src/go/fab-kit/internal/download.go` still hardcodes `const githubRepo = "sahil87/fab-kit"` for both `LatestVersion()` (`api.github.com/repos/...`) and `Download()` / `fetchChecksums()` (`github.com/.../releases/download/...`).
2. **The standalone installer is unconditionally broken**: `scripts/install.sh` hardcodes `REPO="sahil87/fab-kit"` and uses `curl -fsSL -o /dev/null -w '%{redirect_url}'` to resolve the latest version. Because `-L` follows redirects to the final `200 OK`, `%{redirect_url}` prints an empty string and the script always fails with `ERROR: Could not resolve latest version from GitHub.` (and uses GNU-only `grep -oP`, which also fails on macOS).
3. **CLI hints and update guidance point at deprecated install paths**:
   - `src/go/fab-kit/internal/update.go:34` prints `https://hexokit.com/install` instead of the canonical `https://shll.ai/install`.
   - `src/go/fab/cmd/fab/batch_new.go:68`, `src/go/fab/cmd/fab/batch_switch.go:76`, `src/kit/skills/_cli-external.md:42`, and `docs/site/install.md:47` still direct users to `brew install sahil87/tap/wt` even though `sahil87/homebrew-tap` is deprecated and frozen.
4. **Docs, synced references, and project constitution still point at `sahil87/*` and outdated Homebrew install prose**: `README.md`, `docs/site/{install,workflows,fkf,skill}.md`, their synced copies (`src/kit/reference/fkf.md`, `src/go/fab/cmd/fab/skill.md`), and `fab/project/constitution.md` carry stale `sahil87/{fab-kit,wt,idea,shll}` URLs and "via Homebrew" / `brew upgrade fab-kit` prose.

## What Changes

### Binding Guardrails (from Plan Decisions & Rules)

- **Canonical install URL**: Always use **`https://shll.ai/install`** (never `https://hexokit.com/install`).
- **Go module paths are OUT OF SCOPE**: Do **NOT** touch `module` paths or `github.com/sahil87/shll/src/telemetry v0.2.1` imports in `src/go/fab/go.mod`, `src/go/fab/go.sum`, `src/go/fab-kit/go.mod`, `src/go/fab-kit/go.sum`, or any `.go` import statement (including `const telemetryModule = "github.com/sahil87/shll/src/telemetry"` in `src/go/fab-kit/cmd/fab/telemetry_test.go`).
- **Legacy Homebrew detection/fallback stays intact**: Do **NOT** remove or alter `brewFormula = "fab-kit"`, `isBrewInstalled` (`/Cellar/` detection), or `updateViaBrew` in `src/go/fab-kit/internal/update.go`.
- **Canonical kit sources only**: Edit `src/kit/` (`src/kit/skills/_cli-external.md`, `src/kit/reference/fkf.md` via `scripts/sync-fkf.sh`), never edit `.agents/skills/` or `.claude/skills/` directly.
- **Historical files stay untouched**: Do **NOT** rewrite historical records in `docs/findings/*`, `docs/wiki/*`, `src/kit/migrations/2.29.0-to-2.30.0.md`, `fab/backlog.md`, `fab/plans/*`, or `docs/memory/distribution/log*.md`.

---

### 1. Runtime Release Downloader (`src/go/fab-kit/internal/download.go` + tests)

- Change line 21 of `src/go/fab-kit/internal/download.go`:
  ```go
  const githubRepo = "shllai/fab-kit"
  ```
- In `src/go/fab-kit/internal/download_test.go`: existing tests build expected paths from `githubRepo`; add an explicit assertion verifying `githubRepo == "shllai/fab-kit"` (guarding against regressions and satisfying the project's "Go changes ship tests" rule).

### 2. Fix Standalone Installer (`scripts/install.sh`)

- Line 7 usage comment:
  ```bash
  #   curl -fsSL https://raw.githubusercontent.com/shllai/fab-kit/main/scripts/install.sh | bash
  ```
- Line 13:
  ```bash
  REPO="shllai/fab-kit"
  ```
- Line 31: replace the broken `%{redirect_url}` + GNU-only `grep -oP` pipeline with `%{url_effective}` + POSIX-portable `sed` (works on both macOS BSD `sed` and Linux GNU `sed`):
  ```bash
  latest_tag=$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" | sed -n 's|.*/releases/tag/v\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\).*|\1|p' || true)
  ```
- Verify the version resolution command live against `https://github.com/shllai/fab-kit/releases/latest` (confirming it extracts a valid `X.Y.Z` semver string) and verify syntax with `bash -n scripts/install.sh` (and `shellcheck` if installed).

### 3. Standardize `fab update` Unmanaged Guidance URL (`src/go/fab-kit/internal/update.go` + tests)

- Line 34 of `src/go/fab-kit/internal/update.go`:
  ```go
  fmt.Println("Upgrade it however you installed it, or install the toolkit via https://shll.ai/install")
  ```
- Keep `brewFormula = "fab-kit"`, `isBrewInstalled`, and `updateViaBrew` completely unchanged.
- In `src/go/fab-kit/internal/update_test.go`: extend `TestUpdate_NotBrewInstalledReturnsSentinel` (or add a dedicated test capturing stdout) to assert that the unmanaged output contains `https://shll.ai/install` and does not contain `https://hexokit.com/install`.

### 4. Replace Deprecated Homebrew `wt` Hints (`batch_new.go`, `batch_switch.go`, tests, `_cli-external.md`)

Use one uniform actionable hint everywhere:

- `src/go/fab/cmd/fab/batch_new.go:68`:
  ```go
  return fmt.Errorf("wt is required for 'fab batch new' — install it via: shll install wt (see https://shll.ai/install)")
  ```
  (Also update the comment directly above line 65 from "standalone formula (no longer a fab-kit Homebrew dependency)" to "standalone companion binary".)
- `src/go/fab/cmd/fab/batch_switch.go:76`:
  ```go
  return fmt.Errorf("wt is required for 'fab batch switch' — install it via: shll install wt (see https://shll.ai/install)")
  ```
  (Also update the comment directly above line 73 similarly.)
- Update exact-match error assertions in:
  - `src/go/fab/cmd/fab/batch_new_test.go:234` → `"wt is required for 'fab batch new' — install it via: shll install wt (see https://shll.ai/install)"`
  - `src/go/fab/cmd/fab/batch_switch_test.go:89` → `"wt is required for 'fab batch switch' — install it via: shll install wt (see https://shll.ai/install)"`
- Update canonical kit skill reference `src/kit/skills/_cli-external.md:42`:
  ```markdown
  The missing-`wt` diagnostic for batch launches includes `install it via: shll install wt (see https://shll.ai/install)`. See `_cli-fab.md` § fab batch for launch prerequisites and list paths.
  ```

### 5. Docs, Synced References, and Constitution

- **`README.md`**:
  - Line 5: update shields.io badges (`img.shields.io/github/.../shllai/fab-kit`) and links (`https://github.com/shllai/fab-kit/...`).
  - Line 21: replace `"Installs the entire shll toolkit via Homebrew, handling tap trust automatically."` with `"Installs the entire shll toolkit."` (dropping stale Homebrew prose; keep third-party `brew install yq jq gh direnv` and `brew install go just` untouched).
  - Lines 28, 205, 216, 507: update all `https://raw.githubusercontent.com/sahil87/fab-kit/main/...` image URLs to `https://raw.githubusercontent.com/shllai/fab-kit/main/...`.
  - Lines 7, 11, 107, 225, 278, 417, 478, 661, 665–672: update all `https://github.com/sahil87/fab-kit/...` links to `https://github.com/shllai/fab-kit/...`.
  - Lines 108, 658, 659: update `sahil87/wt` → `shllai/wt` and `sahil87/idea` → `shllai/idea` (both link text and URLs).
  - Line 682: update telemetry contract link `https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md` → `https://github.com/shllai/shll-cli/blob/main/src/telemetry/contract-v1.md`.
- **`docs/site/install.md`**:
  - Lines 7, 105, 113, 138: update `https://github.com/sahil87/fab-kit/...` → `https://github.com/shllai/fab-kit/...`.
  - Line 18: replace `"Installs fab-kit (plus the `shll` meta-CLI) via Homebrew, handling tap trust automatically."` with `"Installs fab-kit (plus the `shll` meta-CLI)."` (dropping stale Homebrew prose; keep third-party `brew install yq jq gh direnv` and `brew install go just` untouched).
  - Line 47: update quoted batch error hint to match `batch_new.go`:
    ``(`wt is required for 'fab batch new' — install it via: shll install wt (see https://shll.ai/install)`)``
  - Line 50: update `[sahil87/wt](https://github.com/sahil87/wt)` and `[sahil87/idea](https://github.com/sahil87/idea)` → `[shllai/wt](https://github.com/shllai/wt)` and `[shllai/idea](https://github.com/shllai/idea)`.
- **`docs/site/workflows.md`**:
  - Lines 30, 114, 119, 121: update `https://github.com/sahil87/fab-kit/...` → `https://github.com/shllai/fab-kit/...`.
- **`docs/site/fkf.md` + synced `src/kit/reference/fkf.md`**:
  - Lines 14, 19: update `https://github.com/sahil87/fab-kit` → `https://github.com/shllai/fab-kit`.
  - Run `scripts/sync-fkf.sh` to update `src/kit/reference/fkf.md` identically (guarded by `src/go/fab/cmd/fab/fkf_sync_test.go`).
- **`docs/site/skill.md` + synced `src/go/fab/cmd/fab/skill.md`**:
  - Line 129: replace ``After `brew upgrade fab-kit`, run `fab sync` (or `fab upgrade-repo`)`` with ``After upgrading fab-kit (`shll update fab-kit` or `fab update`), run `fab sync` (or `fab upgrade-repo`)``.
  - Run `scripts/sync-skill.sh` to update `src/go/fab/cmd/fab/skill.md` identically (guarded by `src/go/fab/cmd/fab/skill_test.go`).
  - Update `scripts/sync-skill.sh:6` comment from `sahil87/shll` → `shllai/shll-cli`.
- **`fab/project/constitution.md`**:
  - Line 39 (`### Toolkit Standards`): update `the sahil87/shll repository's docs/site/standards/ tree` → `the shllai/shll-cli repository's docs/site/standards/ tree`.
  - Record a brief dated governance comment noting the repo-identifier pointer update (wording-only, no normative MUST-rule added or changed, so version stays `1.10.0` per `260718-udwv` precedent; preserve historical governance comments verbatim).

### 6. Verification

- Run `just test` (runs both `src/go/fab` and `src/go/fab-kit` test suites, including `fkf_sync_test.go`, `skill_test.go`, `download_test.go`, `update_test.go`, `batch_new_test.go`, and `batch_switch_test.go`).
- Verify `scripts/install.sh` version resolution line against live `https://github.com/shllai/fab-kit/releases/latest` and syntax via `bash -n scripts/install.sh`.
- Run a repo-wide grep across active source/docs (`src/go/`, `src/kit/`, `scripts/`, `README.md`, `docs/site/`, `fab/project/constitution.md`) to confirm zero remaining unintended `sahil87` or `hexokit.com/install` references (excluding Go module/import paths, legacy historical comments/migrations).

## Affected Memory

- `distribution/distribution`: (modify) Update release download repo (`shllai/fab-kit`), companion repo links (`shllai/wt`, `shllai/idea`), README/docs/site URLs (`github.com/shllai/fab-kit`, `raw.githubusercontent.com/shllai/fab-kit`), Toolkit Standards canonical repo (`shllai/shll-cli`), and Policy A / graceful-degradation missing-`wt` install hint (`shll install wt (see https://shll.ai/install)`). Preserve historical `sahil87/homebrew-tap` migration-bridge facts.
- `distribution/kit-architecture`: (modify) Update `fab batch new` and `fab batch switch` upfront `wt` guard error message documentation to `shll install wt (see https://shll.ai/install)` and update `wt` repo references (`github.com/shllai/wt`), keeping actual `go.mod` module/telemetry import paths accurate.
- `distribution/setup`: (modify) Update `{repo}` reference from `sahil87/fab-kit` to `shllai/fab-kit`.

## Impact

- **Go modules**: `src/go/fab-kit/internal/{download,download_test,update,update_test}.go`, `src/go/fab/cmd/fab/{batch_new,batch_new_test,batch_switch,batch_switch_test}.go`, `src/go/fab/cmd/fab/skill.md` (embedded via `//go:embed`).
- **Scripts**: `scripts/install.sh`, `scripts/sync-skill.sh` (plus running `scripts/sync-fkf.sh` and `scripts/sync-skill.sh`).
- **Kit content**: `src/kit/skills/_cli-external.md`, `src/kit/reference/fkf.md`.
- **Docs & project config**: `README.md`, `docs/site/{install,workflows,fkf,skill}.md`, `fab/project/constitution.md`.
- **Observable CLI behavior**: `fab update` (unmanaged path prints `https://shll.ai/install`) and `fab batch new` / `fab batch switch` (missing-`wt` error prints `shll install wt (see https://shll.ai/install)`).

## Open Questions

None — all scope boundaries, URL conventions, Homebrew handling, and out-of-scope guardrails are explicitly settled in the cross-repo migration plan.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Keep Go module paths (`src/go/{fab,fab-kit}/go.mod`) and `github.com/sahil87/shll/src/telemetry` imports unchanged | Explicitly mandated by Plan Decisions ("Go module paths: Out of scope") and Operator Rule #7 | S:95 R:95 A:95 D:95 |
| 2 | Certain | Standardize install/update URLs to `https://shll.ai/install` while keeping legacy Homebrew detection/fallback (`brewFormula`, `isBrewInstalled`, `updateViaBrew`) intact | Explicitly mandated by Plan Decisions ("Canonical install & link URLs", "`sahil87/homebrew-tap`") and F1 Brief items 3–4 | S:95 R:95 A:95 D:95 |
| 3 | Confident | Format missing-`wt` batch error hint as `wt is required for 'fab batch <cmd>' — install it via: shll install wt (see https://shll.ai/install)` across Go code, tests, `_cli-external.md`, and `docs/site/install.md` | F1 Brief specifies replacing `brew install sahil87/tap/wt` with `shll install wt` (or the `https://shll.ai/install` bootstrap); combining `shll install wt` with `(see https://shll.ai/install)` preserves the existing single-line shape while guiding users who do not yet have `shll` installed | S:75 R:85 A:80 D:65 |
| 4 | Certain | Use `curl -fsSL -o /dev/null -w '%{url_effective}'` piped to POSIX `sed` in `scripts/install.sh:31` instead of GNU-only `grep -oP` | F1 Brief specifies `%{url_effective}`; POSIX `sed` extracts `X.Y.Z` identically on both macOS (BSD) and Linux (GNU) | S:85 R:90 A:95 D:85 |
| 5 | Certain | Update `fab/project/constitution.md` `### Toolkit Standards` repo pointer (`sahil87/shll` → `shllai/shll-cli`) as wording-only without bumping version `1.10.0` | Matches documented governance precedent (`260718-udwv`, `261117-egu4`, `261202-8ixj`): no normative MUST-rule added or changed | S:90 R:95 A:95 D:90 |
| 6 | Certain | Leave historical records (`docs/findings/*`, `docs/wiki/*`, `src/kit/migrations/2.29.0-to-2.30.0.md`, `fab/backlog.md`, `fab/plans/*`, `docs/memory/distribution/log*.md`) untouched | Historical snapshots and changelogs preserve past repo state; F1 Brief scopes active runtime, scripts, hints, docs, and constitution | S:85 R:95 A:90 D:85 |

6 assumptions (5 certain, 1 confident, 0 tentative, 0 unresolved).
