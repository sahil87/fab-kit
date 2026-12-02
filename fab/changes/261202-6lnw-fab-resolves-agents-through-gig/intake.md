# Intake: fab resolves and starts agents through gig

**Change**: 261202-6lnw-fab-resolves-agents-through-gig
**Created**: 2026-12-02

## Origin

> Execute step F1 (fab resolves and starts agents through gig) of the plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md. Read the whole plan first (Decisions and Rules bind you), then implement only the F1 Brief.

Started as a one-shot `/fab-new` that points at an operator plan in the gig repo. The plan is committed on gig's `main` (`768ddc1`), as Rule 1 requires. Its **Decisions** table, **Reference: the contracts** section and **Rules for the operator** bind this change. Only the **F1 Brief** is in scope. G1–G5, S1, H1, H2 and F2 belong to other repos or later fab-kit steps.

Checked at intake (plan Rule 4, R1 gate): `gig` v0.2.0 is installed at `/home/linuxbrew/.linuxbrew/bin/gig`, and `gig who --json` prints a `schema: 1` envelope on this machine. The installed `fab` is 2.31.1.

Six questions were asked and answered at intake. The first two:
1. **`operator` role.** The Brief lists four aliases (`default`, `doing`, `fast`, `hydrate`). hexokit still resolves its operator through `fab agent operator -o yaml` (`internal/operatorloop/runner.go` `launcherTier = "operator"`, `internal/fabconfig` `BuiltinTiers = [default doing fast operator review]`) until H1 lands. The user chose **alias `operator` → `session`** as a fifth one-release alias. Rejected: passing `operator` through to gig, where it would resolve as an unregistered role (`worker`) with a warning.
2. **Launch mechanism for dispatch and batch panes.** The user chose **fab composes gig's argv**: one `gig who … --json` per launch, then fab shell-quotes `result.command.start` / `result.command.run`, applies `result.env`, delivers the prompt per `result.command.prompt`, and keeps the existing `$SHELL -i -c` wrap. Rejected: running `gig start` or `gig run` as the worker command. That resolves the role twice (once for fab's mode ladder, once inside the worker), and the Brief says "launches the returned command".

Also answered: `fab agent presets|models --json` pass gig's envelope through unchanged (rejected: reshaping into fab's old arrays for hexokit until H2). The bare `fab agent --cli C` resolves as `session` (rejected: keeping the flags-only bypass). `--workers` and `-t` are kept as one-release compatibility until F2 (rejected: removing them now). The doctor dispatch probe moves to gig, while `fab config explain` and the spec text wait for F2 (rejected: rewriting `config explain` now).

## Why

1. **Problem.** fab-kit currently owns *how* to launch agents: `fab agent`, the `clis:` table, `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset` and `agent_presets`. hexokit owns *where* a preset applies (group and workspace presets in tmux options) and passes it to fab only as `FAB_AGENT_PRESET` on tabs it spawns. So `fab agent` typed in a shell you opened yourself ignores the group's preset. The gig plan moves the whole question ("which agent CLI, model and effort for this role, and how do I start it") into one tool, `gig`, which fab and hexokit both ask.
2. **If not done.** gig ships (R1) but nothing consults it. fab keeps its own resolver, the two answers drift, and H1 cannot remove `FAB_AGENT_PRESET`. The plan orders H1 after R2 for exactly this reason: once hexokit stops passing `FAB_AGENT_PRESET`, fab's dispatched workers follow a group's preset only if fab is already asking gig.
3. **Why this approach.** The plan's Decisions fix it: the gig CLI and its JSON are the only contract. fab maps its stages to gig roles and asks `gig who <role> --json`. It does not link gig code or read gig's files. Deleting fab's old keys and code is deliberately deferred to **F2**, so this step is additive and switches the source of truth. The old surfaces keep their shape for one release because hexokit still reads them.

## What Changes

### 1. A gig client inside fab (new internal package)

Add a small package, e.g. `src/go/fab/internal/gig`, that is the **only** code that calls `gig`:

- `Who(ctx, dir, role string, o Overrides) (Answer, error)` runs `gig who <role> [--preset P] [--cli C] [--model M] [--effort E] --json` with `cmd.Dir = dir` and parses the envelope. `Overrides` carries supplied-ness (cobra `Flag.Changed`) per field, so an explicitly empty `--model=` is forwarded as `--model=`.
- `CLIShow(ctx, dir, name)` runs `gig clis show <name> --json`. It is used only by `fab agent -t` (see §3).
- **Envelope types** (from the plan's Reference and from the installed gig 0.2.0):

  ```json
  { "schema": 1,
    "result": {
      "role": "review", "registered": true, "preset": "claude-codex",
      "cli": "codex", "model": "gpt-5.6-sol", "effort": "xhigh",
      "command": { "start": ["codex", "…"], "run": ["codex", "exec", "…"], "prompt": "stdin" },
      "env": {}, "can": { "run": true, "effort": ["low","medium","high","xhigh"], "resume": false, "native": false },
      "skill_prefix": "$" },
    "sources": [ { "layer": "flag", "set": {} }, { "layer": "hook", "name": "…", "detail": "…", "set": {…} },
                 { "layer": "config", "set": {…} }, { "layer": "repo", "path": "…", "set": {} },
                 { "layer": "preset", "name": "claude-codex", "set": { "cli": "codex" } },
                 { "layer": "cli", "name": "codex", "set": { "model": "…", "effort": "…" } } ],
    "warnings": [] }
  ```

  On failure with `--json`, gig prints `{ "schema": 1, "error": { "code": "usage" | "operational", "message": "…" } }` on stdout, the message on stderr, and exits 2 (usage) or 1 (operational, e.g. `unknown CLI "nope" (known: agy, claude, codex, kimi)`).
- **gig error → fab error.** A non-zero gig exit becomes a fab error carrying gig's `error.message`, e.g. `fab: gig: unknown CLI "nope" (known: agy, claude, codex, kimi)`. fab's exit code follows its own conventions (the existing operational-error path). It is not a silent fallback. A `schema` other than `1`, or unparseable JSON, is an operational error naming the gig version problem.
- **gig stderr warnings** (e.g. `warning: role "x" is not registered; resolving it as a worker`) and `result.warnings` are passed through to fab's stderr.
- **gig missing** (`exec.LookPath("gig")` fails): every role resolves to a built-in **fallback answer**, which is Claude Code with no model and no effort:
  - `start`: `claude --permission-mode bypassPermissions -n <basename of dir>`
  - `run`: `claude -p --permission-mode bypassPermissions`, `prompt: stdin`
  - `can: { run: true, native: true, resume: false }`, `skill_prefix: "/"`, `cli: claude`, empty model and effort, `preset: ""`.

  These argvs are fab's current claude templates with the `--model {model} --effort {effort}` pairs dropped. They match gig's shipped `claude` definition minus model and effort. Print **exactly one notice per process** on stderr: `fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)`. Guard it with a `sync.Once`.
- **Testability seam.** The gig binary is found via `PATH`, so tests put a fake `gig` script on a temporary `PATH`. The fake records its argv, cwd and stdin to a file and prints a canned envelope chosen by role or flags. No test calls the real gig or reads the real `~/.config/gig/`. This follows plan Rule 6.

### 2. Stage → role mapping and fab's role aliases

The fixed fab-owned stage→role map is replaced (still Go policy, not user-overridable):

| Stage | gig role |
|---|---|
| `intake` | `session` |
| `apply` | `worker` |
| `review-pr` | `worker` |
| `review` | `review` |
| `hydrate` | `worker` |
| `ship` | `quick` |

Selector resolution on `fab agent` and `fab resolve-agent` is **role first**, then stage. A selector that is not a stage passes through as a gig role name, and gig decides: an unregistered role warns and resolves as a worker. The one-release **aliases** map fab's old role names to gig roles:

| Old fab role | gig role |
|---|---|
| `default` | `session` |
| `operator` | `session` *(added at intake for hexokit; not in the Brief's list)* |
| `doing` | `worker` |
| `fast` | `quick` |
| `hydrate` | `worker` |

`review` is the same name on both sides. Using an alias prints nothing extra in F1 (aliases are removed in F2). The bare `fab agent` with no selector resolves `session`. The `role:` key in `-o yaml` now reports the **gig** role (e.g. `worker`), while `selector:` keeps what the user typed.

The existing drift-guard tests (`stagemodels_doc_test.go`, which mirrors the map into `docs/specs/stage-models.md`) must be updated or retargeted. Specs are human-curated (Constitution VI), so either the guard is narrowed to the new Go map, or the change records that the spec table is owned by F2's spec update. The guard must not silently pass on a stale spec.

### 3. `fab agent`

`fab agent [role|stage] [--cli C] [--model M] [--effort E] [--preset P] [--repo PATH] [-p|--print] [-t|--template] [--headless] [-o yaml] [-- args…]`:

- **Default (exec).** Replaces the process with `gig start <role> [--preset P] [--cli C] [--model M] [--effort E] [-- args…]` via `syscall.Exec` (the existing `execAgent` seam), with cwd = `--repo` if given, else the current directory. gig owns argv, env and the agent's own exec. When gig is missing, exec the fallback `start` argv directly (after the one notice), with passthrough args appended.
- **`--headless` without a print sink.** Previously a usage error. The Brief says "`fab agent --headless` uses `gig run`", so `fab agent [role] --headless [-- args]` now execs `gig run <role> …` with stdin inherited (the prompt comes from fab's stdin). With gig missing, it execs the fallback `run` argv, which reads stdin.
- **`-p/--print`.** Prints `result.command.start` (or `run` with `--headless`) as one shell-quoted line (each argv element through `shellquote.Single` when it needs quoting), `result.env` as `NAME="$REF"` prefixes, and passthrough args appended, quoted the same way.
- **`-o yaml`.** Keeps its **current key set and order** (hexokit's `parseFabAgentYAML` reads top-level `command` and `skill_prefix`; the native-dispatch skills read `cli`, `model`, `model_alias`, `effort` and `dispatch:` presence). The document is built from gig's answer:

  | Key | Value from gig |
  |---|---|
  | `selector`, `kind` | as typed / `stage` \| `role` \| `cli` (unchanged semantics) |
  | `role` | gig role after alias/stage mapping |
  | `cli`, `provider` | `result.cli` (provider stays the deprecated duplicate) |
  | `model`, `effort` | `result.model`, `result.effort` |
  | `command` | the `--print` line for `start` (or `run` with `--headless`) |
  | `model_alias` | `agent.ModelAlias(result.model)` when `agent.HasNativeModel` (unchanged rule) |
  | `template` | the unsubstituted `start`/`run` argv from `gig clis show <cli> --json`, shell-joined; empty if that call fails |
  | `fill_mode` | `template` (gig definitions are always placeholder templates) |
  | `source.cli/model/effort` | the first `sources[]` layer whose `set` names that field (`flag`, `hook`, `config`, `repo`, `preset`, `cli`); empty when none |
  | `preset` | `result.preset` (omitted when empty) |
  | `dispatch` | the non-native rung from the existing `dispatch.mode` ladder (see §4), omitted for native |
  | `skill_prefix` | `result.skill_prefix` (always last) |

- **`-t/--template`.** Prints the unsubstituted `start` (or `run`) argv from `gig clis show <cli> --json`, shell-joined.
- **`--cli` with no selector (bare CLI form).** Previously it bypassed role resolution. It now becomes `gig who session --cli C [--model M] [--effort E]`, so gig re-derives the session fills from that CLI. The documented "bare form = exactly the flags" behavior is retired. An empty model and effort now come only from gig's rules.
- **`--preset P`** is forwarded to gig verbatim as `--preset P`. An undefined name is gig's exit 1, surfaced as a fab error. The old `none` value is no longer special.
- **`--workers <cli>`** set `FAB_AGENT_WORKERS`, a key fab no longer reads. It is kept accepted for one release (decided at intake) and prints a notice that it has no effect and that `gig preset` replaces it. F2 removes it.
- **`--repo PATH`** sets the cwd for the gig call (and for the exec), so gig's repo `gig.yaml` lookup and `{dir}` follow that repo.
- The `--model`/`--effort` + `--template` rejection and the one-output-sink rules stay.

### 4. Stage dispatch: `fab dispatch start` / `restart` / `open`, and `fab resolve-agent`

`runDispatchLaunch` replaces `agent.Resolve(cfg, stage)` + `agent.ResolveCLI` with one `gig.Who(repoRoot, role(stage))`. The dispatch-mode ladder (`dispatch.SelectMode`, `dispatch.mode`, `$TMUX`, the geometry floor and reaping, i.e. all of `dispatch.*`) is **untouched**. Only its capability inputs change source:

| Ladder input | Was | Now |
|---|---|---|
| pane capable | `clis.<cli>.interactive_command != ""` | `len(result.command.start) > 0` |
| headless capable | `clis.<cli>.headless_command != ""` | `result.can.run` |
| native capable | `clis.<cli>.native && HasNativeModel(model)` | `result.can.native && agent.HasNativeModel(result.model)` |

- **Pane rung.** The worker command is the shell-quoted `start` argv with `result.env` prefixed inside the wrap. It is wrapped exactly as today (`spawn.WithInteractiveShell`), and the prompt is still delivered later through `fab dispatch ready` / `deliver`.
- **Headless rung.** The worker command is the shell-quoted `run` argv plus prompt delivery per `result.command.prompt`. The existing headless wrapper (`dispatch.WrapperArgv`) already redirects the prompt file into stdin:
  - `stdin`: unchanged (stdin redirect).
  - `argument`: append `"$(cat)"` as the last argument (stdin still carries the prompt file).
  - `flag:<name>`: append `<name> "$(cat)"`.
- **Native rung.** Unchanged. `fab dispatch start` still refuses native (`nativeDispatchError`). The skills' native arm reads `fab agent <stage> -o yaml` and uses `model_alias` (from `result.model`) and `effort` (`result.effort`). A CLI whose `can.native` is false takes the pane or headless arm as today.
- `noDispatchCapabilityError` and `missingCommandError` currently tell the user to configure `clis.<cli>.…` keys that are no longer read. They are reworded to point at the gig CLI definition (e.g. `gig clis show <cli>`; `~/.config/gig/clis/<cli>.yaml` adds a `run` command).
- **`fab resolve-agent <stage|role>`** (deprecated, frozen line protocol) routes through the same composer, so `model=`, `effort=`, `provider=` and `dispatch=` come from gig's answer. `--alias` is unchanged.
- **`fab pane open --cli C`** (`cmd/fab/pane_open.go:90`, `agent.ResolveRoleWith` with the CLI pinned) resolves via `gig who <role> --cli C --json` and launches the shell-quoted `start` argv.

### 5. `fab batch new` / `fab batch switch`

`defaultRoleSpawnCommand` (`cmd/fab/batch.go`) resolves the worker session command through `gig who session --json`, with cwd = the target worktree, so that `{dir}` names the worktree. It composes the shell-quoted `start` argv plus env, and the existing tmux wrap and `; exec $SHELL` fallback stay as they are. The returned `cli` is `result.cli` (or `claude` for the fallback).

### 6. `fab agent presets` and `fab agent models`

Both print **one notice on stderr** pointing at gig, then **delegate**:

- `fab agent presets [--json]` prints `fab: agent presets now live in gig — use \`gig preset ls\``, then execs or forwards `gig preset ls [--json]` and passes its stdout and exit code through.
- `fab agent models [cli] [--json]` prints `fab: model discovery now lives in gig — use \`gig models\``, then forwards `gig models [cli] [--json]`.
- `--repo` is honored as the delegated process's cwd.
- With gig missing, the command says gig is not installed and exits non-zero (there is nothing to list).
- The JSON shape becomes gig's (`{ "schema": 1, "result": [...] }`), passed through unchanged, not fab's old array (decided at intake). hexokit's fabsysconfig reads `fab agent presets --json` / `models --json` until H2 moves it to gig directly. Its preset and model lists may show empty between R2 and H2, which is accepted. The behavior is noted in the PR.

### 7. Old config keys: ignored, one notice

fab stops reading `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`, `agent_presets` and `clis` (project `fab/project/config.yaml`, system `~/.fab-kit/config.yaml`, and their `FAB_AGENT_*` environment layer, including `FAB_AGENT_PRESET`) for any resolution or launch. Forwarding `FAB_AGENT_PRESET` to `gig --preset` was rejected: hexokit stores fab preset names (`codex-review`, `codex-workers`) that gig does not define, so `--preset` would make gig exit 1.

When any of those keys or variables is present, print **once per process** on stderr: `fab: agent.*, agent_presets and clis in <where> are ignored — gig now chooses agents; use \`gig preset\` to set them`. It is not an error and does not change the exit code. The schema, registry rows, `fab config set/unset` acceptance, `fab config explain` and the managed reference fence remain until **F2** deletes them, so `fab config` commands still parse those keys.

Other in-binary consumers of the old resolver:
- `setupcheck.ProbeDispatchMode` (the dispatch-ladder doctor probe) resolves the `worker` role via gig.
- `configuredCLIRoles` (the doctor's "CLI configured" view) stops reporting old-key roles.
- `internal/configref`'s live role table (`fab config explain`) is left for F2.
- `spawn.Command` is retired or rerouted wherever it still feeds a launch.

### 8. `dispatch.*`, docs and memory

- `dispatch.mode`, `column_width`, `min_cols`, `min_rows` and `reap_done` are untouched.
- Docs with the code (plan Rule 7; Constitution "CLI reference partial" constraint):
  - `src/kit/skills/_cli-fab.md` § fab agent / § fab resolve-agent: gig-backed resolution, aliases, `--headless` exec, the notices.
  - `src/kit/skills/_cli-agents.md`: stop teaching `clis.<name>.profiles` pins and the bare `--cli` bypass, and point at `gig preset` / `gig models`.
  - `_cli-fab-pane.md` where dispatch capability errors are named.
  - `fab-continue.md` / `fab-proceed.md` role names in the native-dispatch tables (`fab agent default` → still works via alias; prefer the stage or gig role names).
  - `docs/site/skill.md` and README mentions of `fab agent presets` / `models`.
  - The help-dump expectations (`help_dump_test.go`) for changed `Short`/`Long`/flag text.
- The `docs/specs/stage-models.md` / `config.md` rewrite is F2's (the plan assigns it there). Specs are human-curated, so this change does not regenerate them.
- **Tests first** (plan Rule 5): the failing tests are committed **first and separately** with a message starting `test:`, before any implementation commit.

### Behavior to test (minimum, from the Brief, with a fake `gig` on `PATH`)

1. Each stage asks for its mapped role (`intake`→`session`, `apply`/`review-pr`/`hydrate`→`worker`, `review`→`review`, `ship`→`quick`), and `fab dispatch start` launches the returned command (pane: quoted `start`; headless: quoted `run` with the prompt per `prompt` mode, covering all three modes).
2. The native arm: `fab agent <stage> -o yaml` carries `result.model` / `result.effort` (and `model_alias`), with no `dispatch:` key when `can.native` is true and `dispatch.mode` allows native. A CLI whose `can.native` is false gets a `dispatch:` pane or headless rung as today.
3. `fab agent -o yaml` for the default role has the same key set and order as 2.31.1's (golden key list), with values from the canned envelope.
4. gig missing: the fallback start/run command (`claude --permission-mode bypassPermissions -n <dir>` / `claude -p --permission-mode bypassPermissions`), and **exactly one** notice across several resolutions in one process.
5. Old agent keys present (project file, system file, `FAB_AGENT_PRESET` in env): ignored (gig's answer is used), exactly one notice, exit 0.
6. A gig exit 1 surfaces as fab's error carrying gig's `error.message`.
7. The aliases `default`, `operator`, `doing`, `fast` and `hydrate` ask gig for `session`, `session`, `worker`, `quick` and `worker`.
8. `fab agent` exec calls `gig start <role>` with the forwarded flags and `-- args` (via the `execAgent` seam). `fab agent --headless` execs `gig run <role>`.
9. `fab agent presets` / `models` print the pointer notice and pass through gig's output and exit code.
10. `fab batch` worker command resolves `session` with cwd = the worktree.

## Affected Memory

- `runtime/clis-and-profiles`: (modify) resolution now comes from `gig who <role> --json`. Covers the new stage→role map, the one-release aliases (incl. `operator`→`session`), the gig-missing fallback and its notice, the old `agent.*`/`agent_presets`/`clis` keys being ignored with a notice, `fab agent` exec → `gig start` / `--headless` → `gig run`, `-o yaml` built from gig's envelope, and `fab agent presets|models` delegating.
- `runtime/dispatch`: (modify) the ladder capability inputs now come from gig's `command.start` / `can.run` / `can.native`, the headless prompt-mode delivery (`stdin` / `argument` / `flag:`), `env` prefixing, and the reworded capability errors.
- `runtime/agent-primitives`: (modify) profile-resolved spawning now composes gig's argv (shell-quoted) instead of fab's command templates. `fab pane open --cli` and `fab batch` session commands resolve via gig.
- `runtime/operator`: (modify) the `operator` role is now a one-release alias for gig's `session`.
- `distribution/kit-architecture`: (modify) the internal package map gains the gig client package. `internal/agent`'s resolver is no longer on the launch path (removal is F2's).
- `_shared/configuration`: (modify) the agent keys in config.yaml are ignored at runtime (still parsed, still listed) pending F2.

## Impact

- **Go (fab binary)**:
  - New `internal/gig`.
  - `cmd/fab/agent.go`, `resolution.go`, `resolve_agent.go`, `dispatch_start.go` (and `dispatch_restart.go` / `dispatch_open.go` through `runDispatchLaunch`), `pane_open.go`, `batch.go` (+ `batch_new.go` / `batch_switch.go` callers), `agent_presets.go`, `agent_models.go`, `workers.go`.
  - `internal/agent` (stage→role map, alias table, notice helpers).
  - `internal/setupcheck` (dispatch probe, configured-CLI roles), possibly `internal/spawn` (`Command`).
  - The existing tests that pin old-key resolution (`agent_test.go`, `resolve_agent_test.go`, `agent_surface_test.go`, `agent_passthrough_test.go`, `batch_*_test.go`, `dispatch_start_test.go`, `setupcheck` tests, `stagemodels_doc_test.go`) need retargeting to a fake gig.
- **Kit content**: `_cli-fab.md`, `_cli-agents.md`, `_cli-fab-pane.md`, `fab-continue.md`, `fab-proceed.md` (role names).
- **Docs**: `docs/site/skill.md`, `README.md`, help-dump expectations, the memory files above.
- **External contract**: `fab agent -o yaml` keeps its keys for hexokit (`command`, `skill_prefix`) until F2. `fab agent presets --json` / `models --json` change shape to gig's envelope (accepted at intake; hexokit's lists may blank until H2).
- **Unchanged**: `dispatch.*`, the dispatch state layout, pane readiness and delivery, `fab config` parsing of old keys (F2 removes them), and the specs.

## Open Questions

1. Whether `fab agent --headless` exec (now `gig run`) should require stdin not to be a TTY. The default is no guard, like today's exec path; the agent CLI reports its own error.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the F1 Brief only. G-steps, S1, H1, H2 and F2 are out, and old key deletion, the migration and spec rewrites wait for F2 | Plan's step table and the user's instruction "implement only the F1 Brief" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Stage→role map: intake→session; apply, review-pr, hydrate→worker; review→review; ship→quick | Verbatim from the F1 Brief | S:95 R:80 A:95 D:95 |
| 3 | Certain | fab calls `gig who <role> --json` and uses `result.command`, `model`, `effort`, `can` and `skill_prefix`; the CLI and its JSON are the only contract (no linking, no reading gig files) | Plan Decisions ("The CLI and its JSON are the only contract") and the F1 Brief | S:95 R:75 A:95 D:95 |
| 4 | Certain | `operator` is a fifth one-release alias → `session`, alongside default→session, doing→worker, fast→quick, hydrate→worker | Asked — the user chose alias to session (hexokit's operator tier still calls `fab agent operator` until H1) | S:95 R:85 A:90 D:90 |
| 5 | Certain | Pane, headless and batch launches compose gig's returned argv in fab (shell-quoted, env-prefixed, prompt per mode, `$SHELL -i -c` wrap kept), with one resolution per launch | Asked — the user chose "fab composes gig's argv"; matches the Brief's "launches the returned command" | S:95 R:70 A:90 D:90 |
| 6 | Certain | gig missing: Claude Code with no model or effort flags for every role, one notice per process | Plan Decision "fab without gig" and the F1 Brief | S:95 R:85 A:95 D:95 |
| 7 | Certain | Old `agent.*`, `agent_presets` and `clis` keys are not read; one notice when present; no error | F1 Brief verbatim | S:95 R:80 A:90 D:90 |
| 8 | Certain | `dispatch.*` untouched; the mode ladder stays fab's, with only its capability inputs sourced from gig | F1 Brief ("dispatch.* is untouched"); plan Non-goal "no knowledge of fab stages/panes inside gig" | S:90 R:80 A:90 D:90 |
| 9 | Certain | Failing tests are committed first and separately (`test:` message); tests use a fake `gig` on `PATH` and never touch real `~/.config/gig` or `~/.fab-kit` | Plan Rules 5 and 6 | S:95 R:70 A:95 D:95 |
| 10 | Confident | `fab agent -o yaml` keeps the 2.31.1 key set and order; values come from gig (`role` = gig role, `fill_mode: template`, `source.*` = first gig layer setting the field) | The Brief requires the same shape; hexokit reads `command`/`skill_prefix` and the skills read cli/model/model_alias/effort/dispatch; the per-key value mapping is inferred | S:80 R:75 A:75 D:65 |
| 11 | Confident | Native arm availability = `can.native && agent.HasNativeModel(result.model)`; pane capable = non-empty `start`; headless capable = `can.run` | Direct translation of today's ladder inputs (`clis.<c>.native`, interactive_command, headless_command) onto gig's fields | S:80 R:80 A:85 D:75 |
| 12 | Confident | Headless prompt delivery: stdin unchanged; `argument` appends `"$(cat)"`; `flag:<n>` appends `<n> "$(cat)"`, inside the existing stdin-redirect wrapper | Follows gig's three `prompt` modes and fab's existing wrapper, which already feeds the prompt file on stdin | S:70 R:80 A:75 D:70 |
| 13 | Confident | gig `env` (`NAME: "$REF"`) is applied as `NAME="$REF"` prefixes inside the interactive-shell wrap, so references resolve after the rc files load | Mirrors how the old workers-env prefix sat inside the wrap; the plan says env values are `$NAME` references | S:70 R:85 A:75 D:70 |
| 14 | Confident | `fab agent --headless` without a print sink execs `gig run <role>` (previously a usage error) | Brief: "`fab agent --headless` uses `gig run`"; the print sinks stay as they were | S:75 R:80 A:75 D:65 |
| 15 | Confident | fab calls gig with cwd = the agent's working directory (repo root for dispatch, `--repo`, worktree for batch) so `{dir}` and `gig.yaml` discovery are right | gig's `{dir}` is "the name of the directory gig was called from", and `gig.yaml` lookup is cwd-relative | S:75 R:85 A:85 D:80 |
| 16 | Confident | A gig non-zero exit becomes a fab error carrying gig's `error.message`; gig warnings are passed through on stderr | The Brief: "A gig error (exit 1) surfaces as fab's error with gig's message" | S:85 R:85 A:85 D:75 |
| 17 | Confident | `FAB_AGENT_PRESET` and the other `FAB_AGENT_*` env vars are ignored (part of the old-keys notice), not forwarded as `--preset` | hexokit stores fab preset names gig doesn't define, and an undefined `--preset` exits 1 in gig; gig reads no env preferences (plan Decision) | S:65 R:80 A:75 D:65 |
| 18 | Confident | `fab agent --preset P` forwards to `gig --preset P` verbatim, and `none` is no longer special | Natural mapping onto gig's `--preset`; gig owns preset semantics now | S:65 R:85 A:75 D:70 |
| 19 | Certain | The bare `fab agent --cli C` (no selector) becomes `gig who session --cli C`, retiring the "flags only, bypass fills" behavior | Asked — user chose "resolve as session"; gig has no role-less lookup and `session` is its omitted-role default | S:95 R:80 A:85 D:85 |
| 20 | Certain | `fab agent --workers` stays accepted for one release as a no-op with a notice; removed in F2 | Asked — user chose "keep both until F2" | S:95 R:85 A:85 D:85 |
| 21 | Certain | `-t/--template` stays for one release and reads the unsubstituted argv from `gig clis show <cli> --json`; `-o yaml` `template` uses the same source; removed in F2 | Asked — user chose "keep both until F2"; gig 0.2.0 `clis show --json` exposes raw `start`/`run` with placeholders | S:90 R:85 A:85 D:80 |
| 22 | Certain | `fab agent presets` / `models` pass gig's envelope JSON (`{schema:1, result:[…]}`) through unchanged; hexokit's lists may blank between R2 and H2, which is accepted | Asked — user chose "pass gig's envelope through"; no translation layer to delete in F2 | S:95 R:75 A:85 D:85 |
| 23 | Certain | The `setupcheck` dispatch-ladder probe resolves `worker` via gig; `configref`'s `fab config explain` role table is left for F2 | Asked — user chose "probe via gig; explain waits for F2" | S:95 R:85 A:85 D:85 |
| 24 | Certain | The stage-models drift guard is retargeted to the new Go stage→role map; the `docs/specs/stage-models.md` text is left to F2 (Constitution VI) | Asked — confirmed with Q4 ("spec text is left to F2") | S:90 R:85 A:85 D:80 |

24 assumptions (18 certain, 6 confident, 0 tentative, 0 unresolved).
