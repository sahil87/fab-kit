---
type: memory
description: "The just demo recipe for Fab PR evidence, covering command lists, isolated Before and After builds, transcript publication, failures, regression tests, and how /git-pr consumes it at ship."
---
# PR Evidence Tooling

**Domain**: distribution

## Overview

`just demo <name> [--before [<ref>]]` generates terminal transcripts for PRs that change observable Fab behavior. It runs a command list against the working tree and, optionally, a baseline build.

## Requirements

### Invocation and inputs

The recipe requires `go`, `git`, and `just`. It uses `[positional-arguments]` to pass the original argument vector to `./scripts/demo.sh "$@"`. The script locates the checkout from its own path. It reads one shell command per line from `docs/demos/<name>.demo`, skipping blank lines and lines whose first non-whitespace character is `#`.

Demo names match `^[A-Za-z0-9][A-Za-z0-9._-]*$`. Invalid arguments print the usage on stderr and exit 2 with empty stdout. An unknown demo also lists available names on stderr.

### Before and After builds

After builds from the working tree. `--before <ref>` resolves an explicit ref to a commit. Bare `--before` uses the merge base of `HEAD` with the branch reported by the caller's `fab resolve --base-branch`. If that branch has a tracking ref, `refs/remotes/origin/<branch>` takes precedence. If the branch lookup or merge-base calculation fails, the script tries `refs/remotes/origin/main`, then `refs/heads/main`.

Before builds from a temporary detached worktree and uses the same demo inputs as After. An unresolved baseline is an error on stderr and exits 1 before the passes run.

### Isolated command execution

Each pass builds `fab`, `fab-kit`, and `fab-go` with `CGO_ENABLED=0` and the source tree's `src/kit/VERSION` stamped into the binaries. The rig places `fab` and `fab-kit` in its `bin/` and installs `fab-go` and the kit under the temporary home's `.fab-kit/local-versions/<VERSION>/`. The builds reuse Go's build and module caches and direct telemetry to the scratch directory.

The script generates a fixture Git project on `main` with a fixed commit identity and date, minimal Fab configuration and constitution, and a `fab/.fab-version` pinned to the pass's build. That build creates and activates change `dm01`. Fixture setup uses the rig's environment and isolated Git configuration.

The rig's fake `gig` answers `gig who <role> … --json` with a schema-1 envelope naming the requested role. Other calls print `fake gig: <args>`. The rig shadows `claude`, `codex`, `hexokit`, `wt`, `gh`, and `tmux` with stubs that report unavailability on stderr and exit 127.

Each command runs via `bash -c` in the fixture, with stdin from `/dev/null`. `env -i` supplies the rig's `HOME` and `PATH`, `TERM=xterm-256color`, `LANG=C.UTF-8`, `NO_COLOR=1`, and `DO_NOT_TRACK=1`. Fixture setup's `env -i` carries `DO_NOT_TRACK=1` too. Rig builds carry no release stamp, so a current tree's binaries record no usage on their own. The variable covers the Before pass, which can build a tree from before the stamp existed: there it keeps the build from recording and from printing the usage library's one-time notice. The pinned environment in `demo_test.go` carries the same variable. The PATH searches the rig's `bin/` before `/usr/bin:/bin`. The script applies `timeout -k 1s 10s` or `gtimeout -k 1s 10s` when available, and runs directly when both timers are absent. It captures stdout, stderr, and the exit code separately. A command's nonzero exit goes into the transcript and later commands still run.

### Publication, reports, and failures

Each transcript contains `$ <command>`, any stdout, a `[stderr]` section when stderr is present, and `[exit N]`. Each nonempty stream ends on a newline. The script writes private transcripts in scratch and publishes them as `.demo/<name>-before.md` and `.demo/<name>-after.md`. Each publication copies to a short, unique staging filename in the gitignored `.demo/` and atomically renames it to the destination.

The stdout report lists each produced path and byte count, followed by `### Before (<short-sha>)` when available and `### After (working tree)`. It renders sections and counts from the invocation's private transcripts so overlapping runs retain their own evidence. Each `console` fence has at least three backticks and exceeds the longest backtick run in its transcript. Progress and diagnostics go to stderr.

When comparison is omitted, the report explains how to request Before. A resolved Before pass that fails to prepare, build, or publish is reported with a reason. After still runs, and a successful After yields exit 0. A failed working-tree build exits 1 and reports the failure on stderr. Exit traps remove temporary files, rig directories, and the detached worktree. INT, TERM, and HUP exit with 130, 143, and 129 respectively.

#### Scenario: The baseline fails to build

- **GIVEN** the baseline ref resolves and the working tree builds
- **WHEN** the baseline build fails
- **THEN** the report says `Before was not produced: the base build failed.`, includes After, and exits 0

### Seed demo and tests

The `status` demo runs `fab resolve --id`, `fab status current-stage dm01`, and `fab dispatch resolve review -o yaml`, then invokes `fab status current-stage` without its required operand to show a usage error. Its transcript is byte-stable across repeated runs on the same build.

`src/go/fab-kit/cmd/fab/demo_test.go` drives the recipe through fixture repositories. It covers argument forwarding, baseline selection and build failures, capture and timeouts, isolation and cleanup, fence sizing, concurrent reports, and publication of long filenames. The seed test builds from a disposable copy of the repository sources, so its output stays outside the checkout's `.demo/`.

### Evidence by change type

The `fab/project/context.md` evidence table maps CLI behavior and kit content consumed by commands to fixture demos. PRs that only change prose in `src/kit/skills/` state `No evidence: <reason>` and describe how the agent behavior was validated. That behavior is outside the surface of a deterministic CLI transcript.

### Consumption by `/git-pr`

`/git-pr` Step 3b-bis drives this recipe at ship through the shared interface: `just demo <name> --before <merge-base SHA>` for each demo that covers a changed surface. It reads this repository's evidence table in `fab/project/context.md` to choose demos, and pastes the printed Markdown block into the PR body verbatim. It uploads only the files named by the printed attach line that resolve under `.demo/`. See [Execution Skills](/pipeline/execution-skills.md) for the full evidence step.

## Design Decisions

### Local version installation in the temporary home

**Decision**: Install each pass's engine and kit in the rig's local version cache and pin the fixture to that version.

**Why**: The demo exercises the same shim resolution path as `just install` and keeps the author's cache isolated.

**Rejected**: `FAB_KIT_PATH` overrides kit content only and bypasses the shim's kit lookup.

*Introduced by*: 261205-zcjj-pr-evidence-demo-recipe

### Fixture generation per pass

**Decision**: Generate the fixture project and create its demo change with the pass's own build.

**Why**: Each pass uses a change and status file that match the build reading them.

**Rejected**: A committed fixture under `docs/demos/` fixes the status schema to one build and can drift from the scaffold.

*Introduced by*: 261205-zcjj-pr-evidence-demo-recipe

### The rig's environment disables usage telemetry

**Decision**: Both of the rig's `env -i` environments set `DO_NOT_TRACK=1`.

**Why**: Rig binaries carry the release version from `src/kit/VERSION` and no release stamp, so a current tree's rig build records nothing. The Before pass builds whatever ref it is given, and a tree from before the release stamp counts that version as a release. The variable keeps `just demo` from recording or sending from a throwaway home on any tree it builds, and from printing the one-time notice into a developer's terminal during fixture setup.

**Rejected**: Stamping rig builds with a development version, which would change the version strings the transcripts show.

*Introduced by*: 261206-75px-shared-telemetry-ping; *Updated by*: 261207-telemetry-v2 (off-pipeline, PR #764)
