# Intake: Drop Homebrew Tap CI & Formula Helpers

**Change**: 261217-u93j-drop-homebrew-tap-ci
**Created**: 2026-12-17

## Origin

> Execute step T1 (Remove Update Homebrew tap and Generate Homebrew formula steps from .github/workflows/release.yml, delete .github/formula-template.rb, remove brew-formula recipe in justfile and scripts/just/brew-formula.sh) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-17-shll-ai-plumbing-and-tap-retirement.md. Read the whole plan first (Decisions and Rules bind you), then implement only the T1 Brief for fab-kit.

Initiated as **Step T1** of the cross-repo plan *Consolidate Ecosystem Plumbing into `shll` (`shll.ai`) & Retire Homebrew Tap CI* (`26-12-17-shll-ai-plumbing-and-tap-retirement.md`, Wave 2). All design decisions are locked in the plan:

- `shll v0.3.10+` installs and upgrades tools directly from GitHub Releases (`brew-{os}-{arch}.tar.gz` + `checksums.txt`).
- `sahil87/homebrew-tap` is frozen read-only at `shll 0.3.12` + `hexokit 3.44.0` as a migration bridge for legacy Homebrew users.
- All 8 tool repos (`shll`, `hexokit`, `fab-kit`, `gig`, `wt`, `idea`, `tu`, `hop`) drop `Update Homebrew tap`, `.github/formula-template.rb`, and repo-specific formula-generation helpers from release CI.

## Why

1. **Problem**: `.github/workflows/release.yml` still generates `dist/fab-kit.rb` from `.github/formula-template.rb` via `just brew-formula` (`scripts/just/brew-formula.sh`) and pushes it to `sahil87/homebrew-tap` using `secrets.HOMEBREW_TAP_TOKEN` on every release.
2. **Consequence**: Keeping these steps adds cross-repo CI fragility and `HOMEBREW_TAP_TOKEN` secret-management overhead across 8 repos for zero value, and would push unwanted commits to the intentionally frozen `sahil87/homebrew-tap` bridge repo on the next `fab-kit` release.
3. **Why this approach**: Direct GitHub Release installation via `shll` already consumes the `brew-{os}-{arch}.tar.gz` archives and `checksums.txt` published by `release.yml` (shipped in `261216-nlww`). Removing only the formula template, formula-generation recipe/script, and the two formula/tap steps in `release.yml` cleanly retires Homebrew tap CI while preserving every asset `shll` and `fab-kit` still depend on.

## What Changes

### 1. Remove Homebrew formula generation and tap push from `.github/workflows/release.yml`

Delete these two steps from `jobs.release.steps`:

```yaml
      - name: Generate Homebrew formula
        run: just brew-formula "${{ steps.version.outputs.tag }}"
```

and:

```yaml
      - name: Update Homebrew tap
        env:
          TAP_TOKEN: ${{ secrets.HOMEBREW_TAP_TOKEN }}
        run: |
          version="${{ steps.version.outputs.version }}"
          git clone "https://x-access-token:${TAP_TOKEN}@github.com/sahil87/homebrew-tap.git" /tmp/tap
          cp dist/fab-kit.rb /tmp/tap/Formula/fab-kit.rb
          cd /tmp/tap
          git config user.name "github-actions[bot]"
          git config user.email "github-actions[bot]@users.noreply.github.com"
          git add Formula/fab-kit.rb
          git commit -m "fab-kit ${version}"
          git push
```

`Create GitHub Release` becomes the final step of `jobs.release`.

**Explicitly preserved (MUST NOT be removed or modified):**
- `Build all targets` (`just build-all '-X main.telemetryRelease=true'`) — asserted by `src/go/fab-kit/cmd/fab/release_stamp_test.go`.
- `Package brew archives` (`just package-brew`) — `shll` direct installs download `brew-{os}-{arch}.tar.gz` from GitHub Releases.
- `Generate checksums` (`dist/checksums.txt` and `dist/SHA256SUMS` over all 8 `*.tar.gz` archives).
- `Create GitHub Release` uploading all 4 `kit-*.tar.gz`, `checksums.txt`, `SHA256SUMS`, and all 4 `brew-*.tar.gz`.

### 2. Delete `.github/formula-template.rb`

Remove `.github/formula-template.rb` from the repository.

### 3. Remove `brew-formula` recipe from `justfile`

Delete the `brew-formula` recipe and its preceding comment (lines 96–98 of `justfile`):

```just
# Generate Homebrew formula from template into dist/fab-kit.rb
brew-formula tag="":
    {{scripts}}/brew-formula.sh {{tag}}
```

**Explicitly preserved:**
- `package-brew` recipe and `scripts/just/package-brew.sh` (still required by `dist` and `release.yml` to build `dist/brew-{os}-{arch}.tar.gz` for `shll` direct installs).

### 4. Delete `scripts/just/brew-formula.sh`

Remove `scripts/just/brew-formula.sh` from the repository.

### 5. Out-of-scope boundaries

- **Go source code**: Do NOT modify `src/go/` (including `src/go/fab-kit/internal/update.go`'s `/Cellar/` Homebrew fallback when `shll` is absent, or `batch_new.go`/`batch_switch.go` install hints).
- **README / `docs/site/` / historical findings**: Neither `README.md` nor `docs/site/install.md` references automatic Homebrew tap pushes, and `docs/specs/findings/binary-review-2026-06-12.md` is an immutable historical audit record — leave them untouched.
- **GitHub secret cleanup**: Deleting the unused `HOMEBREW_TAP_TOKEN` repository secret in GitHub settings is post-merge housekeeping performed by the maintainer after Wave 2 merges.

## Affected Memory

- `distribution/distribution`: (modify) Update release workflow and `justfile` documentation to remove `brew-formula [tag]`, `.github/formula-template.rb`, and automatic Homebrew tap pushes; document that `sahil87/homebrew-tap` is frozen as a migration bridge while `brew-{os}-{arch}.tar.gz` + `checksums.txt` continue to be published on GitHub Releases for `shll` direct installs.

## Impact

- **Modified**: `.github/workflows/release.yml`, `justfile`
- **Deleted**: `.github/formula-template.rb`, `scripts/just/brew-formula.sh`
- **Hydrated (hydrate stage)**: `docs/memory/distribution/distribution.md`
- **Verification**: `just test` (both `src/go/fab` and `src/go/fab-kit`, including `TestOnlyTheReleaseWorkflowSetsTheReleaseStamp` in `src/go/fab-kit/cmd/fab/release_stamp_test.go`, which walks `justfile`, `scripts/`, and `.github/`), plus repo-wide grep confirming no active references to `brew-formula`, `formula-template.rb`, or `HOMEBREW_TAP_TOKEN` remain outside historical docs/changes.
- **PR Evidence (`fab/project/context.md`)**: No observable CLI behavior or kit-content change — `No evidence: CI and build-recipe retirement with no observable CLI or kit-content change; validated with just test and workflow/justfile inspection.`

## Open Questions

None — all decisions are locked by Step T1 of `26-12-17-shll-ai-plumbing-and-tap-retirement.md`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Preserve `just package-brew`, `scripts/just/package-brew.sh`, and `dist/brew-*.tar.gz` release uploads | `shll` direct installs download `brew-{os}-{arch}.tar.gz` and verify against `checksums.txt` (confirmed in `.github/workflows/release.yml` and `docs/memory/distribution/distribution.md`); T1 removes only formula generation and tap push | S:95 R:95 A:95 D:95 |
| 2 | Certain | Leave Go runtime code (`internal/update.go` `/Cellar/` fallback and `batch` install hints) untouched | T1 scopes strictly to retiring Homebrew tap CI and formula helpers; existing standalone Homebrew fallback remains documented and tested | S:95 R:90 A:95 D:95 |
| 3 | Certain | Leave `README.md`, `docs/site/install.md`, and historical `docs/specs/findings/binary-review-2026-06-12.md` untouched | Repo grep confirms neither `README.md` nor `docs/site/install.md` references automatic tap pushes, and findings docs are historical records; memory updates happen in `docs/memory/distribution/distribution.md` at hydrate | S:90 R:95 A:95 D:95 |
| 4 | Certain | Defer `HOMEBREW_TAP_TOKEN` secret removal to post-merge maintainer housekeeping | Locked in plan Operator Execution Rules §3 — revoke/delete secret across all 8 repos after Wave 2 PRs merge | S:95 R:95 A:95 D:95 |

4 assumptions (4 certain, 0 confident, 0 tentative, 0 unresolved).
