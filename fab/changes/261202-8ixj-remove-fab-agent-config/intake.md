# Intake: Remove fab's agent config; move fab's machine config to ~/.config/fab-kit/

**Change**: 261202-8ixj-remove-fab-agent-config
**Created**: 2026-12-02

## Origin

> Execute step F2 (Remove fab's agent config keys and code; move fab's machine config to ~/.config/fab-kit/) of the plan at /home/sahil/code/sahil87/gig/fab/plans/sahil/26-12-01-gig-first-cut.md. Read the whole plan first (Decisions and Rules bind you), then implement only the F2 Brief.

This was a one-shot `/fab-new` pointing at an operator plan in the gig repo. The plan is committed on gig's `main`; its latest edit is `9e2530d` "F2 replaces fab agent -o yaml with fab dispatch resolve instead of deleting it", which satisfies Rule 1. The plan's **Decisions** table, **Reference: the contracts** and **Rules for the operator** bind this change. Only the **F2 Brief** is in scope. Where the one-line step title in the invocation and the Brief differ, the Brief wins, and the Brief's first bullet is "Replace `fab agent <stage> -o yaml` with `fab dispatch resolve`, do not just delete it".

F1 (`261202-6lnw-fab-resolves-agents-through-gig`, merged as #712 and released in 2.31.2) already made every resolution and launch path ask `gig who <role> --json`. F1 stopped reading the old keys but kept their registry rows, their resolver code, the role aliases and the `fab agent` surface for one release, because hexokit still read them. F2 removes all of that.

The user answered three design questions at intake, plus four follow-up details recorded as Certain rows 18–21 in Assumptions:

1. **Migration mechanics: in `fab config upgrade`.** fab's migrations are markdown instructions that an agent follows, and Go tests cannot run them. The Brief still requires Go tests for the migration: all old keys, no keys, run twice, and both machine-file locations present. So the logic lives in the binary. `fab config upgrade` (`--system` / `--all`) **deletes** the retired keys, reporting each one, and moves the machine file. The markdown migration runs it and then verifies the result. Retired keys are **deleted, not parked** as comments, as the Brief says ("removes those keys"). Rejected: a markdown-only migration (yq / mv), which leaves the listed cases untested in Go. Also rejected: a new one-purpose verb such as `fab config migrate`, which adds a command for a single migration; context.md prefers migration files to new subcommands.
2. **Both machine files present: the new one wins and the old one is left alone.** The move never overwrites `~/.config/fab-kit/config.yaml`. The loader reads only the new file and says once per process that the old one is ignored and can be deleted. The old file is neither merged nor deleted. Rejected: merging the old file into the new one and then deleting the old one, which is hard with comments and the managed fence. Also rejected: refusing and asking the user.
3. **`fab resolve-agent` is removed** the same way as `fab agent`: it exits 2 with a pointer to `fab dispatch resolve` and `gig who`. It was already marked "Deprecated for skill dispatch", and it depends on the role aliases F2 deletes. This leaves one resolver. Rejected: keeping it for stages only for one more release.

**Dependency state at intake.** The plan orders F2 after H2. hexokit H1 (#1219) is merged. **H2 (#1223, "Settings and preset choosers through gig") is an open draft.** hexokit `main` still calls `fab agent presets --json` and `fab agent models --json` (`app/backend/internal/fabsysconfig/fabsysconfig.go`), and F2 makes both exit 2. F2 can be built and merged in parallel, but **R3 must release hexokit with H2 merged** before or together with this fab-kit release, or hexokit's Settings > Agents page loses its preset and model lists. This intake records the constraint. It does not block on it.

## Why

1. **Problem.** After F1, fab carries a large dead surface: the `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`, `agent_presets` and `clis` registry rows and their `fab config explain` / reference-fence entries, the ~800-line role resolver in `internal/agent`, `internal/config/preset.go`, the provider→cli rename machinery in `internal/config/deprecated.go`, the setup wizard's agent questions, `internal/agentmodels` (now unused, since `fab agent models` delegates to gig), the one-release role aliases, and the `fab agent` / `fab agent presets` / `fab agent models` / `fab resolve-agent` commands. None of it decides anything anymore, because gig does. It still misleads: `fab config set agent.workers codex` succeeds and does nothing.
2. **The one live piece.** fab's pipeline skills call `fab agent <stage> -o yaml` at every dispatch site to decide **how** to dispatch a stage. The answer is the role's CLI, model and effort, the `skill_prefix`, and a `dispatch:` block holding the rung (pane, native or headless) and its command. The rung is fab's decision, made from `dispatch.mode` and the CLI's capabilities, so that query must stay in fab under a dispatch-owned name before `fab agent` can go. Deleting `fab agent -o yaml` without a replacement would break every pipeline run.
3. **Machine config location.** The toolkit's config-home standard requires a fixed `$HOME/.config/<tool>/` root. fab-kit's `~/.fab-kit/config.yaml` is listed there as the documented exception, kept beside the version cache. The plan's Decisions table ends that exception with "a later fab-kit step … moves fab's machine config to `~/.config/fab-kit/`". The version cache `~/.fab-kit/versions/` stays where it is. Only the config file moves.
4. **If not done.** Users keep editing keys that have no effect. The docs, specs and the reference fence keep describing a resolver that no longer runs. hexokit's last reason to call `fab agent` lingers. The machine config stays outside the toolkit standard.
5. **Why this approach.** The plan fixes most of it: no data migration of agent settings into gig (Non-goal: "Importing existing fab agent settings"), the old keys deleted, a one-release read fallback for the old machine-file location, and `fab dispatch resolve` as the replacement query. The intake answers fix the rest (see Origin).

## What Changes

### 1. New `fab dispatch resolve <stage|role> [-o yaml]` (replaces `fab agent <stage> -o yaml`)

A pure query in the `fab dispatch` family. It has no side effects, writes no `.fab-dispatch/` state, and needs no change argument. For one selector it returns the gig role, gig's answer (`result` from `gig who <role> --json`, verbatim) and fab's `dispatch` block.

**Selector.** One positional, required.
- A **pipeline stage** (`intake`, `apply`, `review`, `hydrate`, `ship`, `review-pr`) maps through the fixed stage→gig-role map that already exists in `internal/agent/gigroles.go`: `intake`→`session`, `apply`/`review-pr`/`hydrate`→`worker`, `review`→`review`, `ship`→`quick`.
- **One of gig's four shipped roles** (`session`, `worker`, `review`, `quick`) passes through as itself. This is needed because `fab-proceed.md` resolves its prefix steps by role: the `_intake` procedure uses `session`, and `/fab-switch` and `/git-branch` use `quick`.
- **Anything else** exits **2**, naming the valid stages and roles. There are no aliases: `default`, `operator`, `doing`, `fast` are gone, and so is `hydrate` as a role. `hydrate` is still a stage, which maps to `worker`.

**Flags.** `--cli <name>`, `--model <id>` and `--effort <level>` are forwarded to `gig who` only when supplied (cobra `Flag.Changed`), so `--model=` explicitly clears the model. These keep `_preamble.md` § Per-Stage Model Resolution's per-invocation override table working: a within-Claude `--model`/`--effort` binds the native arm, and `--cli` is query-only because `fab dispatch start` re-resolves from gig without override flags. `-o yaml` selects the structured document. No other value is accepted, and anything else is a usage error (exit 2).

**`-o yaml` document** (key order fixed, byte-stable for the same gig answer):

```yaml
selector: review          # what was typed
kind: stage               # stage | role
role: review              # the gig role asked for
result:                   # gig's `result` object, VERBATIM (same keys gig emits)
  role: review
  registered: true
  preset: claude-codex
  cli: codex
  model: gpt-5.6-sol
  effort: xhigh
  command:
    start: [codex, --dangerously-bypass-approvals-and-sandbox, -m, gpt-5.6-sol, -c, model_reasoning_effort=xhigh]
    run: [codex, exec, --dangerously-bypass-approvals-and-sandbox, -m, gpt-5.6-sol, -c, model_reasoning_effort=xhigh]
    prompt: stdin
  env: {}
  can: { run: true, effort: [low, medium, high, xhigh], resume: false, native: false }
  skill_prefix: $
model_alias: ""           # fab-derived: the native Agent-tool alias (opus/sonnet/haiku/fable) for a Claude model, else ""
dispatch:                 # ABSENT exactly when the native rung resolves
  rung: headless          # pane | headless
  command: codex exec --dangerously-bypass-approvals-and-sandbox -m gpt-5.6-sol -c model_reasoning_effort=xhigh
  reason: "pane unavailable: no tmux; native unavailable"   # omitted when no descent
```

- `dispatch` comes from the **existing** ladder, `dispatchResolutionFor` in `cmd/fab/resolution.go`: `dispatch.mode` preference, `$TMUX`, pane-capable when `result.command.start` is non-empty, headless-capable when `result.can.run`, and native when `result.can.native` and the model has a native alias. `command` is gig's start line (pane) or run line (headless), shell-quoted with env prefixes exactly as F1 composes it (`gig.StartLine` / `gig.RunLine`). A CLI with no reachable rung exits 1 with F1's `noDispatchCapabilityError` text, pointing at `gig clis show <cli>`.
- `model_alias` keeps the rule from `agent.ModelAlias` / `agent.HasNativeModel`.
- **gig missing:** `result` is F1's built-in Claude Code fallback answer (no model, no effort; `can.native: true`), and F1's one-per-process notice goes to stderr. A gig error (exit 1) surfaces as fab's error carrying gig's message, as in F1.
- **Human form** (no `-o`): one `key: value` line per field (`selector`, `role`, `cli`, `model`, `effort`, `model_alias`, `rung`, plus `command` and `reason` when the rung is not native, where `rung: native` is printed for the native case). This is for people, not a parsed contract.
- **Runs outside a fab project** the way `fab agent` did: `dispatch.mode` degrades to the project-free cascade (env > system > built-in). The existing `loadRepoConfig` handles this.
- **Implementation:** reuse `composeAgentResolution` / `dispatchResolutionFor` from `cmd/fab/resolution.go`, slimmed to what this document needs. The `selector`/`kind`/`fill_mode`/`template`/`source`/`provider` projections of the old `agent.Resolution` are no longer emitted. The `gig clis show` call (template) is dropped from this path.

### 2. Move every skill, spec and memory reference to `fab dispatch resolve`

There are **eight** kit skill files under `src/kit/skills/` that mention `fab agent`: `_cli-agents.md`, `_cli-fab-pane.md`, `_cli-fab.md`, `_pipeline.md`, `_preamble.md`, `fab-continue.md`, `fab-fff.md`, `fab-proceed.md`. Every dispatch site changes from
`Run fab agent <stage> -o yaml … surface at minimum cli, model, model_alias, effort, and dispatch: presence`
to
`Run fab dispatch resolve <stage> -o yaml … surface at minimum result.cli, result.model, model_alias, result.effort, and dispatch: presence`.
The branch rule is unchanged: `dispatch:` absent means native, present means CLI adapter, and the `dispatch.rung` label is branched on directly.
- `fab-proceed.md`'s prefix-step table moves to `fab dispatch resolve session -o yaml` and `fab dispatch resolve quick -o yaml`.
- `_preamble.md` § Per-Stage Model Resolution, § CLI-Adapter Dispatch, and the always-load bullet describing `fab/project/config.yaml` drop the `clis:` table, `agent.session`/`agent.workers`/`agent.profiles`, and the "Config override (`agent.workers` / …) — sole executable cross-CLI path" row. The cross-CLI lever is now gig (`gig preset`, a repo `gig.yaml`, a context hook).
- `_cli-fab-pane.md`'s `fab dispatch start`/`restart` text ("tell the caller to re-run `fab agent <stage> -o yaml`") and the matching Go error strings in `cmd/fab/dispatch_start.go` / `dispatch_restart.go` change to `fab dispatch resolve <stage> -o yaml`.
- `_cli-fab-pane.md` gains a `### fab dispatch resolve` section, since the constitution makes it the `fab dispatch` family's CLI reference. `_cli-fab.md` loses `## fab agent` and `## fab resolve-agent`, and its stage→role table moves next to the new section or is pointed to from it.
- **Acceptance check:** `grep -rn "fab agent" src/kit/skills/` returns nothing. The Brief's test requires this.
- Kit migrations under `src/kit/migrations/` that mention `fab agent` are historical records and are **not** rewritten.

### 3. Remove the `fab agent` launcher and `fab resolve-agent` (exit 2 with a pointer)

- `fab agent` with any arguments, including `fab agent presets`, `fab agent models`, `fab agent apply -o yaml` and `fab agent -- --resume`, exits **2** and prints one stderr message that points at gig, e.g.:
  ```
  fab: `fab agent` was removed — start an agent with `gig start [role]` (headless: `gig run [role]`);
  presets: `gig preset ls`; models: `gig models`; a stage's dispatch decision: `fab dispatch resolve <stage>`
  ```
- `fab resolve-agent …` exits **2**: `fab: \`fab resolve-agent\` was removed — use \`fab dispatch resolve <stage>\` (or \`gig who <role>\`)`.
- Both are **hidden stub commands** that disable flag parsing, so any argv reaches the message and not a cobra "unknown flag" error. They are absent from `fab --help` and the help dump. Exit 2 uses fab's existing usage-error exit path.
- Delete `cmd/fab/agent.go`, `agent_presets.go`, `agent_models.go`, `resolve_agent.go`, the `-t/--template`, `--workers`, `--preset`, `--repo` and `--headless` surfaces, `noteWorkersFlagIfSet`, `execGig`/`execAgent`, the `agent.Resolution.Lines` line protocol, and their tests (`agent_gig_test.go`, `agent_delegate_test.go`, `resolve_agent_gig_test.go`, and so on). Tests that exist only to assert removed behavior are removed. Behavior still live (the ladder, the gig client) keeps or regains coverage under `fab dispatch resolve`.

### 4. Delete the agent config keys, their resolver code and the role aliases

**Registry rows** (`internal/configref/configref.go` and `defaultsmap.go`): delete `agent.session`, `agent.workers`, `agent.preset`, `agent.profiles`, `clis`, `agent_presets`, with their `fab config explain` prose and their block in the generated **reference fence** (the `# agent.session / agent.workers — …` block in every project's `config.yaml` fence). After this, `fab config set agent.workers codex` fails as an unknown key, using the existing unknown-key path.

**Built-in defaults** (`src/go/fab/defaults.yaml`): delete the `agent:`, `agent_presets:` and `clis:` blocks. Keep `dispatch:`, which is still the single value source pushed into `internal/config`'s `DefaultDispatch*` vars. The push currently runs from `internal/agent`'s `init()` and must survive wherever the dispatch-defaults code ends up. Update the file's header comment, which describes the agent tiers and the drift guards.

**Code to delete or shrink:**
- `internal/agent/agent.go`: the role resolver (`ResolveRole*`, `Resolve`, `depthCLIWithSource`, `presetSource`, `cliFillWithSource`, `BuiltinCLI`, `CLINames`, `ResolveCLI`, the six fab roles `default`/`operator`/`doing`/`review`/`hydrate`/`fast`, the stage→role and role→depth maps, `DefaultProfile`, and `DefaultInteractiveCommand` and its siblings). **Keep** what live code still needs: the model-alias helpers (`ModelAlias`, `IsModelAlias`, `HasNativeModel`, and `ToolDefaultModel` only if still referenced), the dispatch-defaults push, and `skill_prompt.go`.
- `internal/agent/gigroles.go`: delete `gigRoleAliases`. `GigRole` becomes stage-or-shipped-role only, and any other input is an error (see §1).
- `internal/config/preset.go`: delete it (agent presets).
- `internal/config/config.go`: delete the `Agent`/`AgentPresets`/`CLIs` fields, `CLIConfig`/`CLIProfile`, their getters, the `FAB_AGENT_SESSION`/`FAB_AGENT_WORKERS`/`FAB_AGENT_PROFILES`/`FAB_AGENT_PRESET`/`FAB_CLIS`/`FAB_PROVIDERS` env layer, and the definitions merge.
- `internal/config/deprecated.go`: delete the provider→cli rename machinery (`providers:` → `clis:`, `.provider` → `.cli`, `FAB_PROVIDERS`), because its target key no longer exists.
- `internal/configscope`: delete the scope entries for the removed keys.
- `internal/agentmodels/`: delete the whole package. It is only self-referenced since F1 delegated `fab agent models` to gig.
- `cmd/fab/setup_wizard.go`: drop Q1 `agent.session`, Q2 `agent.workers` and the advanced `agent.profiles.operator/review.cli` questions. Keep the `dispatch.*` questions. The "no agent CLIs detected on PATH" precondition goes if it existed only to fill those questions.
- `internal/spawn/spawn.go`: it still resolves `agent.ResolveRole(cfg, agent.RoleDefault)`. Move it to the gig `session` answer that `fab batch` / `fab pane open` already use (`cmd/fab/gig_launch.go`), or delete it if nothing live calls it.
- `cmd/fab/config.go`, `config_show_json.go`, `config_validate.go`, `workers.go`, `internal/setupcheck/*`: drop every reference to the removed keys (setup-check deprecation warnings for `providers`/`FAB_PROVIDERS`, roster entries from the `clis` table, and so on).
- `internal/agent/stagemodels_doc_test.go` and other drift guards that mirror removed tables into `docs/specs/stage-models.md` are retargeted to what remains (the stage→gig-role map) or deleted with their table.

**Still read: the legacy-key notice** (`internal/gig/legacy.go`). If a config file still carries a retired key or a `FAB_AGENT_*` variable is set, fab says **once per process** that it is ignored, that `gig preset` replaces it, and that `fab config upgrade` (or `/fab-setup migrations`) deletes it. Its machine-file probe follows the new path resolution (§6).

**Out of scope (untouched):** `dispatch.*` (keys, `FAB_DISPATCH_*` env, ladder), `fab batch`, `fab pane open --cli` (and its hidden `--provider` alias), `stage_hooks`, and the gig client `internal/gig` itself apart from what the deletions require.

### 5. Migration: `fab config upgrade` deletes the retired keys; a kit migration runs it

**Binary (`internal/configupgrade`).** Add a fixed **retired-keys list**: the live top-level keys `agent` (the whole block, since every `agent.*` child is retired), `agent_presets`, `clis` and `providers` (the pre-2.31 spelling of `clis`). On every `fab config upgrade` of a file (project, `--system`, `--all`):
- each live retired key is **deleted**, along with its value block and its own leading comment lines. It is **not** parked below the fence. The general "unknown key → park" rule stays for every other unknown key.
- one report line per deleted key, e.g. `removed retired key "agent_presets" (agent presets live in gig now — see \`gig preset\`)`;
- the write is atomic (`internal/atomicfile`), and the result is byte-stable and idempotent: a second run reports nothing and leaves the bytes identical;
- commented scaffold lines are never touched (only live keys), and the managed fence is regenerated without the agent block.

**Kit migration** `src/kit/migrations/2.31.2-to-2.32.0.md` (the range is a placeholder that release sets; FROM is the released 2.31.2 and TO is the next minor, per precedent). It has the standard sections:
- **Summary**: the agent keys are gone (gig owns agent choice), and the machine config moves to `~/.config/fab-kit/config.yaml`. No agent settings are imported into gig (plan Non-goal). The user re-creates any preference with `gig preset`. Say which `FAB_AGENT_*` / `FAB_CLIS` / `FAB_PROVIDERS` variables to delete from their shell profile, without editing profiles.
- **Pre-check**: skip (`Skipped: no retired agent keys and the machine config is already at ~/.config/fab-kit/config.yaml.`) when neither config carries a live retired key and `~/.fab-kit/config.yaml` does not exist (or the new file already exists, in which case the old one is only reported).
- **Changes**: run `fab config upgrade --all` (project plus machine file, including the move in §6).
- **Verification**: `yq 'has("agent") or has("agent_presets") or has("clis") or has("providers")'` prints `false` for both files; `~/.config/fab-kit/config.yaml` exists if a machine file existed before; `fab dispatch resolve apply -o yaml` succeeds; `fab agent` exits 2; a re-run is a no-op.

### 6. Machine config moves to `~/.config/fab-kit/config.yaml`

**Path resolution** (`internal/config/config.go` `systemConfigPath`, and every other place that builds the path):
- The new path is `filepath.Join($HOME, ".config", "fab-kit", "config.yaml")`, a fixed root under the config-home standard. It does **not** honor `$XDG_CONFIG_HOME` and does not use `os.UserConfigDir`. A test pins the path against `XDG_CONFIG_HOME` being set.
- The legacy path is `$HOME/.fab-kit/config.yaml`. `~/.fab-kit/versions/` (the kit cache) does not move.

**Loader (read cascade), for one release:**

| New file | Old file | Reads | Says (stderr, once per process) |
|---|---|---|---|
| present | absent | new | nothing |
| absent | present | **old** | `fab: reading ~/.fab-kit/config.yaml — run \`fab config upgrade --system\` to move it to ~/.config/fab-kit/config.yaml (the old location is read for one more release)` |
| present | present | **new only** | `fab: ~/.fab-kit/config.yaml is ignored because ~/.config/fab-kit/config.yaml exists — delete the old file` |
| absent | absent | neither | nothing |

`fab config show --origin` / `--json` report the path actually read as the system layer's origin detail. hexokit's `fabsysconfig.systemPath` already prefers fab's reported origin detail.

**The move** is done by `fab config upgrade --system` and `--all`:
- old present, new absent: create `~/.config/fab-kit/` (0755), move the file (a `rename`, falling back to copy plus remove across devices), then reconcile the moved file in place (this also deletes the retired keys, §5). Report `moved ~/.fab-kit/config.yaml to ~/.config/fab-kit/config.yaml`.
- both present: never overwrite and never merge. Reconcile only the new file, and report `~/.fab-kit/config.yaml left in place and ignored (~/.config/fab-kit/config.yaml exists) — delete it when done`. The old file is not modified.
- old absent: nothing to move.
- Running it twice leaves the same bytes and prints no new move line.

**Writers.** `fab config set|unset|init --system` and the `fab setup` wizard's system tier write `~/.config/fab-kit/config.yaml`. When only the old file exists, a system-targeted write first performs the same move, so the write never splits settings across two files.

**Unset `$HOME`.** System-targeted commands (`--system` writes, `upgrade --system/--all`) fail with an actionable error: `fab: $HOME is not set; cannot locate ~/.config/fab-kit/config.yaml`. The read cascade keeps today's fail-open behavior (no system layer) so project-only commands still work.

**Strings and headers.** `configupgrade.SystemScaffoldHeader` names the new path. The legacy header is still recognized as generated, so reconcile replaces it. Every `~/.fab-kit/config.yaml` mention in Go help text, comments, `--system` flag descriptions and `fab config explain` prose changes to the new path.

### 7. Docs with the code (plan Rule 7)

- `docs/specs/config.md`: the cascade becomes env > system `~/.config/fab-kit/config.yaml` > project > built-in defaults; the agent keys are removed from the schema; the one-release old-location read is described; `fab config upgrade`'s retired-key deletion and move are described.
- `docs/specs/stage-models.md`: rewrite around what remains. That is the fixed stage→gig-role map, `fab dispatch resolve` as the structured query, the `dispatch.mode` ladder fed by gig's capabilities, and the native/CLI effort asymmetry. The two depth knobs, `clis:`, `agent.profiles`, `agent_presets`, the six fab roles and the default-role profile tables are deleted. Specs are human-curated (Constitution VI), but the Brief explicitly orders this update.
- Other specs that cite `fab agent -o yaml` / `fab resolve-agent` (`glossary.md`, `architecture.md`, `harness-adapters.md`, `skills.md`, `operator.md`, `index.md` rows) are updated where they state current behavior.
- `src/kit/skills/_cli-fab.md`, `_cli-fab-pane.md` and the other skills (§2). The constitution requires the CLI reference partial to be updated with new command signatures.
- `docs/site/skill.md` and `src/go/fab/cmd/fab/skill.md` (synced copy), `README.md`, help-dump expectations (`help_dump_test.go` / `examples_test.go` goldens), and the config **reference fence** in this repo's own `fab/project/config.yaml` (regenerated by `fab config upgrade`).
- Memory: see Affected Memory.

### 8. Tests first (plan Rule 5)

Failing tests are committed first, alone, with a message starting `test:`. The implementation follows in later commits. They use F1's fake `gig` (`internal/gig/gigtest`) and point `$HOME` at a temp dir. No test reads or writes the real `~/.config/gig/`, `~/.fab-kit/` or `~/.config/fab-kit/`. Minimum set, from the Brief:

1. **Migration via `fab config upgrade`**: a file with **all** the old keys (`agent:` with session/workers/profiles/preset, `agent_presets:`, `clis:`, `providers:`) ends with none of them plus one report line each, and other keys and comments are byte-preserved; a file with **none** of them is unchanged; a **second run** is byte-identical and reports nothing; project file and machine file both covered (`--all`).
2. **Machine file move**: old only → moved, then reconciled; **both present** → new reconciled, old untouched, warning printed; neither → no-op; `XDG_CONFIG_HOME` set does not move the path.
3. **Loader fallback**: old only → its `dispatch.*` values are read, with the notice once; both → new values win, with the ignored-notice once; unset `$HOME` on a `--system` write → actionable error.
4. **fab with only `dispatch.*` left in its machine config** resolves dispatch settings from it and prints no legacy notice.
5. **Removed commands exit 2 with a pointer to gig**: `fab agent`, `fab agent apply -o yaml`, `fab agent presets --json`, `fab agent models`, `fab agent -- --resume`, `fab resolve-agent apply`.
6. **`fab dispatch resolve` for each stage** (`intake`, `apply`, `review`, `hydrate`, `ship`, `review-pr`) with a fake gig: asks gig for the mapped role (fake records argv), returns gig's fields verbatim under `result`, and gives the right rung: **native** (no `dispatch:`) for a CLI with `can.native: true` and an aliasable model, **pane or headless** with the right command for `can.native: false` (with and without `$TMUX`); role selectors `session`/`quick` accepted; an alias (`doing`) or unknown selector exits 2; `--model`/`--effort`/`--cli` forwarded only when supplied; a gig error surfaces with gig's message; gig missing gives the fallback plus one notice.
7. **No file under `src/kit/skills/` mentions `fab agent`**: a Go test that walks `src/kit/skills/` (the repo already has docs-guard tests of this kind).
8. Retired registry rows: `fab config set agent.workers codex` / `fab config explain agent_presets` fail as unknown keys.

## Affected Memory

- `runtime/clis-and-profiles`: (modify) The fab-side `clis:` table, depth knobs, profiles, presets, role aliases and `fab agent` / `fab resolve-agent` are gone. What remains is the stage→gig-role map and `fab dispatch resolve` reading gig's answer. Rewrite to present truth, possibly renaming or folding it into `runtime/dispatch` at hydrate.
- `runtime/dispatch`: (modify) New `fab dispatch resolve` query (selector grammar, YAML shape, rung derivation). `start`/`restart` errors point at it.
- `runtime/agent-primitives`: (modify) Drop `fab agent` as a launcher primitive and point at `gig start` / `gig run`.
- `runtime/pane-commands`: (modify) References to `fab agent -o yaml` / `fab resolve-agent` from pane/dispatch docs.
- `runtime/operator`: (modify) Remove `fab agent operator` / alias mentions.
- `_shared/configuration`: (modify) Machine config at `~/.config/fab-kit/config.yaml` with the one-release old-location read; agent keys removed from the schema and cascade; `fab config upgrade` deletes retired keys and moves the file.
- `_shared/context-loading`: (modify) The always-load description of `config.yaml` no longer lists `clis`/`agent.*`.
- `distribution/migrations`: (modify) The new `2.31.2-to-2.32.0` migration, plus `fab config upgrade` as its engine.
- `distribution/setup`: (modify) The setup wizard has no agent questions; the system tier writes the new path.
- `distribution/kit-architecture`: (modify) `defaults.yaml` holds only `dispatch:`; `internal/agentmodels` and the resolver are deleted; the `~/.fab-kit/` layout now means versions only.
- `pipeline/execution-skills`: (modify) Dispatch sites run `fab dispatch resolve <stage> -o yaml`.

## Impact

- **Go (`src/go/fab`)**: large net deletion across `cmd/fab/agent*.go`, `resolve_agent.go`, `resolution.go` (slimmed and kept for dispatch resolve), `setup_wizard.go`, `config*.go`, `workers.go`, `dispatch_start.go`/`dispatch_restart.go` (error text), `internal/agent`, `internal/agentmodels` (deleted), `internal/config` (`config.go`, `preset.go`, `deprecated.go`), `internal/configref`, `internal/configscope`, `internal/configupgrade` (retired keys plus move), `internal/setupcheck`, `internal/spawn`, `internal/gig/legacy.go`, `defaults.yaml`. New: `cmd/fab/dispatch_resolve.go` (+ tests) and hidden removed-command stubs.
- **Kit content (`src/kit`)**: the 8 skill files in §2 and one new migration file. The deployed `.agents/skills/` / `.claude/skills/` copies refresh via `fab sync` and are not edited.
- **Docs**: `docs/specs/config.md`, `stage-models.md` plus other spec mentions, `docs/site/skill.md`, `README.md`, memory files above, and this repo's `fab/project/config.yaml` fence.
- **Breaking surface** (semver minor per precedent, released by the user at R3): `fab agent*` and `fab resolve-agent` exit 2; agent config keys become unknown; the machine config path moves (with a one-release fallback).
- **Cross-repo**: hexokit `main` still calls `fab agent presets --json` / `fab agent models --json` until **H2 (#1223, draft at intake)** merges. R3 must ship hexokit with H2. The plan's R3 text ("confirm `gig who worker` and `fab agent` both follow it") is stale after F2, because `fab agent` exits 2, so the check becomes `gig who worker` / `gig start worker`. The shll config-home standard's "fab-kit exception" paragraph becomes outdated, which is a follow-up in the shll repo and out of scope here.
- **Nothing installs or restarts** (plan Rule 10). Tests never touch the real home config.

## Open Questions

- None blocking. The plan and seven intake answers settle the design (three in Origin, plus four follow-ups: keep the legacy-key notice, move-then-write for system writers, the unset-`$HOME` error only on system-targeted commands, and `key: value` lines for the human form).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the F2 Brief only; plan Decisions/Rules bind (tests first in a separate `test:` commit, binary-run tests with temp `$HOME`, docs with code, nothing installs) | User instruction + plan Rules 1, 5–7, 10 | S:95 R:80 A:95 D:95 |
| 2 | Certain | Add `fab dispatch resolve`, move every skill/spec/memory reference to it, then delete `fab agent -o yaml` | Brief's first bullet, verbatim; plan edit `9e2530d` | S:95 R:70 A:90 D:90 |
| 3 | Certain | Migration logic lives in `fab config upgrade` (deletes retired keys, moves the machine file); the kit migration runs it and verifies | Asked — user chose "In fab config upgrade" | S:90 R:65 A:90 D:90 |
| 4 | Certain | Retired keys are deleted, not parked, by upgrade; parking stays for other unknown keys | Brief says "removes those keys"; confirmed in the migration answer | S:85 R:60 A:85 D:85 |
| 5 | Certain | Both machine files present: new wins, old untouched and ignored, one notice; the move never overwrites or merges | Asked — user chose "New wins, old left" | S:90 R:75 A:90 D:90 |
| 6 | Certain | `fab resolve-agent` is removed with an exit-2 pointer, like `fab agent` | Asked — user chose "Remove it, exit 2" | S:90 R:70 A:90 D:90 |
| 7 | Certain | `fab agent` (all forms incl. `presets`/`models`) exits 2 with a pointer to gig; removed role aliases and `internal/agentmodels` | Brief bullets 2–3; agentmodels has no importers since F1 | S:90 R:70 A:90 D:90 |
| 8 | Certain | Machine path is `$HOME/.config/fab-kit/config.yaml`, no `$XDG_CONFIG_HOME`, pinned by a test; `~/.fab-kit/versions/` stays | Brief + shll config-home standard | S:90 R:70 A:95 D:90 |
| 9 | Confident | `fab dispatch resolve` YAML nests gig's `result` verbatim plus top-level `selector`/`kind`/`role`/`model_alias`/`dispatch` (dispatch absent iff native) | Brief: "the stage's gig role, gig's answer for it (`result` …) and fab's `dispatch` block"; `model_alias` is the native seam skills need | S:75 R:60 A:75 D:70 |
| 10 | Confident | Selector accepts the six stages plus gig's four shipped roles; aliases and anything else exit 2 | fab-proceed resolves prefix steps by `session`/`quick`; Brief deletes aliases | S:65 R:70 A:80 D:70 |
| 11 | Confident | `--cli`/`--model`/`--effort` kept on `fab dispatch resolve`, forwarded to gig only when supplied | Keeps `_preamble.md`'s per-invocation override table working | S:60 R:80 A:80 D:75 |
| 12 | Confident | Retired-key list is `agent` (whole block), `agent_presets`, `clis`, `providers`; provider→cli rename machinery and `FAB_AGENT_*`/`FAB_CLIS`/`FAB_PROVIDERS` env reads deleted | Every `agent.*` child is retired; `providers` is the old spelling of `clis` | S:70 R:65 A:85 D:80 |
| 13 | Confident | Migration file `2.31.2-to-2.32.0.md` (range is a release-owned placeholder) | Migration naming precedent (FROM=released, TO=next minor) | S:60 R:90 A:85 D:80 |
| 14 | Confident | `dispatch.*`, `fab batch`, `fab pane open --cli`/`--provider`, `FAB_DISPATCH_*` env stay untouched | Out of the Brief's scope; F1 Brief: "`dispatch.*` is untouched" | S:70 R:80 A:80 D:80 |
| 15 | Confident | Removed commands are hidden stubs with flag parsing disabled, absent from help/help-dump | Any argv must reach the pointer message, not a cobra unknown-flag error | S:65 R:85 A:80 D:75 |
| 16 | Confident | Setup wizard drops the agent questions; keeps dispatch questions | Keys no longer exist | S:70 R:80 A:85 D:85 |
| 17 | Confident | F2 proceeds while H2 (#1223) is a draft; the release ordering constraint (hexokit with H2 before/with this release) is recorded, not blocked on | Plan: R3 releases both together; merge ≠ release | S:60 R:70 A:65 D:65 |
| 18 | Certain | Keep F1's one-per-process legacy-key/env notice after F2, retargeted to point at `fab config upgrade` | Asked — user chose "Keep, point to upgrade" | S:90 R:85 A:90 D:90 |
| 19 | Certain | System-targeted writers move-then-write when only the old file exists | Asked — user chose "Move first, then write" | S:90 R:75 A:90 D:90 |
| 20 | Certain | Unset `$HOME` is an actionable error for system-targeted commands only; reads stay fail-open | Asked — user chose "System commands only" | S:90 R:80 A:90 D:90 |
| 21 | Certain | Human (non-`-o`) form of `fab dispatch resolve` is one `key: value` line per field, not a parsed contract | Asked — user chose "key: value lines" | S:90 R:90 A:90 D:90 |

21 assumptions (12 certain, 9 confident, 0 tentative, 0 unresolved).
