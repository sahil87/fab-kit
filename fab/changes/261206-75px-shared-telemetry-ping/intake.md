# Intake: Shared Telemetry Ping

**Change**: 261206-75px-shared-telemetry-ping
**Created**: 2026-12-06

## Origin

> Adopted from the branch `telemetry-ping` (no PR yet; the branch was renamed to the change name on adoption). The code was authored off-pipeline and is being brought in via `/fab-adopt`.

The work was requested as one-shot instructions: add the HexoKit toolkit's shared telemetry ping to fab-kit, decide which binary sends it, make no other behavior change, cover it with tests through the tool's own wiring, add a README note, and take the change through this repo's pipeline to an open PR. The requester confirmed the facts below in advance and was not available for the intake checkpoint, so the confirmation step ran against the written request.

Facts given by the requester:

- Every tool in the HexoKit toolkit reports, at most once per UTC day it is used, that it ran: its name, version, the machine's OS and CPU type, how it was installed, and a random ID shared by the tools on that machine. The public numbers are at <https://telemetry.hexokit.com>.
- The rules live in one Go library that each tool imports: `github.com/sahil87/shll/src/telemetry` at `v0.1.0` (standard library only, `go 1.21`). A CLI calls `telemetry.Start(tool, version, os.Args[1:])` first and `Wait()` last.
- The library decides everything else: one ping per day; nothing from a development build (version not `x.y.z`), when `CI` is set, when `DO_NOT_TRACK` is set to anything but `0`, or after `shll telemetry disable`; nothing until 24 hours after a one-time notice (stderr, terminal only); nothing for housekeeping invocations (`shell-init`, `completion`, `__complete`, `help-dump`, `help`, `version`, `update`, any `--help`/`-h`/`--version`). It never prints otherwise and never returns an error.
- The collector knows this tool by exactly one name, `fab-kit`.
- Tests import `telemetrytest` from test files only; `telemetrytest.Isolate` is the only way to move the endpoint.
- A release is what turns telemetry on for real users, and it is out of scope here.

## Why

The toolkit's public usage numbers need fab-kit in them, and the rules for what is sent are a privacy promise that has to read the same in all eight tools. That is why the rules are one shared library with no dependencies outside the standard library: fab-kit does not restate them, it calls them. What fab-kit has to decide is only what the library cannot know: which of its three binaries is "the tool" for one use, which version that binary reports, and which invocations are a person or an agent working as opposed to another program poking at fab.

Without this change fab-kit is missing from the toolkit's numbers. With a careless version of it, one `fab` command could send from two binaries, a ping started in the router would die at the hand-off, or every `wt create` in a repo that has nothing to do with fab would count as fab use.

### Which binary sends

fab-kit ships three binaries (confirmed from the code):

| Binary | Source | Role |
|---|---|---|
| `fab` | `src/go/fab-kit/cmd/fab` | Router installed by Homebrew. Resolves the project's pinned kit version and hands off. |
| `fab-kit` | `src/go/fab-kit/cmd/fab-kit` | Manager installed by Homebrew: `init`, `upgrade-repo`, `sync`, `update`, `doctor`, `migrations-status`. |
| `fab-go` | `src/go/fab/cmd/fab` | Runtime, one copy per kit version under `~/.fab-kit/versions/<version>/`. Every workflow command. |

The router hands off with `syscall.Exec` in both `execFabKit` and `execFabGo`. That replaces the process image: nothing after the hand-off runs in the router, and a goroutine started before it dies with it. The router also answers `--version`, `-v`, `--help`, `-h`, `help` and a bare `fab` itself.

Decision: **the runtime (`fab-go`) and the manager (`fab-kit`) send. The router never does.**

- The ping has to come from a process that lives to the end of the command, so it can run beside the command and get its moment at exit. The two processes that do are the ones the router execs into. A router that sent would have to block every first-of-the-day command before it starts, for up to 300 ms, and again every 15 minutes while the collector is unreachable.
- One use of `fab` lands in exactly one of the two, because the router execs into one of them. Both send as tool `fab-kit`, and the library keeps one sent-today marker per tool name (`~/.local/state/shll/telemetry/fab-kit.json`), so whichever runs first that day is the day's ping and the other stays quiet. When the manager runs the runtime as a child (`fab init`, `fab upgrade-repo`), the library's reservation under a file lock holds the second one back even while the first request is still on the wire.
- The manager sends too because people and tools run its commands directly (`fab sync` is every worktree's init, `fab doctor`, `fab upgrade-repo`), and a day with only those is still a day of use. It is also the one sender a project pinned to an older kit has, since cached runtimes from before this change do not contain the sender. That gap is accepted.

Version reported: **each binary's own `main.version`**, stamped at build from `src/kit/VERSION`. For the runtime that is the kit version the project pins, which is the code that actually ran the command; the Homebrew version of the router may be newer and is not what executed. For the manager it is the version Homebrew installed. A release stamps all three from one `VERSION`, so they agree whenever a project's pin matches the installed formula.

### What is not counted

fab is run constantly by other programs (`fab log command`, `fab preflight`, `fab resolve`, pane and dispatch plumbing, `fab sync` as worktree init). Those are how a person or an agent driving a change shows up, so frequency alone excludes nothing. fab-kit registers no agent-harness hooks any more (the `fab hook` family was removed in 2.14.0), so there is no session-start or per-prompt invocation to exclude.

Excluded, beyond the library's housekeeping list:

- **`fab sync` outside a fab-managed repo.** `wt` runs `fab sync` as the default init of every worktree it creates, in any repo. Outside a fab-managed repo that does nothing and ends in exit 3 (`ExitNotManaged`), which `wt` treats as "not applicable". It is another program probing, not use. `fab sync` inside a managed repo counts, and so does a repo whose `fab/.fab-version` cannot be read.

Router-only invocations (`fab`, `fab -v`, `fab --version`, `fab --help`, `fab help`) never reach a binary that sends.

### Cost

On a day already reported, `Start` reads two small local files and returns. Measured in-process at about 10 µs per invocation (`BenchmarkRunCountedAlreadySentToday`). Linking `net/http` and `crypto/tls` into the runtime, which did not use them before, adds about 0.2 ms to process start (median 1.76 ms to 1.97 ms for `fab-go --version` over 400 runs) and about 5.2 MB to the binary (linux/amd64, 8.53 MB to 13.72 MB). The manager and the router already link `net/http` for kit downloads, so the manager grows by 78 KB and the router does not change. The requester asked for these numbers; they are acceptable for a binary that already spends about 2 ms starting.

### Constitution and standards

Read in full: `fab/project/constitution.md`, `code-quality.md`, `code-review.md`, and the toolkit's `config-home`, `readme-extraction` and `pr-evidence` standards. No rule is violated, so nothing is amended.

- **Principle I (Pure Prompt Play)** governs the workflow logic that lives in skills and scripts, and limits external *tool* dependencies to single-binary utilities. The Go binaries already depend on Go modules (`cobra`, `yaml.v3`) that are compiled in. The telemetry module is one more compiled-in dependency with no dependencies of its own; a user installs nothing extra.
- **Principle V (Portability)** governs where kit content lives and what the kit may assume about a host project. It does not restrict the binaries to `~/.fab-kit/`; the runtime already keeps `~/.config/fab-kit/config.yaml`.
- **`config-home`** governs where a tool keeps its own configuration, and names fab-kit's `~/.fab-kit/` as the documented exception. The sender's files are not fab-kit configuration: `~/.config/shll/telemetry.json` (install ID and opt-out) and the send markers under `~/.local/state/shll/telemetry/` belong to the shared sender, are written by its code, and no fab command reads them to decide what it does. The config file's path is fixed under `$HOME/.config/shll/` and the state directory holds only droppable files, which is what the standard asks of each.
- **Why a new dependency at all**: the telemetry rules must be identical in all eight tools and are a privacy promise, so they are one shared, dependency-free library instead of eight copies.

## What Changes

### Runtime (`src/go/fab/cmd/fab`)

- New `telemetry.go`: `runCounted(args, command) int` starts the ping as tool `fab-kit` with `main.version`, runs the command, waits, and returns the command's exit code. `exit(code)` waits and then calls `os.Exit` (behind an `exitProcess` seam).
- `main` calls `os.Exit(runCounted(args, func() int { return run(args, os.Stdout, os.Stderr) }))`.
- The five in-handler `os.Exit` calls (`memory_index.go` exit 1 and 2, `pane_open.go` exit 3) go through `exit`, so those endings wait too. Exit codes are unchanged.
- `go.mod` requires `github.com/sahil87/shll/src/telemetry v0.1.0`.

### Manager (`src/go/fab-kit/cmd/fab-kit`, `src/go/fab-kit/internal`)

- New `telemetry.go`: the same `runCounted` and `exit`, plus `counted(args)`, which returns false for `sync` when `internal.ResolveConfig()` finds no managed repo.
- `main` becomes `os.Exit(runCounted(os.Args[1:], execute))`; `execute` is the old body returning 0 or 1.
- `doctor` ends through `exit(failures)`.
- `internal/exit.go` adds `BeforeExit`, a hook `runCounted` points at the ping's `Wait`. `RequireManagedRepo` calls it before exiting 3, and `versionGuard` calls it before the re-exec that replaces the process after an auto-update. Those are the two endings inside `internal` that never return to `main`.
- `go.mod` requires the same module.

### Router (`src/go/fab-kit/cmd/fab`)

- No code change. A test (`telemetry_test.go`) fails if the router's package or `internal` ever imports the sender, since `internal` is linked into the router.

### Demo rig (`scripts/demo.sh`)

- The rig's two `env -i` environments gain `DO_NOT_TRACK=1`. The rig builds binaries stamped with the real `VERSION` and runs them in a throwaway home; with this they never report and never print the one-time notice into a developer's terminal during `just demo`. The pinned environment in `demo_test.go` gains the same variable.

### Tests

Through each binary's own `runCounted`, against a local `httptest` server via `telemetrytest.Isolate`:

- a release version pings once per day, as tool `fab-kit` with that binary's version; a second run the same day sends nothing; the next day sends again;
- `DO_NOT_TRACK=1`, `CI`, and development versions send nothing;
- housekeeping invocations send nothing, driven through the real command tree with output and exit code compared against a plain run;
- the runtime sends nothing after the manager reported that day, or while the manager's ping is in flight, and the manager sends nothing after the runtime reported;
- `fab sync` outside a managed repo is not counted, inside one it is;
- `exit` and `internal.BeforeExit` wait for the ping before the process ends;
- the router links no sender.

### README

- New `## Telemetry` section above `## Development` (inside the slice hexokit.com pulls): what is sent, that `shll telemetry disable` or `DO_NOT_TRACK=1` turns it off, and absolute links to <https://telemetry.hexokit.com> and the contract.

No telemetry text is added to deployed kit content (`src/kit/`).

## Affected Memory

- `distribution/kit-architecture`: (modify) which binaries report usage and why the router does not, the version each reports, the one uncounted invocation, and the rule that every process ending waits for the ping (`runCounted`, `exit`, `internal.BeforeExit`)
- `distribution/pr-evidence`: (modify) the demo rig's environment now carries `DO_NOT_TRACK=1`

## Impact

- Go: 2 new source files and 1 new hook file, 8 edited source files, 3 new test files and 3 edited test files across both modules; one new module dependency in each `go.mod`.
- Binaries: `fab-go` +5.2 MB (linux/amd64 8,529,445 to 13,724,634 bytes; darwin/arm64 8,054,834 to 12,997,122), `fab-kit` +78 KB (11,224,072 to 11,302,250; darwin/arm64 10,676,242 to 10,748,466), `fab` unchanged (+24 bytes on linux/amd64, 0 on darwin/arm64).
- Files written at run time on a user's machine, by the sender: `~/.config/shll/telemetry.json` and `~/.local/state/shll/telemetry/{fab-kit.json,notice.json}` with their `.lock` siblings.
- No command's stdout, help, or exit code changes. The only new terminal output is the library's one-time notice on stderr, shown once per machine by whichever toolkit tool runs first.
- Nothing is sent until a release is cut, and never from CI.

## Open Questions

- The library derives "how it was installed" from the running executable's path (`/Cellar/` means `brew`). The runtime runs from `~/.fab-kit/versions/`, so a Homebrew user's runtime pings report `other`; only manager pings report `brew`. v0.1.0 offers no way for a caller to name the installed binary. Fixing it belongs in the library.
  <!-- assumed: runtime pings report channel `other` on Homebrew installs — the library reads the running executable's path and offers no override in v0.1.0 -->
- `just build` and `just install` stamp local builds with `src/kit/VERSION`, so the sender sees a contributor's local build as a release. Contributors who do not want to be counted set `DO_NOT_TRACK=1` or run `shll telemetry disable`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `github.com/sahil87/shll/src/telemetry` v0.1.0 as is, tool name `fab-kit`, no payload or endpoint changes | Stated by the requester and enforced by the library (compiled-in endpoint, closed tool list) | S:95 R:85 A:95 D:95 |
| 2 | Confident | The runtime and the manager send; the router never does | The router execs away, so only the exec'd process lives to the end of the command; the requester set that as the criterion | S:80 R:75 A:80 D:70 |
| 3 | Confident | Each binary reports its own `main.version`; for the runtime that is the project's pinned kit version | It is the code that ran; the requester asked for the version of the thing running and for the reasoning | S:70 R:80 A:75 D:60 |
| 4 | Confident | `fab sync` outside a fab-managed repo is the only invocation excluded beyond the library's housekeeping list | wt documents `fab sync` as its default init in every repo and treats exit 3 as not applicable; no hooks exist to exclude; the requester said to count when unsure | S:75 R:85 A:80 D:70 |
| 5 | Confident | No constitution amendment: Principles I and V and the config-home standard do not cover a compiled-in module or the shared sender's files | Read in full; the Go binaries already use modules and already write under `~/.config/` | S:75 R:80 A:80 D:75 |
| 6 | Confident | The demo rig sets `DO_NOT_TRACK=1` | Rig builds carry a release stamp; without it `just demo` in a terminal prints the one-time notice during fixture setup | S:55 R:90 A:80 D:70 |
| 7 | Confident | Accept the runtime's 5.2 MB growth and 0.2 ms start cost | The library needs `net/http`; the alternative is a router that blocks before every first command | S:65 R:70 A:65 D:60 |
| 8 | Tentative | Runtime pings report install channel `other` on Homebrew installs until the library can be told which binary was installed | Cannot be fixed here without changing the payload rules; raised as an open question for the library | S:50 R:60 A:35 D:40 |

8 assumptions (1 certain, 6 confident, 1 tentative, 0 unresolved).
