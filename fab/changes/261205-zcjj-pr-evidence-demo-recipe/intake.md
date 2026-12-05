# Intake: PR Evidence Demo Recipe

**Change**: 261205-zcjj-pr-evidence-demo-recipe
**Created**: 2026-12-05

## Origin

One-shot `/fab-new` invocation. Raw input:

> Adopt the shll toolkit's new pr-evidence standard in fab-kit (read it with `shll standards pr-evidence`; it binds fab-kit already through the constitution's Toolkit Standards article, so no constitution change). Build the standard's `just demo <name> [--before [<ref>]]` recipe for text transcripts, modelled on gig's implementation: /home/sahil/code/sahil87/gig/scripts/demo.sh, gig's docs/memory/cli/pr-evidence.md, gig's fab/project/context.md § Commands, and gig's src/cmd/gig/demo_test.go. Transcripts only, no VHS. Each pass gets a fresh isolated rig: temporary HOME; the fab shim, fab-go and fab-kit binaries built from the working tree (After) or, with --before, from the merge base in a temporary detached worktree (bare --before = merge base with `fab resolve --base-branch`, falling back to origin/main then main; --before <ref> uses that ref); fab-go plus the src/kit tree installed into $HOME/.fab-kit/local-versions/<VERSION>/ so the shim resolves it; a fixture project created by the rig (a git repo with fab/project/config.yaml and whatever the demo needs) as the working directory; a fake `gig` that prints canned YAML so `fab dispatch resolve` works offline; other external CLIs absent or faked; env -i with only HOME/PATH/TERM/LANG; NO_COLOR=1; a per-command timeout; stdout, stderr and exit code captured separately and printed in the standard's transcript shape. Committed inputs at docs/demos/<name>.demo; output in a gitignored .demo/; the recipe prints the produced files and a ready-to-paste Markdown block headed `### Before (<short-sha>)` / `### After (working tree)`, reports a pass that could not run instead of omitting it, report on stdout and diagnostics on stderr. Logic lives in scripts/demo.sh behind a justfile recipe, with Go tests that drive the script. Ship a first demo (e.g. `fab status`/`fab resolve` on the fixture plus a usage error). Docs: fab/project/context.md gets the usage and a 'The diff… → Evidence' table; in it, name skill-prose-only changes (src/kit/skills) as a surface fab-kit cannot capture — they change agent behavior, which no deterministic transcript shows — so those PRs state `No evidence: <reason>` and the validation performed, as the standard allows for repo-named uncapturable surfaces. Memory: add docs/memory/distribution/pr-evidence.md describing what was built. This PR's own body should carry Before/After evidence from the new recipe where applicable.

The intake agent read the standard (`shll standards pr-evidence`), gig's `scripts/demo.sh`, `docs/memory/cli/pr-evidence.md`, `fab/project/context.md` § Commands, the test-function inventory of `src/cmd/gig/demo_test.go`, and fab-kit's `justfile`, `.gitignore`, `src/go/fab-kit/internal/cache.go`, and `src/go/fab/internal/gig/` before writing this.

## Why

1. **The standard now binds fab-kit.** The shll `pr-evidence` standard (published 2026-12-05) requires every PR that changes observable behavior to carry labeled Before (merge base) / After (PR build) evidence from the same scenario on an isolated rig, and every toolkit repo to expose `just demo <name> [--before [<ref>]]`. The constitution's `### Toolkit Standards` article already binds fab-kit to every published standard, so no constitution amendment is needed. The standard's Conformance section lists fab-kit as "no `just demo` recipe yet — evidence produced by hand".
2. **By-hand evidence for fab is expensive and leaky.** `fab` is a shim that resolves `fab/.fab-version` to a cached `fab-go` under `~/.fab-kit/`, calls `gig`, reads `~/.config/fab-kit/config.yaml`, and walks up to `fab/project/`. Running a "before" build by hand means juggling two `local-versions` installs in the author's real HOME, which both mutates the author's live setup and depends on whatever their config holds — exactly the failure mode the standard's isolated-rig rule names.
3. **Why gig's design.** gig is the standard's reference implementation for transcripts; mirroring its script shape (argument parsing, merge-base resolution, detached-worktree Before build, `env -i` rig, transcript format, report layout, cleanup traps) keeps the toolkit's recipes uniform so tooling can drive any repo the same way. VHS recording is dropped because fab-kit's observable surface is CLI text; the role menu / handover surfaces that justify gig's tapes do not exist here.

## What Changes

### 1. `just demo` recipe → `scripts/demo.sh`

Add to `justfile` (Development section, after `test-v`/`install` area):

```just
# Generate PR evidence transcripts from docs/demos/<name>.demo (see fab/project/context.md)
demo *args:
    ./scripts/demo.sh {{args}}
```

`scripts/demo.sh` is a new executable Bash script (`#!/usr/bin/env bash`, `set -euo pipefail`) that `cd`s to the repo root derived from its own path (`cd "$(dirname "${BASH_SOURCE[0]}")/.."`), exactly like gig's. Structure mirrors gig's `scripts/demo.sh` minus every VHS piece (`.tape`, `RECORDING_TOOLS`, `check_recording_tools`, `write_wrapper_tape`, `prepare_browser_cache`, `record`, `record_passes`, gif handling, `gh pr edit --attach` line — none of these exist in fab-kit's version).

Constants (mirror gig):

```bash
DEMO_DIR="docs/demos"
OUTPUT_DIR=".demo"
SYSTEM_PATH="/usr/bin:/bin"
DEMO_TERM="xterm-256color"
DEMO_LANG="C.UTF-8"
COMMAND_LIMIT="10s"
```

#### Argument parsing (same contract as gig)

- `just demo <name> [--before [<ref>]]`. `<name>` must match `^[A-Za-z0-9][A-Za-z0-9._-]*$`.
- Invalid arguments (no name, extra positional, unknown flag, `--before` with >1 value, a ref starting with `-`) → print the specific message plus `Usage: just demo <name> [--before [<ref>]]` on stderr, exit **2**, empty stdout.
- Unknown demo name → `Available demos:` listing (`  <name>` per `docs/demos/*.demo`) on stderr, then usage error, exit 2.

#### Before-ref resolution (same as gig's `resolve_before`)

- `--before <ref>` → `git rev-parse --verify --end-of-options "${ref}^{commit}"`.
- Bare `--before` → `git merge-base HEAD "$(fab resolve --base-branch)"` when `fab` is on the caller's PATH and returns a non-empty branch not starting with `-`; else `git merge-base HEAD refs/remotes/origin/main`; else `git merge-base HEAD refs/heads/main`.
- Unresolvable → stderr `Could not resolve the Before commit. Check the base branch or pass a valid --before ref.`, exit 1.
- Note: this `fab resolve --base-branch` call uses the *caller's* installed `fab` (outside the rig) — it is only reading the author's change state to pick the base, not producing evidence.

#### Building a pass (fab-kit-specific — replaces gig's `build_gig`)

For a source tree `$src` (repo root for After, the detached worktree for Before) and a rig `$rig`:

```bash
version="$(cat "$src/src/kit/VERSION")"
# three binaries, same ldflags as the justfile's build-target recipe
(cd "$src/src/go/fab"     && CGO_ENABLED=0 go build -ldflags "-X main.version=$version" -o "$rig/fab-go-bin" ./cmd/fab)
(cd "$src/src/go/fab-kit" && CGO_ENABLED=0 go build -ldflags "-X main.version=$version" -o "$rig/bin/fab-kit" ./cmd/fab-kit)
(cd "$src/src/go/fab-kit" && CGO_ENABLED=0 go build -ldflags "-X main.version=$version" -o "$rig/bin/fab" ./cmd/fab)
# install fab-go + kit where the shim's local-versions lookup finds them
mkdir -p "$rig/home/.fab-kit/local-versions/$version/kit"
mv "$rig/fab-go-bin" "$rig/home/.fab-kit/local-versions/$version/fab-go"
cp -a "$src/src/kit/." "$rig/home/.fab-kit/local-versions/$version/kit/"
```

- This mirrors `just install` (`cp dist/bin/fab-go {{local_cache}}/fab-go; rsync -a --delete src/kit/ {{local_cache}}/kit/`) but into the rig's temporary HOME, never the caller's. `cp -a` avoids an rsync dependency.
- Go telemetry is redirected into the scratch dir via `TEST_TELEMETRY_DIR="$scratch/go-telemetry"` (gig precedent); the caller's `GOCACHE`/`GOMODCACHE` are reused by design (fast rebuilds).
- Build output (go diagnostics) goes to stderr.
- The **fixture project** (below) stamps `fab/.fab-version` with the same `$version`, so the shim (`fab` → `fab/.fab-version` → `~/.fab-kit/local-versions/<V>/fab-go`) resolves the pass's own build. Since local-versions always takes priority and the rig HOME has no `versions/` cache, there is no network fetch. If the merge base's VERSION differs from the working tree's, each pass still resolves its own build because each pass has its own HOME and its own fixture.
- Building `fab` and `fab-kit` both from `src/go/fab-kit` matches `build-target` in the justfile.

#### The rig (per pass, fresh)

`prepare_rig "$rig" "$version"` creates `$rig/home`, `$rig/bin`, `$rig/work`:

- **`$rig/bin/`** holds: the built `fab` (shim) and `fab-kit`; a **fake `gig`**; nothing else. The demo shell's PATH is `$rig/bin:/usr/bin:/bin`. Other external CLIs fab may probe (`claude`, `codex`, `rk`, `wt`, `gh`, `tmux`) are **absent** — `/usr/bin:/bin` normally holds none of them; if a demo ever needs one it gets a fake in `$rig/bin` the same way (gig's `FAKE_CLIS` loop pattern). `git` must be available (from `/usr/bin`) because the fixture is a git repo.
- **Fake `gig`**: a `#!/bin/sh` script that answers `gig who <role> --json` (and `gig who <role> --cli <cli> --json` etc.) with a canned `schema: 1` envelope so `fab dispatch resolve <role-or-stage>` works offline and deterministically. fab consumes `gig who … --json` (see `src/go/fab/internal/gig/gig.go`: `cmdWho = "who"`, `flagJSON = "--json"`, `SchemaVersion = 1`), so the canned output is the JSON envelope shape (`{"schema":1,"result":{role, registered, preset, cli, model, effort, command:{start,run,prompt}, env, ...},"sources":[...],"warnings":[]}` — exact field set taken from `gig.Answer`/envelope structs and `gigtest`'s canned envelopes). The role is echoed from `$2` so every role answers. Any other gig invocation prints `fake gig: <args>` and exits 0 (gig's fake-CLI convention). The user's wording said "canned YAML"; the deliverable is the canned envelope in whatever format `fab dispatch resolve` actually requests (JSON today).
- **`$rig/work/` = the fixture project**, created by the script (not committed) with git identity supplied via env so it never touches the caller's git config:
  - `git init -q -b main`, with `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, and fixed author/committer name/email/date env so commits are deterministic.
  - `fab/project/config.yaml` (minimal: `project: {name: demo, description: …}`; plus whatever fields `fab preflight`/`fab status` require — mirror what `fab init`/scaffold writes, minimal).
  - `fab/project/constitution.md` (one-paragraph stub — preflight requires it).
  - `fab/.fab-version` containing `$version`.
  - Whatever a demo needs beyond that: for the seed demo, one change folder created with the pass's own build (`fab change new --slug demo-change --change-id dm01` run inside the rig env during fixture setup, so the change's `.status.yaml` is produced by the same build that the demo exercises; then `fab change switch`). Fixture setup output goes to stderr/`/dev/null`, never into the transcript. Date-dependent folder names (`YYMMDD-`) are acceptable but if the transcript must be byte-stable across days, the demo uses `fab resolve --id` (the fixed `dm01`) rather than printing the folder name — apply decides the exact seed lines.
  - An initial commit of the fixture.
- The fixture is created **inside the rig env** (`env -i …`), not with the caller's environment.

#### Running a command (same as gig's `run_command`)

```bash
cd "$rig/work"
${timeout 10s|gtimeout 10s|(none)} env -i HOME="$rig/home" PATH="$rig/bin:$SYSTEM_PATH" \
  TERM="$DEMO_TERM" LANG="$DEMO_LANG" NO_COLOR=1 bash -c "$command" </dev/null
```

- stdout → `$rig/stdout`, stderr → `$rig/stderr`, exit code captured; a non-zero exit is transcript data and later commands still run.
- Timeout falls back to `gtimeout`, then to running without a limit (gig parity, tested).

#### Transcript format (the standard's shape, identical to gig)

Each non-comment line (`^[[:space:]]*(#|$)` skipped) of `docs/demos/<name>.demo` is one shell command:

```console
$ fab resolve --id
dm01
[exit 0]
$ fab status bogus-subcommand
[stderr]
Error: unknown command "bogus-subcommand" for "fab status"
…
[exit 2]
```

`$ <command>`, stdout (newline-terminated), `[stderr]` + stderr only when non-empty, `[exit N]`.

#### Report (stdout) and diagnostics (stderr)

Written files: `.demo/<name>-before.md`, `.demo/<name>-after.md`. On completion stdout prints:

```
./.demo/status-before.md (123 bytes)
./.demo/status-after.md (123 bytes)

### Before (ab2752e)

```console
…
```

### After (working tree)

```console
…
```
```

- Without `--before`: `Before was not produced. Use --before to compare with the base.`
- Before pass failed (worktree creation, rig prep, base build, transcript write): `Before was not produced: <reason>.` (e.g. `the base build failed`), After still printed, exit 0 if After succeeded. This is the "report a pass that could not run" obligation.
- After build failure → stderr `Could not build the working tree.`, exit 1.
- No `gh pr edit --attach` line ever (transcripts only).
- All progress lines (`Building fab from the working tree`, go build output, git worktree chatter) → stderr.

#### Before pass and cleanup (same as gig)

- Before builds from `git worktree add --detach "$scratch/base" -- "$commit"`, running the **same** `docs/demos/<name>.demo` from the current checkout (so a demo added in this PR can run against the base).
- `scratch="$(mktemp -d "${TMPDIR:-/tmp}/fab-demo.XXXXXXXX")"`; `trap cleanup EXIT` removes the worktree (`git worktree remove --force`) and `rm -rf "$scratch"`; `INT`/`TERM`/`HUP` traps exit 130/143/129.

### 2. `.gitignore`

Add `/.demo/` (root-anchored).

### 3. Seed demo: `docs/demos/status.demo`

Committed. Header comment then commands, e.g.:

```
# The demo change's ID, folder and stage, a status read, and a usage error.
fab resolve --id
fab resolve --folder
fab status get-base-branch dm01
fab preflight
fab dispatch resolve review -o yaml
fab status bogus-subcommand
```

Final command list is apply's call; it MUST include: a `fab resolve` read, a `fab status` read on the fixture change, `fab dispatch resolve` (exercises the fake gig), and one usage error (non-zero exit with stderr). Name `status` is the working choice. The seed must produce a stable transcript (no timestamps/random IDs that differ between Before and After on the same day) so a no-op diff shows identical sections.

### 4. Go tests driving the script

New test file in the `src/go/fab-kit` module (so `just test` runs it) — working location `src/go/fab-kit/cmd/fab/demo_test.go` (the shim package; the demo exercises the shim). Modelled on gig's `src/cmd/gig/demo_test.go`:

- **Fixture repos**: like gig's `demoFixture`, a temp git repo containing a copy of `scripts/demo.sh` plus a *tiny* fake source layout so builds are fast: `src/kit/VERSION`, a minimal `src/kit/` tree, `src/go/fab/go.mod` + `cmd/fab/main.go` (prints `fixture fab-go <args>`), `src/go/fab-kit/go.mod` + `cmd/fab/main.go` and `cmd/fab-kit/main.go`. The fixture shim's `main.go` can be trivial (it need not do real version resolution) — tests that need real shim resolution use the real repo (see seed test).
- **Caller isolation**: `runDemo` sets `HOME` to a temp dir, PATH from a controlled `demoPath` (symlinks to `bash`, `git`, `go`, `env`, `timeout`, coreutils…), passes through `GOCACHE`/`GOMODCACHE` from `go env`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`; captures stdout/stderr/exit separately with a context timeout.
- **Cases** (mirror gig's list minus recording ones):
  - `TestDemoUsage`: no name, two names, unknown flag, unknown demo (+ `Available demos:` listing) → exit 2, empty stdout, `Usage:` on stderr.
  - `TestDemoTranscript`: comment/blank skipping, stdout/stderr/exit separation, stdin is `/dev/null` (`read -r line || echo EOF`), file written to `.demo/x-after.md`, report contains `Before was not produced` and `### After (working tree)`.
  - `TestDemoTranscriptWithoutTimeout`: `timeout`/`gtimeout` removed from PATH still works.
  - `TestDemoRigIsolation` + environment check: caller HOME sentinel files and caller env vars (e.g. `FAKE_API_KEY`) never reach the transcript; `env` dump shows only HOME/PATH/TERM/LANG/NO_COLOR plus shell-derived vars; HOME is the rig's; the fake gig answers.
  - Scratch cleanup: no `fab-demo.*` left in `TMPDIR` after success and after failure.
  - `TestDemoBefore`: bare `--before` (merge base with `main` fallback — `fab` absent from test PATH) and `--before <ref>` → `### Before (<short-sha>)` with the base tree's output; no leftover worktrees (`git worktree list`).
  - `TestDemoBeforeBuildFailure`: base commit with a broken Go file → `Before was not produced: the base build failed.`, After printed, exit 0.
  - `TestDemoBeforeRejectsOptionAsRef`: `--before -x` → exit 2.
  - `TestDemoAfterBuildFailure`: broken working tree → exit 1, `Could not build the working tree.` on stderr.
  - **Seed test** (`TestDemoSeedStatus`, gig's `TestDemoSeedRoster` analogue): runs the real repo's `scripts/demo.sh status` (After only — real build of all three binaries + kit install into the rig), asserts the transcript contains the expected `fab resolve --id` → `dm01`, the `fab dispatch resolve` answer from the fake gig, and the usage error's `[exit 2]`. Must not leave `.demo/` changes in the real repo's tree, or preserves/restores any pre-existing transcript (gig's `preserveDemoTranscript`). May be skipped under `-short` if slow.
- Tests must not use the real gig — the fab-kit module's test setup already isolates PATH where `gigtest` is used; the demo tests build their own PATH so the real gig is never reachable.

### 5. Docs: `fab/project/context.md`

Add a `## Commands` section (fab-kit's context.md currently has none) carrying:

- `just build`, `just test`, `just install`, `just demo <name> [--before [<ref>]]` one-liners.
- A **PR evidence** paragraph: committed `docs/demos/<name>.demo` command lists produce text transcripts (the only medium fab-kit uses — no screenshots/recordings, since fab-kit's observable surface is CLI text); each pass builds `fab`, `fab-kit`, `fab-go` from its tree and installs fab-go + `src/kit/` into a temporary HOME's `.fab-kit/local-versions/<VERSION>/`, runs in a generated fixture project with a fake `gig`, under `env -i`; `--before` runs the same demo against the merge-base build in a detached worktree; output goes to the gitignored `.demo/` and the recipe prints a paste-ready PR block. No extra tools to install beyond `go`, `git`, `just`.
- The **"The diff… → Evidence" table**:

| The diff… | Evidence |
|---|---|
| Changes what a `fab`, `fab-go` or `fab-kit` command prints — stdout, stderr, exit codes, help | Add or reuse a `docs/demos/<name>.demo` and run `just demo <name> --before`; paste the block. |
| Changes files a command writes (`.status.yaml`, `fab/project/*`, deployed skills, `.gitignore` manifests) | A demo whose commands run the writer and then `cat`/`ls` the result on the fixture; `just demo <name> --before`. |
| Changes kit content consumed by a command (templates, scaffold, migrations read by `fab`) | A demo that runs the consuming command (e.g. `fab sync`, `fab init`) on the fixture; `just demo <name> --before`. |
| Changes only skill prose in `src/kit/skills/` | Uncapturable surface: it changes agent behavior, which no deterministic transcript shows. Write `No evidence: skill-prose-only change (agent behavior, not capturable by a transcript)` and state the validation performed (e.g. which skill runs were exercised, `fab sync` + tests). |
| Has no observable effect (docs, memory/specs, refactor, tests only) | Write `No evidence: <reason>` and the validation performed (tests/commands run). |

The skill-prose row is the repo-named uncapturable surface the standard allows. If a skill change also changes CLI output (e.g. a `_cli-*.md` change paired with a Go change), the CLI part still needs a transcript.

### 6. Memory: `docs/memory/distribution/pr-evidence.md` (new)

Present-truth memory file in fab-kit's memory format (frontmatter `description:`; `# PR Evidence Tooling`; Overview; Requirements with scenarios; Design Decisions with *Introduced by*: 261205-zcjj-pr-evidence-demo-recipe), describing what was built: the recipe interface, demo input format, rig (temp HOME, three binaries + kit into local-versions, fixture project, fake gig, absent CLIs, env -i, NO_COLOR, timeout), Before/After resolution, report format, failure reporting, cleanup, Go tests, the seed demo, and the evidence table's skill-prose carve-out. Design decisions: transcripts only (no VHS) and why; rig installs into a temp HOME's local-versions rather than `FAKE_KIT_PATH`/`FAB_KIT_PATH` override (exercises the real shim resolution path); fixture generated by the script rather than committed (tracks each pass's own scaffold/build); fake gig JSON envelope. Regenerate `docs/memory/distribution/index.md` via `fab docs-index` (it's a generated index) and add a `docs/memory/distribution/log.md` entry if that's the domain convention.

### 7. This PR's own evidence

The PR body (written at ship by `/git-pr`) should carry the output of the new recipe where applicable: run `just demo status --before` (Before = merge base, which has no recipe of its own but the script runs from the current checkout and builds the base's binaries — so the seed demo produces Before and After transcripts; they should be identical because this change does not alter any `fab` command output) and paste the block. The change's own observable surface is the new `just demo` dev recipe; state that fab's CLI output is unchanged (identical Before/After shows that).

## Affected Memory

- `distribution/pr-evidence`: (new) The `just demo` PR-evidence recipe — inputs, isolated rig, Before/After builds, report format, Go tests, evidence table incl. the skill-prose uncapturable surface.

## Impact

- **New files**: `scripts/demo.sh`, `docs/demos/status.demo`, `src/go/fab-kit/cmd/fab/demo_test.go` (location tentative), `docs/memory/distribution/pr-evidence.md`.
- **Modified**: `justfile` (new `demo` recipe), `.gitignore` (`/.demo/`), `fab/project/context.md` (new `## Commands` section with usage + evidence table), `docs/memory/distribution/index.md` (regenerated), possibly `docs/memory/distribution/log.md`.
- **No changes** to any Go source under `src/go/` (non-test), to `src/kit/` (no deployed-content change, so Principle V's citation rule is untouched), or to `fab/project/constitution.md`.
- **Test runtime**: the seed test builds three real binaries — acceptable with warm GOCACHE; gate on `testing.Short()` if needed.
- **Dependencies**: only `bash`, `git`, `go`, `just`, coreutils (`timeout` optional). No `rsync`, no `vhs`. Constitution I (single-binary deps) satisfied.
- **Config files in fixture**: must stay compatible with both the merge-base build and the working-tree build (minimal config keeps this true).

## Open Questions

- Does `fab-go`'s config loader or `fab status`/`fab preflight` require any `config.yaml` field beyond `project.name` (e.g. `source_paths`)? Apply should mirror the scaffold's minimal config.
- Does the shim honour `~/.fab-kit/config.yaml` / `~/.config/fab-kit/config.yaml` absence silently? (Expected yes; the rig HOME has neither.)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | No constitution change; the standard binds via the existing Toolkit Standards article | Stated by user; constitution text confirms the article binds all published standards | S:95 R:90 A:95 D:95 |
| 2 | Certain | Transcripts only — no VHS/.tape support, no `gh pr edit --attach` line | Stated by user ("Transcripts only, no VHS") | S:95 R:85 A:90 D:95 |
| 3 | Certain | Logic in `scripts/demo.sh` behind a `just demo *args` recipe; inputs `docs/demos/<name>.demo`; output gitignored `.demo/` | Stated by user and matches the standard and gig | S:95 R:85 A:95 D:95 |
| 4 | Certain | Bare `--before` = merge base with `fab resolve --base-branch`, fallback `origin/main`, then `main`; `--before <ref>` uses the ref | Stated by user; identical to gig's resolve_before | S:95 R:85 A:95 D:95 |
| 5 | Certain | Rig: temp HOME, `env -i` with HOME/PATH/TERM/LANG, NO_COLOR=1, per-command timeout (10s, timeout→gtimeout→none), separate stdout/stderr/exit in the `$`/`[stderr]`/`[exit N]` shape | Stated by user; gig values adopted | S:90 R:85 A:90 D:90 |
| 6 | Certain | Report: files with byte sizes, `### Before (<short-sha>)` / `### After (working tree)` blocks, failed passes reported not omitted; report stdout, diagnostics stderr | Stated by user and required by the standard | S:95 R:85 A:95 D:95 |
| 7 | Confident | Each pass builds fab (shim, src/go/fab-kit/cmd/fab), fab-kit (cmd/fab-kit) and fab-go (src/go/fab/cmd/fab) with `-X main.version=$(cat src/kit/VERSION)`, installs fab-go + `cp -a src/kit/` into `$HOME/.fab-kit/local-versions/<VERSION>/`, and the fixture's `fab/.fab-version` stamps the same VERSION | User specified the layout; build commands and ldflags mirror the justfile's build-target/install recipes; cache.go confirms local-versions priority | S:85 R:80 A:85 D:80 |
| 8 | Confident | Fake gig emits the schema-1 JSON envelope for `gig who <role> … --json` (role echoed), other calls print `fake gig: <args>` | User said "canned YAML", but fab's gig adapter requests `--json` (gig.go); the intent — offline `fab dispatch resolve` — needs the format fab actually parses | S:70 R:85 A:85 D:75 |
| 9 | Confident | Fixture project is generated by the script inside the rig env (git init with fixed identity/dates, minimal config.yaml + constitution.md + .fab-version, one change `dm01` created by the pass's own build), not committed | User: "fixture project created by the rig"; creating the change with the pass's build keeps .status.yaml compatible with that build | S:80 R:80 A:75 D:70 |
| 10 | Confident | Other external CLIs (claude, codex, rk, wt, gh, tmux) are simply absent from the rig PATH; fakes added only when a demo needs one | User: "absent or faked"; absence is the simpler default and `/usr/bin:/bin` normally holds none | S:75 R:90 A:80 D:75 |
| 11 | Confident | Seed demo named `status`, covering `fab resolve`, a `fab status` read, `fab dispatch resolve` (fake gig), and a usage error; exact lines chosen at apply | User gave "e.g." list; name and exact commands are cheap to change | S:75 R:95 A:75 D:65 |
| 12 | Confident | context.md gets a new `## Commands` section with usage, PR-evidence paragraph and the 5-row "The diff… → Evidence" table including the skill-prose `No evidence:` row | User specified content; table rows extrapolated from fab-kit's surfaces following gig's table | S:85 R:90 A:80 D:75 |
| 13 | Confident | Go tests mirror gig's demo_test.go case list (usage, transcript, no-timeout, isolation/env, cleanup, before/ref, base build failure, option-as-ref, after build failure, real-repo seed test) using a tiny fake-source fixture repo | User: "Go tests that drive the script", modelled on gig's | S:85 R:85 A:80 D:75 |
| 14 | Tentative | Test file lives at `src/go/fab-kit/cmd/fab/demo_test.go` (fab-kit module, so `just test` runs it) | No fab-kit convention for repo-script tests; shim package is the closest owner; easy to move | S:50 R:90 A:60 D:50 |
| 15 | Confident | Memory file `docs/memory/distribution/pr-evidence.md` (new), modelled on gig's cli/pr-evidence.md; distribution index regenerated via `fab docs-index` | User named the path; index is generated | S:90 R:90 A:85 D:85 |
| 16 | Confident | This PR's body pastes `just demo status --before` output (expected identical Before/After, since no fab command output changes) as its evidence | User: "Before/After evidence from the new recipe where applicable"; the recipe can run the base build from the current checkout's demo inputs | S:75 R:90 A:75 D:70 |

16 assumptions (6 certain, 9 confident, 1 tentative, 0 unresolved).
