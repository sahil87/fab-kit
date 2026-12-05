# Plan: PR Evidence Demo Recipe

**Change**: 261205-zcjj-pr-evidence-demo-recipe
**Intake**: `intake.md`

## Requirements

### Recipe: Interface and Arguments

#### R1: `just demo` delegates to `scripts/demo.sh`
The `justfile` SHALL expose `demo *args` that forwards its original argument vector unchanged to `./scripts/demo.sh` (via `[positional-arguments]` and `"$@"`, never by interpolating `{{args}}` as shell text), so quoting, spaces and shell metacharacters reach the script's validation intact. `scripts/demo.sh` SHALL be an executable Bash script that resolves the repository root from its own path, so it works from any caller working directory.

- **GIVEN** a checkout of fab-kit
- **WHEN** the author runs `just demo status`
- **THEN** `scripts/demo.sh status` runs from the repo root and produces `.demo/status-after.md`

#### R2: Argument validation
The script SHALL accept exactly `<name> [--before [<ref>]]`, where `<name>` matches `^[A-Za-z0-9][A-Za-z0-9._-]*$`. Any other shape (no name, extra positional, unknown flag, more than one ref, a ref starting with `-`) SHALL print a specific message and `Usage: just demo <name> [--before [<ref>]]` on stderr, exit 2, and print nothing on stdout. An unknown demo name SHALL additionally list `Available demos:` followed by `  <name>` for each `docs/demos/*.demo` on stderr.

- **GIVEN** no `docs/demos/nope.demo`
- **WHEN** `scripts/demo.sh nope` runs
- **THEN** stderr lists available demos and `Usage:`, stdout is empty, and the exit code is 2

#### R3: Before-ref resolution
`--before <ref>` SHALL resolve `<ref>` to a commit. Bare `--before` SHALL use `git merge-base HEAD <branch>` where `<branch>` comes from the caller's `fab resolve --base-branch` (when `fab` is on PATH and prints a non-empty value not starting with `-`), preferring that branch's remote-tracking ref `refs/remotes/origin/<branch>` when it exists and the plain `<branch>` otherwise; falling back to `refs/remotes/origin/main`, then `refs/heads/main`. A stale local branch SHALL NOT be preferred over its remote-tracking ref. An unresolvable baseline SHALL print `Could not resolve the Before commit. Check the base branch or pass a valid --before ref.` on stderr and exit 1.

- **GIVEN** a repo with `main` and a feature commit and no `fab` on PATH
- **WHEN** `scripts/demo.sh x --before` runs
- **THEN** the Before section is headed with the short SHA of `git merge-base HEAD main`
- **AND GIVEN** `origin/main` is ahead of a stale local `main` **WHEN** bare `--before` resolves `main` **THEN** the merge base is computed against `refs/remotes/origin/main`

### Recipe: Isolated Rig

#### R4: Per-pass build from its own tree
Each pass SHALL build `fab` (from `src/go/fab-kit/cmd/fab`), `fab-kit` (from `src/go/fab-kit/cmd/fab-kit`) and `fab-go` (from `src/go/fab/cmd/fab`) with `CGO_ENABLED=0` and `-ldflags "-X main.version=<VERSION>"`, where `<VERSION>` is that tree's `src/kit/VERSION`. After builds from the working tree; Before builds from a temporary detached worktree at the baseline commit. `fab` and `fab-kit` go into the rig's `bin/`; `fab-go` and a copy of that tree's `src/kit/` go into `<rig HOME>/.fab-kit/local-versions/<VERSION>/{fab-go,kit/}`. Build diagnostics SHALL go to stderr. Go telemetry SHALL be redirected into the scratch directory.

- **GIVEN** the working tree's VERSION is `2.33.1`
- **WHEN** the After pass is prepared
- **THEN** `<rig>/home/.fab-kit/local-versions/2.33.1/fab-go` and `.../kit/VERSION` exist and `<rig>/bin/fab`, `<rig>/bin/fab-kit` exist

#### R5: Fixture project as working directory
Each pass SHALL generate (not copy from the repo) a fixture project at `<rig>/work`: a git repo on `main` with deterministic identity and dates and no access to the caller's git config, containing `fab/project/config.yaml`, `fab/project/constitution.md`, `fab/.fab-version` (the pass's VERSION), one change with ID `dm01` created by the pass's own `fab` build, that change activated, and an initial commit. Fixture setup SHALL run inside the rig environment and its output SHALL NOT appear in the transcript.

- **GIVEN** an After pass
- **WHEN** a demo command `fab resolve --id` runs
- **THEN** it prints `dm01` and exits 0

#### R6: Fake gig, absent CLIs
The rig's `bin/` SHALL contain a fake `gig` that answers `gig who <role> … --json` with a valid schema-1 JSON envelope naming the requested role (so `fab dispatch resolve` works offline and deterministically) and prints `fake gig: <args>` for any other call. The other external CLIs fab may call (`claude`, `codex`, `rk`, `wt`, `gh`, `tmux`) SHALL be unavailable inside the rig even when the host has them under `/usr/bin` or `/bin`: the rig's `bin/` shadows each with a stub that prints `<name>: not available in the demo rig` on stderr and exits 127.

- **GIVEN** an After pass
- **WHEN** a demo command `fab dispatch resolve review -o yaml` runs
- **THEN** it exits 0 and its output names the fake gig's canned cli/model
- **AND WHEN** a demo command runs `tmux -V` or `gh --version` **THEN** it exits 127 with the stub message, even if the host has the real tool

#### R7: Command isolation and capture
Each demo command SHALL run via `bash -c` in `<rig>/work`, with stdin from `/dev/null`, under `env -i HOME=<rig>/home PATH=<rig>/bin:/usr/bin:/bin TERM=xterm-256color LANG=C.UTF-8 NO_COLOR=1`, wrapped in `timeout -k <grace> 10s` (else `gtimeout -k <grace> 10s`, else no limit), with a short named kill grace so a command that ignores TERM is killed and cannot stall the recipe. Stdout, stderr and the exit code SHALL be captured separately; a non-zero exit is transcript data and later commands still run.

- **GIVEN** caller env var `FAKE_API_KEY=secret` and a caller `$HOME` sentinel file
- **WHEN** a demo runs `env` and checks the sentinel
- **THEN** neither the secret, the caller HOME path, nor the sentinel content appears in the transcript

### Recipe: Transcript and Report

#### R8: Demo input and transcript format
`docs/demos/<name>.demo` SHALL be read one shell command per line, skipping blank lines and lines whose first non-space character is `#`. For each command the transcript SHALL contain `$ <command>`, stdout (newline-terminated), `[stderr]` followed by stderr only when stderr is non-empty, and `[exit N]`. Transcripts SHALL be written to `.demo/<name>-after.md` and `.demo/<name>-before.md`.

- **GIVEN** a demo line `echo out; echo err >&2; exit 7`
- **WHEN** the demo runs
- **THEN** the transcript holds `$ echo out; echo err >&2; exit 7\nout\n[stderr]\nerr\n[exit 7]\n`

#### R9: Report on stdout, diagnostics on stderr
On completion stdout SHALL list each produced file as `./<path> (<bytes> bytes)`, then a Markdown block with `### Before (<short-sha>)` (when produced) and `### After (working tree)`, each holding a `console` code fence with the transcript; the fence SHALL be longer than the longest backtick run in that transcript so captured output can never close it early. The report and byte counts SHALL be rendered from this invocation's own transcripts (written in the scratch dir and then copied into `.demo/`), never by re-reading the shared `.demo/` file, so overlapping runs cannot mix passes. No `gh pr edit --attach` line is ever printed. Progress and build diagnostics SHALL go to stderr only.

- **GIVEN** `scripts/demo.sh x --before`
- **WHEN** both passes succeed
- **THEN** stdout carries both headed sections and stderr carries the build progress

#### R10: A pass that could not run is reported
Without `--before`, the report SHALL say `Before was not produced. Use --before to compare with the base.` When the Before pass fails (worktree creation, rig preparation, base build, or transcript write), the report SHALL say `Before was not produced: <reason>.`, still print After, and exit 0 if After succeeded. A failed After build SHALL print `Could not build the working tree.` on stderr and exit 1.

- **GIVEN** a baseline commit whose Go code does not compile
- **WHEN** `scripts/demo.sh x --before <that-ref>` runs
- **THEN** stdout says `Before was not produced: the base build failed.`, includes the After section, and the exit code is 0

#### R11: Cleanup
All temporary state (scratch dir under `${TMPDIR:-/tmp}/fab-demo.XXXXXXXX`, rigs, the detached worktree) SHALL be removed on exit, including on failure and on INT/TERM/HUP (exit 130/143/129). Only `.demo/` is written inside the repo; `/.demo/` SHALL be gitignored.

- **GIVEN** any run, successful or failed
- **WHEN** the script exits
- **THEN** no `fab-demo.*` directory remains in TMPDIR and `git worktree list` shows no extra worktree

### Recipe: Seed Demo and Tests

#### R12: Seed demo `status`
`docs/demos/status.demo` SHALL be committed and include a `fab resolve` read, a `fab status` read on the fixture change, `fab dispatch resolve` (fake gig), and one usage error (non-zero exit with stderr). Its transcript SHALL be stable across runs on the same build (no wall-clock timestamps or random IDs).

- **GIVEN** the working tree
- **WHEN** `just demo status` runs twice
- **THEN** the two `.demo/status-after.md` files are byte-identical

#### R13: Go tests drive the script
Go tests in the `src/go/fab-kit` module (run by `just test`) SHALL execute `scripts/demo.sh` against small fixture repositories with a tiny fake source layout and cover: usage errors, transcript format and stdin, operation without `timeout`/`gtimeout`, rig isolation and environment, scratch/worktree cleanup, bare and explicit `--before`, base build failure, option-as-ref rejection, After build failure, and a seed test running the real repo's `status` demo from a disposable copy of the needed sources (`scripts/`, `docs/demos/`, `src/kit/`, `src/go/`) so its `.demo/` output never lands in the real checkout. Tests SHALL never invoke the real `gig` and SHALL not read or write the real repo's `.demo/` or tree.

- **GIVEN** `cd src/go/fab-kit && go test ./...`
- **WHEN** the suite runs
- **THEN** all demo tests pass

### Docs and Memory

#### R14: Project context documents the recipe and evidence mapping
`fab/project/context.md` SHALL gain a `## Commands` section with the `just build`/`test`/`install`/`demo` usage, a PR-evidence paragraph (transcripts only; rig description; `--before`; `.demo/`; prerequisites `go`, `git`, `just`), and a "The diff… → Evidence" table that names skill-prose-only changes in `src/kit/skills/` as an uncapturable surface taking `No evidence: <reason>` plus the validation performed.

- **GIVEN** a PR that only edits `src/kit/skills/*.md` prose
- **WHEN** its author consults context.md
- **THEN** the table directs them to `No evidence: <reason>` with validation

#### R15: Memory records what was built
`docs/memory/distribution/pr-evidence.md` SHALL describe the shipped recipe as present truth (interface, inputs, rig, Before/After, report, failure reporting, cleanup, tests, seed demo, evidence-table carve-out) with Design Decisions, and the distribution index SHALL list it.

- **GIVEN** hydrate has run
- **WHEN** a reader opens `docs/memory/distribution/index.md`
- **THEN** it lists `pr-evidence`

### Non-Goals

- VHS / `.tape` recordings, screenshots, and `gh pr edit --attach` — fab-kit's observable surface is CLI text.
- Any change to `src/go/**` non-test code, `src/kit/**`, or the constitution.

### Design Decisions

#### Install into a temporary HOME's local-versions instead of using `FAB_KIT_PATH`
**Decision**: Each pass copies `fab-go` and `src/kit/` into `<rig HOME>/.fab-kit/local-versions/<VERSION>/` and the fixture's `fab/.fab-version` names that VERSION.
**Why**: It exercises the real shim resolution path (`fab` → `.fab-version` → local-versions) exactly as `just install` sets it up, so evidence reflects what users run, while the temporary HOME keeps the author's cache untouched.
**Rejected**: `FAB_KIT_PATH` only overrides kit content, not the `fab-go` binary, and bypasses the shim's lookup.
*Introduced by*: 261205-zcjj-pr-evidence-demo-recipe

#### Generated fixture project
**Decision**: The script generates the fixture project per pass, creating the demo change with that pass's own `fab` build.
**Why**: A committed fixture would freeze one build's `.status.yaml` shape; generating it keeps each pass self-consistent with its own build.
**Rejected**: A committed fixture tree under `docs/demos/` — drifts from the scaffold and can be unreadable by an older or newer build.
*Introduced by*: 261205-zcjj-pr-evidence-demo-recipe

## Tasks

### Phase 1: Setup

- [x] T001 Add `/.demo/` to `.gitignore` and a `demo *args` recipe (with a comment line) to the Development section of `justfile` running `./scripts/demo.sh {{args}}` <!-- R1 --> <!-- rework: forward argv via [positional-arguments] (review cycle 1) -->

### Phase 2: Core Implementation

- [x] T002 Write `scripts/demo.sh` (executable): constants, `usage_error`, `list_demos`, `select_demo`, `resolve_before` mirroring gig's script without any VHS/tape code <!-- R2 R3 --> <!-- rework: prefer origin/<branch> in resolve_before (review cycle 1) -->
- [x] T003 In `scripts/demo.sh`, implement `build_fab <src> <rig>` (three binaries + local-versions install of fab-go and `src/kit/` via `cp -a`) and `prepare_rig` (home/bin/work dirs, fake `gig` emitting a schema-1 `gig who` JSON envelope matching `src/go/fab/internal/gig/gig.go`) <!-- R4 R6 --> <!-- rework: shadow claude/codex/rk/wt/gh/tmux with exit-127 stubs (review cycle 1) -->
- [x] T004 In `scripts/demo.sh`, implement `prepare_fixture <rig> <version>`: git init with fixed identity/dates and isolated git config, minimal `fab/project/config.yaml` + `constitution.md` + `fab/.fab-version`, `fab change new --slug demo-change --change-id dm01` + `fab change switch` using the rig's build inside `env -i`, initial commit; output to stderr/null <!-- R5 -->
- [x] T005 In `scripts/demo.sh`, implement `run_command`, `print_stream`, `transcript`, `print_file`, `print_section`, `print_report`, `cleanup`/traps, `prepare_before`, `transcript_before`, and `main` per R7–R11 <!-- R7 R8 R9 R10 R11 --> <!-- rework: timeout -k grace, dynamic fence length, report from invocation-private transcripts (review cycle 1) --> <!-- rework: short fixed mktemp prefix for the .demo/ staging file so long valid demo names do not exceed the filename limit (review cycle 2) -->
- [x] T006 Write `docs/demos/status.demo` and verify by running `just demo status` and `just demo status --before` that the transcript is stable and covers resolve/status/dispatch resolve/usage error <!-- R12 -->

### Phase 3: Integration & Edge Cases

- [x] T007 Write `src/go/fab-kit/cmd/fab/demo_test.go` with fixture-repo helpers and tests: usage, transcript, no-timeout, isolation/environment, cleanup, before (bare + ref), base build failure, option-as-ref, after build failure <!-- R13 R2 R3 R7 R8 R10 R11 --> <!-- rework: tests for stale local base branch, just entry-point argv, shadowed CLIs, TERM-ignoring command, backtick fence, overlapping-run isolation (review cycle 1) -->
- [x] T008 Add the seed test (`TestDemoSeedStatus`) running the real repo's `scripts/demo.sh status`, preserving any pre-existing `.demo/status-after.md`; run `cd src/go/fab-kit && go test ./... -count=1` and `cd src/go/fab && go test ./... -count=1` <!-- R12 R13 --> <!-- rework: seed test runs from a disposable source copy, not the real checkout (review cycle 1) -->

### Phase 4: Polish

- [x] T009 Add `## Commands` to `fab/project/context.md` with usage, the PR-evidence paragraph, and the "The diff… → Evidence" table including the skill-prose uncapturable-surface row <!-- R14 --> <!-- rework: add the kit templates/scaffold/migrations row from the intake to the evidence table (review cycle 1 should-fix) -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `justfile` has a `demo *args` recipe calling `./scripts/demo.sh`, and the script is executable and resolves the repo root from its own path <!-- Review: justfile:19 enables positional arguments and line 21 forwards "$@". TestDemoJustArguments passed. -->
- [x] A-002 R2: Invalid argument shapes exit 2 with `Usage:` on stderr and empty stdout; unknown demo lists available demos <!-- Review: Both an omitted name and a space-padded name exited 2 with empty stdout through just. TestDemoJustArguments also passed its shell-metacharacter case. -->
- [x] A-003 R3: Bare `--before` resolves the merge base via `fab resolve --base-branch` → `origin/main` → `main`; `--before <ref>` honors the ref; unresolvable exits 1 with the specified message <!-- Review: scripts/demo.sh:58 prefers the selected remote-tracking ref. TestDemoBefore passed for a stale local main and for a local-only branch. -->
- [x] A-004 R4: Each pass builds fab, fab-kit and fab-go from its own tree with VERSION ldflags and installs fab-go + kit into the rig HOME's `local-versions/<VERSION>/`
- [x] A-005 R5: The fixture project is generated per pass with `.fab-version`, minimal config/constitution, and change `dm01` created by the pass's own build
- [x] A-006 R6: A fake `gig` answers `gig who … --json` with a schema-1 envelope; no other agent CLIs are in the rig <!-- Review: scripts/demo.sh:126 installs the six exclusion stubs. TestDemoShadowsExternalCLIs checked each resolved path, stderr message, and exit 127. -->
- [x] A-007 R7: Commands run under `env -i` with only HOME/PATH/TERM/LANG/NO_COLOR, stdin `/dev/null`, a 10s timeout when available, and separate stdout/stderr/exit capture <!-- Review: scripts/demo.sh:166 applies the one-second kill grace. TestDemoHardTimeout observed exit 137 for the TERM-ignoring command and exit 0 for the following command. -->
- [x] A-008 R8: Transcripts follow the `$`/`[stderr]`/`[exit N]` shape, skip comments/blank lines, and land in `.demo/<name>-{before,after}.md` <!-- Review: scripts/demo.sh:211 stages each transcript under a short fixed prefix. A just demo run in a disposable checkout published both transcripts for a 245-byte name, verified their contents and reported sizes, and left no staging file. The Before filename was 255 bytes and the After filename was 254 bytes. -->
- [x] A-009 R9: Stdout lists produced files with byte sizes and the `### Before (<short-sha>)` / `### After (working tree)` console blocks; no attach line; diagnostics on stderr <!-- Review: scripts/demo.sh:229 sizes each console fence from the captured text. Line 240 selects private transcripts for the report and byte counts. TestDemoReportFence and TestDemoConcurrentReports passed. -->
- [x] A-010 R10: Missing or failed Before is reported in stdout with a reason; After build failure exits 1
- [x] A-011 R11: Scratch, rigs and the temporary worktree are removed on every exit path; `/.demo/` is gitignored <!-- Review: Success and build-failure cleanup passed. Isolated INT, TERM, and HUP runs exited 130, 143, and 129, with zero scratch entries and only the original worktree left. -->
- [x] A-012 R12: `docs/demos/status.demo` exists with resolve, status, dispatch-resolve and usage-error lines and yields a byte-stable transcript <!-- Review: The After-only and comparison runs both produced the same 741-byte After transcript (SHA-256 521de82546437b1c35918c42d4f698959564d4b591c6dd1df3783b9552b33256). -->
- [x] A-013 R13: `src/go/fab-kit` tests drive `scripts/demo.sh` and cover every listed case, never touching the real gig or the real repo tree <!-- Review: TestDemoSeedStatus at demo_test.go:605 builds and runs from a disposable source copy. The checkout backup/restore code was removed. All fab-kit module tests passed. -->
- [x] A-014 R14: `fab/project/context.md` has `## Commands` with usage, the PR-evidence paragraph and the evidence table naming skill-prose-only changes as uncapturable <!-- Review: fab/project/context.md:47 covers templates, scaffold, and migrations and names fab sync and fab init as consuming commands. -->
- [x] A-015 **N/A**: R15 applies after hydrate. The memory page and index entry are pending. — R15: `docs/memory/distribution/pr-evidence.md` exists in memory format and the distribution index lists it

### Scenario Coverage

- [x] A-016 R10: A test exercises a baseline that fails to build and asserts the reported reason plus After output and exit 0
- [x] A-017 R7: A test asserts caller env/HOME sentinels never reach the transcript
- [x] A-018 R12: Running `just demo status --before` on this branch produces Before and After sections (evidence for the PR body) <!-- Review: just demo status --before reported Before (4bd8b7c5), matching the merge base with origin/main, and After (working tree). Both transcripts were 741 bytes and byte-identical. -->

### Edge Cases & Error Handling

- [x] A-019 R2: `--before -x` is rejected with exit 2
- [x] A-020 R7: The script works when neither `timeout` nor `gtimeout` is on PATH
- [x] A-021 R4: A Before baseline whose VERSION differs from the working tree's still resolves its own build (each pass has its own HOME and `.fab-version`)

### Code Quality

- [x] A-022 Pattern consistency: `scripts/demo.sh` follows gig's function layout and naming; the Go test follows existing `src/go/fab-kit/cmd/fab` test conventions
- [x] A-023 No unnecessary duplication: build flags mirror the justfile's `build-target`; no copy of logic that could reuse an existing helper
- [x] A-024 Readability over cleverness: no function in `scripts/demo.sh` exceeds ~50 lines without reason
- [x] A-025 Magic strings/numbers: limits, paths and fixed IDs (`10s`, `dm01`, `.demo`) are named constants in the script
- [x] A-026 Go changes ship tests: the only Go change is the new test file itself
- [x] A-027 No deployed-content edits: nothing under `src/kit/`, `.agents/skills/` or `.claude/skills/` changes

### Security

- [x] A-028 R7: The rig never reads the caller's HOME, git config, or env beyond the Go caches; transcripts carry no credentials <!-- Review: TestDemoRigIsolation passed its caller HOME, Git, and environment sentinel checks. TestDemoShadowsExternalCLIs passed for all six external commands. The seed transcripts contained only fixture output. -->

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Confident | Seed demo change created with `fab change new --change-id dm01` during fixture setup so IDs are fixed; date-bearing folder names are kept out of the transcript | Stable transcript requirement; `--change-id` exists on `fab change new` | S:75 R:90 A:75 D:70 |
| 2 | Confident | Test file at `src/go/fab-kit/cmd/fab/demo_test.go` (intake's tentative choice) | Runs under `just test`; shim package already hosts repo-wide guard tests (kit_portability_test.go) | S:60 R:90 A:75 D:65 |
| 3 | Confident | `cp -a` instead of `rsync -a --delete` for the kit install | Fresh destination per pass makes `--delete` moot; avoids an extra dependency | S:70 R:95 A:85 D:85 |
| 4 | Confident | Seed test may skip under `testing.Short()` | Builds three real binaries; keeps `-short` runs fast without dropping coverage from `just test` | S:60 R:95 A:75 D:70 |

4 assumptions (0 certain, 4 confident, 0 tentative).
