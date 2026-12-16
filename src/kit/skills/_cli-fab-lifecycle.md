---
name: _cli-fab-lifecycle
description: "Fab CLI reference for workspace commands, configuration, diagnostics, and setup."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Fab CLI Reference — workspace lifecycle

## Contents

- Workspace Command Exit Semantics
- `upgrade-repo` Version Resolution
- fab config
  - fab config explain
  - The config cascade
  - fab config show
  - fab config set / unset
  - fab config init
  - fab config upgrade
- fab doctor
- fab migrations-status
- fab kit-path
- fab setup

## Workspace Command Exit Semantics

`fab sync` and `fab migrations-status` exit `3` when no ancestor contains `fab/project/config.yaml`, even outside Git. Stderr reads `not in a fab-managed repo. Run 'fab init' to set one up`. Branch on `3` for an inapplicable workspace and `1` for an operational failure. `fab upgrade-repo` uses the same message with exit `1`.

| Call form | Caller contract |
|-----------|-----------------|
| `fab init` | A non-empty `FAB_KIT_PATH` produces an unset-first error before repo checks, download, or writes. Otherwise a Git repo is required before download or writes: `fab init requires a git repository — run 'git init' first`. Sync failures are fatal. |
| `fab upgrade-repo [<version>] [--latest]` | A non-empty `FAB_KIT_PATH` is refused before resolution or writes. Sync must succeed before `fab/.fab-version` is stamped or `Updated: x -> y` is printed. On sync failure, stderr says `sync failed: ... — run 'fab sync' to repair, then re-run 'fab upgrade-repo'`. Retry after repairing sync. After stamping, the upgrade runs `fab config upgrade` with the pinned engine. An engine without that verb triggers a reminder and the upgrade continues. |
| `fab sync [--shim \| --project]` | Full sync and `--shim` deploy the portable agents directory. Claude Code and OpenCode deployment require their CLIs unless `FAB_AGENTS` overrides detection. A missing Claude CLI prints `Skipping Claude Code: claude not found in PATH` and preserves the target. `--project` alone runs project scripts only. Passing both flags exits `1` before sync starts with `ERROR: --shim and --project are mutually exclusive`. |
| `fab update [--skip-brew-update]` | When `shll` is on `PATH` and the binary is shll-managed (`shll/libexec` or `shll/bin`) or Homebrew-installed (`/Cellar/`), delegates up to `shll update fab-kit`, streams stdio, ignores `--skip-brew-update`, and returns `shll`'s exit code. When `shll` is absent, a `/Cellar/` install falls back to unbounded Homebrew (`brew update` unless `--skip-brew-update`, `brew info`, `brew upgrade` only when outdated), while a shll-managed install exits non-zero. An unmanaged/dev installation prints manual-update guidance and exits `0`. |

With `FAB_KIT_PATH` set, sync uses the absolute override directory and prints `kit: <dir> (FAB_KIT_PATH override)`. It skips the version guard and cache download. An invalid override fails without cache fallback. Otherwise sync refuses to continue with a workspace binary older than `fab/.fab-version`. If it updates that binary, it prints `Re-running with fab-kit vX...` and re-execs the updated binary with the same arguments, so one `fab sync` (or `fab init` / `fab upgrade-repo`, which reach the same guard) completes on the new code. The re-exec happens at most once (`FAB_KIT_REEXEC` loop guard). When it cannot happen, sync exits non-zero with `fab-kit was updated to vX — re-run 'fab sync'`. Failed updates print the remedy. Skill deployment failures produce per-skill `WARN:` diagnostics and a `failed N` tally. Deployment, deployment-manifest, and scaffolding write failures are fatal. Sync prunes only previously managed project skills. At user level it removes only the retired generated skill stubs with the expected marker and name. It preserves foreign files and symlinks, removes the directory only if empty, and reports cleanup failures as warnings.

Uncached kit assets download on demand. Downloads have HTTP timeouts and concurrent consumers of one version share a single install. Checksum mismatches refuse installation. A release without `SHA256SUMS` installs with a warning.

## `upgrade-repo` Version Resolution

| Invocation | Selects |
|------------|---------|
| `fab upgrade-repo <version> [--latest]` | The explicit version, even with `--latest` |
| `fab upgrade-repo --latest` | The newest published GitHub release |
| `fab upgrade-repo` | The installed binary's version. An unstamped `dev` binary requests the newest published release. |

Explicit and stamped versions resolve offline. Fetching an uncached target still requires a download.

## fab config

Use `fab config <verb> --help` for flags and examples. The field registry is exposed by `fab config explain`.

**Retired agent settings.** The whole `agent` block (including `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`), `agent_presets`, `clis`, and `providers` are unknown configuration keys. `fab config upgrade` deletes these live top-level blocks with their values and leading comments, issuing one `removed retired key "<key>" (...)` report per block. Commented examples stay in place. Agent resolution reports ignored retired settings once per process, including the `FAB_AGENT_*`, `FAB_CLIS`, and `FAB_PROVIDERS` environment variables. `FAB_AGENTS` selects sync targets and has no config-cascade meaning. Set agent preferences with `gig preset`. Upgrade imports nothing into gig.

### fab config explain `[key]` (`reference` alias)

`fab config explain [key] [--json]` works from any directory and reads no live config. A known dotted key resolves to its owning segment or matching metadata rows. Unknown keys fail operationally and name the key. Extra positional arguments are usage errors.

The output is byte-stable for a binary version. JSON rows carry `key`, `default`, `description`, `scope`, `advertise`, and optional `renamed_from`. `default` is the built-in effective default. Example values in the YAML reference can differ, as with `source_paths` and `test_paths`. Fields with `advertise: false` appear in the reference even when the project scaffold omits them.

### The config cascade (environment > system > project > defaults)

The system tier outranks the project tier. The lookup order is:

1. Environment variables for registered keys. Names are `FAB_` plus the uppercased dotted key with dots replaced by underscores.
2. System config at `~/.config/fab-kit/config.yaml`. This path ignores `$XDG_CONFIG_HOME`. If only `~/.fab-kit/config.yaml` exists, it is read with a notice. If both exist, only the new file is read and the old path is reported as ignored. See § fab config upgrade for relocation.
3. Project config at `fab/project/config.yaml`. Outside a project, this tier is absent.
4. Built-in defaults.

Maps merge per leaf and lists and scalars replace. Empty leaves (`null`, `""`, `[]`, `{}`) fall through at every tier, including the environment. `false` and `0` override lower tiers.

System and environment overrides honor only keys with `scope: system` or `scope: both` in `fab config explain`. A project-scoped override is skipped with a `fab: warning:` on stderr. Unknown environment keys are ignored. Values are parsed as YAML, including collections. Whitespace-only, comment-only, multi-document, bare date, and malformed environment values warn and are skipped. Malformed or unreadable system config warns and falls through. Malformed project config errors. Warnings leave stdout and exit status intact.

### fab config show `[key] [--origin] [--json]`

Unknown keys fail and name the key on stderr, with empty stdout. The query works outside a fab repo using the project-free cascade.

Without `--origin`, stdout is the composed YAML or selected scalar, list, or YAML subtree. With `--json` those forms are a single object or typed value plus a newline. Unkeyed text with `--origin` prints one winner per leaf as `key = value  # <label>`. The label is `default`, the actual file path, or `$NAME` for an environment variable. A keyed read prints the full stack as `key = value  # <source>  (effective|shadowed)`, winner first. Its source is `default`, `system <path>`, `project <path>`, or `env $NAME`.

With `--origin --json`, rows carry `key`, `value`, `origin`, `origin_detail`, and `status`. Map selections drill down to leaves. Unkeyed queries report winners. Keyed queries report each leaf's stack, winner first. `origin` is `env`, `system`, `project`, or `default`. `origin_detail` is the variable name without `$`, the absolute path, or `""` for the default. A map-valued variable uses its registered name for all reported leaves. `status` is `effective` or `shadowed`.

A known key with no defining tier prints `key = null  # (no tier defines this key)` in a text stack and `[]` in JSON. If a higher-tier scalar replaces its ancestor map, the requested descendant has one effective row with `value: null` and the replacing tier's provenance.

### fab config set / unset

```text
fab config set <key> <value> [--system]
fab config unset <key> [--system]
```

`--system` accepts only `scope: system` and `scope: both` keys and works outside a repo. A system-targeted write relocates an old file when needed as described in § fab config upgrade. A missing `$HOME` produces `ERROR: $HOME is not set; cannot locate ~/.config/fab-kit/config.yaml`. Unknown keys fail with the key name and a pointer to `fab config explain`.

`set` accepts documented scalar leaves and single-line, comment-free YAML scalars. Structural keys and collections require a manual edit. Null and parsed empty values such as `''` and `""` refuse with an `unset` hint. A kind error takes precedence over range validation. Domain checks run before writes for both `set` and `fab setup`. An out-of-domain value produces an `ERROR:` naming the key, value, and accepted domain.

| Key | Accepted |
|-----|----------|
| `dispatch.mode` | `pane`, `native`, `headless` |
| `dispatch.column_width` | integer 1–99 |
| `dispatch.min_cols`, `dispatch.min_rows` | integer ≥ 1 |
| `dispatch.reap_done` | bool |

Reads of hand-edited out-of-range dispatch values warn and use built-in defaults. `unset` can repair an override of any value kind. If a higher tier wins, `set` still exits `0` with `fab: warning: <key> is shadowed by <origin> — the written value is not in effect` on stderr. Unsetting a known key absent from the target is a successful no-op. If another file supplies it the notice names that file and the removal command. For an environment override the notice names the variable and explains that `unset` cannot remove it.

### fab config init `[--system] [--print] [--force]`

Bare init selects the project target. Explicit `--project` and `--system` are mutually exclusive. See `fab config init --help` for project seed flags and preview or overwrite behavior. An overwrite refusal names the existing path. The system scaffold is inert until fields are uncommented.

`fab init` invokes this command to generate project config. If the installed engine lacks the command, initialization fails with upgrade guidance and writes no fallback config.

### fab config upgrade `[--project|--system|--all] [--check]`

Target flags are mutually exclusive. Bare and `--all` runs require a fab repo. `--system` is repo-free. `--all` labels each target with its own `project:` or `system:` line.

Live recognized overrides and their comments are preserved even when a value equals the default. Retired settings follow the rule in § fab config. Other unknown live keys are parked once in a comment block below the managed reference. A recognized rename carries the live value unless the destination key is already set, in which case the skip is reported. Content below the reference remains available and is reconciled as live config. Reconciliation refuses invalid YAML without replacing the file.

System reconciliation moves `~/.fab-kit/config.yaml` to `~/.config/fab-kit/config.yaml` if only the old file exists. When both exist, it reconciles the new file and leaves the old one in place with an advisory. The cached versions stay in `~/.fab-kit/versions/`.

`--check` never writes or moves files. It reports the same proposed reconciliation, including migration from the old system location, and exits `1` on drift in any selected layer. A missing target also counts as drift. Clean targets report `<path> already up to date (kit <version>)` and exit `0` when all selected targets are clean.

## fab doctor

`fab doctor [--porcelain]` works before project config exists. It checks git, fab, bash, yq v4+, jq, gh, and direnv including shell hooks. Exit status is the failure count. In normal output a pass is `  ✓ {tool} {version}`, a missing prerequisite is `  ✗ {tool} — not found` with an install hint, and a final line summarizes the result. If set, `FAB_KIT_PATH` is echoed as `kit: <absolute-dir> (FAB_KIT_PATH override)` even when the path would fail a kit read. It does not affect the failure count. Porcelain emits only errors. Empty stdout and exit `0` indicate a clean check.

## fab migrations-status

The read-only query `fab migrations-status [--json]` compares `fab/.kit-migration-version` with the engine version in the kit selected by `FAB_KIT_PATH` or the project pin. Invalid override directories fail without cache fallback. See `fab-setup.md` § Migrations Step 1 for JSON parsing.

Human output reports `Local version` and `Engine version`, then `No migrations apply.` or `Migrations to apply (N):` with ordered `[i/N] FROM -> TO (file)` entries. Gap skips and overlap warnings follow the list. Exit `0` means a successful query, including a reported overlap or an empty chain. Read and discovery failures exit `1`. The unmanaged-repo case exits `3` as described in § Workspace Command Exit Semantics.

## fab kit-path

`fab kit-path` prints the absolute kit directory followed by exactly one newline. A non-empty `FAB_KIT_PATH` takes priority over the engine's sibling `kit/` directory. A bad override exits non-zero and names the variable on stderr without falling back. Success exits `0`. Use `$(fab kit-path)/templates/` and `$(fab kit-path)/migrations/` to reach deployed assets.

## fab setup

`fab setup [--defaults] [--project]` reconciles an existing system scaffold before the wizard. A missing scaffold stays missing and a reconciliation error warns and continues. The wizard defaults to the system tier. `--project` requires a fab repo. Non-TTY stdin requires `--defaults`, which skips preference writes. The wizard can still refresh an existing system scaffold.

The wizard asks for `dispatch.mode` using the viable choices for the environment. It offers `dispatch.column_width` and `dispatch.reap_done` in the advanced section. Prompts show each effective value and origin. Accepting all defaults leaves preferences untouched. Changed answers get a before/after summary and confirmation before writes, with the same shadow warnings as `fab config set`. Configure agent selection with `gig preset`.

`fab setup check` is read-only, launches no panes or agents, and works outside a fab repo without a project pin. It reports:

- The CLIs gig resolves for `session`, `worker`, `review`, and `fast`, including custom CLIs. Missing selected binaries are failures. Unselected CLIs are informational. Without gig, resolution uses the Claude Code fallback.
- `$TMUX` presence, missing `gh` or `yq` warnings, and optional `hexokit` availability.
- Binary, cached kit, and project-pin versions. Skew warns and a `dev` version is reported without comparison.
- `dispatch.mode` viability for the configured worker. A reachable lower rung warns with the descent reason. No reachable rung is a failure.

Exit `0` means healthy or warnings only, `1` means a failure, and `2` means a usage error.
