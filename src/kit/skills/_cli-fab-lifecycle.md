---
name: _cli-fab-lifecycle
description: "Fab CLI reference for workspace commands, configuration, diagnostics, and setup."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Fab CLI Reference — workspace lifecycle

> `/fab-setup` and workspace-command callers use this reference for workspace exit behavior, version resolution, configuration, diagnostics, and setup.

## Contents

- Workspace Command Exit Semantics
- `upgrade-repo` Version Resolution
- fab config
- fab doctor
- fab migrations-status
- fab kit-path
- fab setup

---

## Workspace Command Exit Semantics

Lifecycle commands fail loudly — a non-zero exit is the failure signal scripts and skills rely on. **Exception**: `sync` and `fab-kit migrations-status` reserve a distinct exit `3` for the "not a fab-managed repo" precondition (see the `sync` row and the `fab migrations-status` section) — that is *not* a failure but a "not applicable here" signal, so a caller branching on the exit code MUST treat exit `3` separately from the generic exit `1` = failure. All other lifecycle failures use the generic non-zero (exit `1`) path.

| Command | Failure behavior |
|---------|------------------|
| `init` | Refuses to run while `FAB_KIT_PATH` is non-empty, with an unset-first error before repository checks, downloads, config writes, or version stamps. Otherwise requires a git repository — exits non-zero with `fab init requires a git repository — run 'git init' first` BEFORE any download or config write. Sync failure during init also exits non-zero |
| `update` | Exits `0` with a degrade message (`fab-kit was not installed via Homebrew` + manual-update guidance) when the binary is not brew-installed (go-install/manual/CI) — not brew's to upgrade, so not a failure (shll update standard: exit non-zero only on genuine failure; keeps a composed `shll update` run honest). Exits non-zero only on genuine brew failure (`brew update`/`brew info`/`brew upgrade`); brew runs unbounded — no timeout, no kill path (the standard forbids SIGKILLing a package manager mid-transaction). Internally `Update()` still returns the `ErrNotBrewInstalled` sentinel — the exit-0 mapping is command-layer only, so `sync`'s version guard keeps treating a too-old non-brew binary as a guard failure |
| `upgrade-repo` | Refuses to run while `FAB_KIT_PATH` is non-empty, before resolution, cache, sync, config, or version-stamp work, because release-stamping arbitrary override content would mix kit provenance. Otherwise runs sync first, then (only AFTER sync succeeds) stamps `fab/.fab-version` and auto-runs `fab config upgrade` against the pinned fab-go to reconcile `config.yaml`'s reference fence (fail-open: a fab-go predating the subcommand prints a reminder and the upgrade continues). On sync failure: exits non-zero with `sync failed: ... — run 'fab sync' to repair, then re-run 'fab upgrade-repo'`, never prints `Updated: x -> y`, stamps nothing, and a re-run retries (no "Already on the latest version" short-circuit of the broken state). **Unaffected by the sync/migrations-status exit-`3` contract**: run outside a fab-managed repo, `upgrade-repo` still exits the generic `1` with the same `not in a fab-managed repo. Run 'fab init' to set one up` stderr message — it deliberately does NOT use `RequireManagedRepo()`/exit `3`, because its guard tolerates a repo with a `config.yaml` but no resolvable pinned version (a partially-managed, not fully-unmanaged, state), a distinct semantic left out of scope. Do not conflate the two: only `sync` and `migrations-status` carry the exit-`3` signal |
| `sync` | Full sync and `--shim` deploy the portable agents directory. Claude Code and OpenCode targets are gated on their CLIs (`FAB_AGENTS` overrides PATH lookup). A missing Claude CLI prints `Skipping Claude Code: claude not found in PATH` and preserves existing Claude content; the same gate skips Claude settings scaffolding and legacy agent cleanup. When `FAB_KIT_PATH=<dir>` is non-empty, resolves it to an absolute existing directory, prints `kit: <dir> (FAB_KIT_PATH override)`, serves scaffolding/skills from it, and skips both the version guard and `EnsureCached`; invalid overrides fail loudly without cache fallback, while prerequisites, deployment, direnv, project scripts, flags, and failure propagation remain unchanged. With no override, cache behavior is byte-identical. After each fired target's deploy succeeds, sync writes a whole-file-owned generated `.gitignore` inside the target listing exactly the skills it deployed (`/{name}/` or `/{name}.md` entries plus the self-entry); that file doubles as fab's ownership manifest, so stale pruning removes an entry only when the previous manifest recorded it AND the kit no longer ships it — user-added entries are never pruned, and a target with no manifest yet prunes nothing (printing a one-line note when non-kit entries exist). Exits non-zero when any skill deployment write fails (per-skill `WARN:` lines on stderr, `failed N` in the agent tally), when a manifest write fails, or when scaffolding writes fail. When the version guard trips and the auto-update lands (the `fab-kit` on PATH now meets the pin), it prints `Re-running with fab-kit vX...` and replaces the process with that binary, same arguments — so one `fab sync` (or `fab init` / `fab upgrade-repo`, which reach the same guard) completes on the new code. The re-exec happens at most once (`FAB_KIT_REEXEC` loop guard); if it cannot happen (exec failure, or the guard trips again inside a re-exec'd process) the run exits non-zero with `fab-kit was updated to vX — re-run 'fab sync'`. Every other trip exits non-zero with actionable too-old instructions (non-brew install, Homebrew tap release lag) — the guard never continues on a binary older than the pinned version (`fab/.fab-version`, the sole version source). **Branchable exit code** (mirroring the pane family's use of distinct branchable exit codes — though with the opposite polarity: for the pane verbs exit `3` is the real failure and `2` the benign signal, whereas here `3` *is* the benign "not applicable" signal and no exit `2` is involved): run outside a fab-managed repo (no `fab/project/config.yaml` on any ancestor), `sync` prints `not in a fab-managed repo. Run 'fab init' to set one up` to stderr and exits `3` — a distinct "not applicable here" signal, NOT the generic `1` = failure — so callers (e.g. `wt`'s default init, operator scripts) can branch on "not a fab-managed repo" vs. "a real sync failure" without replicating fab's config walk-up. This holds unconditionally, including outside any git repository: the managed-repo check is a `config.yaml` walk-up gated before the git-root resolution, so `sync` is symmetric with `fab-kit migrations-status` (which has no git precondition). The value is the `internal.ExitNotManaged` constant, shared with `fab-kit migrations-status` (below) via `RequireManagedRepo()`. Genuine sync failures above stay exit `1`. **Retired user-level skill cleanup**: full sync and `--shim` check both `~/.agents/skills/fab-operator/` and `~/.claude/skills/fab-operator/` and remove a regular `SKILL.md` only when it carries fab's generated-by marker and `name: fab-operator`; the directory is removed when empty. Foreign files, symlinks, and non-empty directories are preserved, and cleanup failures are warnings only |

- `fab sync --shim` runs only the shim steps (prerequisites, version guard, cache, scaffold, skill deployment, direnv). `fab sync --project` runs only project sync scripts.
- `fab update --skip-brew-update` skips the `brew update` tap-metadata refresh. It checks the version with `brew info` and runs `brew upgrade` only if an update is needed.

The auto-download path (any uncached `fab <cmd>`) is bounded by HTTP timeouts, serialized per version via an advisory lock, installed atomically (temp dir + rename), and verified against the release's `SHA256SUMS` asset — checksum mismatch refuses to install; releases predating checksum publishing install with a stderr warning.

---

## `upgrade-repo` Version Resolution

`fab upgrade-repo` resolves its target version by this precedence (first match wins):

| Invocation | Resolves to | Network? |
|------------|-------------|----------|
| `fab upgrade-repo <version>` | the explicit `<version>` (wins over everything; `--latest` is ignored when an arg is given) | No |
| `fab upgrade-repo --latest` | the newest published GitHub release (`releases/latest`) — the pre-2.3.x default, now opt-in | Yes |
| `fab upgrade-repo` (no arg) | the **installed binary's own version** (offline, authoritative) — reconciles the repo's kit to the `brew`-installed `fab-kit` | No |
| `fab upgrade-repo` when the binary is `dev`/unstamped | falls back to the newest GitHub release (a `just build` shim has no real release tag to sync to) | Yes |

The no-arg default is offline-first: it answers "match my repo to the installed binary" without a GitHub round-trip, avoiding the unauthenticated API rate limit (60 req/hr/IP, surfaced as a misleading `HTTP 403`). Use `--latest` to deliberately discover and jump to the newest upstream release. The *fetch* of a resolved-but-uncached target still downloads on demand; only *resolution* is offline.

---

## fab config

`config` is a six-verb command group: `show`/`explain` inspect, `set`/`unset` surgically modify, and `init`/`upgrade` own whole-file lifecycle.

> **The agent keys are gone.** `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`, `agent_presets`, `clis` and the pre-2.31 `providers` are retired — these verbs reject them as unknown keys, and `fab config upgrade` deletes any that a file still carries. gig chooses agents (`gig preset`); the one agent-related setting fab keeps is `dispatch.*`.

```
fab config explain [key]      # registry documentation; --json for field rows
fab config show [key]         # effective config; --origin adds provenance, --json is machine-readable
fab config set <key> <value>  # set one project override; --system targets user config
fab config unset <key>        # restore inheritance; --system targets user config
fab config init               # generate fab/project/config.yaml from the registry (--print previews, --force overwrites)
fab config init --system      # write ~/.config/fab-kit/config.yaml scaffold (same --print/--force)
fab config upgrade            # reconcile fab/project/config.yaml (repo required; --project is explicit)
fab config upgrade --system   # reconcile ~/.config/fab-kit/config.yaml, moving it from ~/.fab-kit/ first (works outside a repo)
fab config upgrade --all      # reconcile both layers (repo required); --check probes either for drift
```

### fab config explain `[key]` (`reference` alias)

Pure query (no side effects, no file writes) — prints a **fully-commented reference `config.yaml`** to stdout, documenting every available option so users can discover the whole schema from one place.

```
fab config explain            # commented YAML (default)
fab config explain --json     # machine-readable field table
fab config explain <key>      # owning rendered segment only
```

Accepts at most one dotted key. A keyed query resolves rows rendered inside a shared segment to that owning segment; keyed `--json` returns the matching owning row(s) in the same array shape. Unknown keys fail non-zero naming the key. `reference` remains an invisible Cobra alias so historical pointers keep working. Runs from any directory — it reads no project config and depends on no environment state.

**Generated from a per-field metadata table, not hand-written**: the reference is generated by walking an ordered **per-field metadata table** (`internal/configref`) — each row carries the field's canonical `default`, expected YAML value kind, `description`, `scope` (`project`/`system`/`both`), `advertise` flag, and `renamed_from` carry-forward. Every default that has a canonical Go symbol is sourced from that symbol (the `dispatch.*` defaults from the embedded `defaults.yaml`, the pipeline stage names via `agent.StageNames`), so there is no second copy of those values and the shown defaults **cannot drift**. A field's `default` is the canonical built-in default, not the value the reference shows as an example: `source_paths`/`test_paths` render an example but their binary default is empty. The generated reference this command prints IS the deployed schema.

**`--json`**: emits the same public field table as a flat, deterministic JSON array (table/rendering order) — per-field objects `{key, default, description, scope, advertise, renamed_from}` with `renamed_from` omitted when empty. Expected kind remains an internal validation signal, so this established JSON wire shape is unchanged. Both renderings are pure and byte-stable; the JSON key set is guarded against drift from the YAML reference's documented keys.

**Full schema coverage**: covers BOTH the binary-consumed keys (modeled on the `Config` struct) AND the skill-consumed keys (read by markdown skills, invisible to Go reflection) — `project.*`, `source_paths`, `test_paths`, `true_impact_exclude`, `checklist.extra_categories`, `consolidate.detectors`, `docs_index.roots`, `dispatch.mode` + `dispatch.column_width` + `dispatch.min_cols` + `dispatch.min_rows` + `dispatch.reap_done`, `stage_hooks.*`. (The agent keys — `agent.*`, `agent_presets`, `clis` — were retired when gig took over agent choice; `review_tools` was retired outright in 2.29.0 with no destination — fab no longer requests reviews; `branch_prefix` was retired outright in 2.20.0 — `fab batch switch` names branches by the change folder name; `fab_version` moved OUT of config.yaml to the plain-text sibling `fab/.fab-version` in 2.15.0.) Baseline keys appear live with example values; the opt-in override block `stage_hooks` appears commented-out, so uncommenting is opting in. **The reference is the FULL schema; a project's managed fence is slimmer** — some rows are `advertise: false`, documented here but not scaffolded into every repo (see § fab config upgrade).


**Output**: byte-stable for a given binary version (same convention as `fab resolve`). The emitted document round-trips — its live keys parse cleanly back into `Config`.

**Exit code**: 0 on success. Unknown keys fail operationally; more than one positional argument is a usage error. Writes no file.

### The config cascade (environment > system > project > defaults)

`fab config show` and `show --origin` display the **effective** config after resolving the four-tier cascade the loader (`internal/config.LoadPath`) applies to *every* config read:

1. **environment** — YAML-valued variables derived generically from registry keys (highest precedence)
2. **system** — `~/.config/fab-kit/config.yaml` (user-global, all repos on the machine; a fixed root that does not honor `$XDG_CONFIG_HOME`). For one more release the loader reads the old `~/.fab-kit/config.yaml` when the new file is absent, saying so once per process; when both exist it reads only the new file and says the old one is ignored. `fab config upgrade --system` moves the old file. `fab config show --origin` reports the path actually read
3. **project** — `fab/project/config.yaml`
4. **built-in defaults** — the Go tables in the binary

**The system tier outranks the project file**, so a personal machine-wide preference beats a repo's committed suggestion. Scope enforcement is what makes that safe: only preference-class fields (`scope: system`/`both`) are honored in the system file at all, so a semantics-class key (`source_paths`, `test_paths`, `stage_hooks`, …) is untouched by the order and the repo stays reproducible for teammates and CI.

Tiers merge **per leaf**: maps merge per-key, lists replace (never concatenate), scalars replace, and each leaf takes the value of the highest tier that defines it **non-empty**. An **empty leaf — `null`, `""`, `[]`, `{}` — falls through** to the tier below instead of shadowing it, at every tier including the environment; there is no explicit-null override. `false` and `0` are real values and are never skipped (a `dispatch.reap_done: false` resolves `false`). Environment names are mechanically `FAB_` + the uppercase dotted registry key with `.` replaced by `_`; values are parsed as YAML, so scalars, lists, and maps retain config types. The loader walks only the ordered registry keys, honors only `scope: system`/`both`, treats an empty value as unset, and fails open: a malformed value or project-scoped override emits a `fab: warning:` on stderr and is skipped; unrelated/unknown `FAB_*` variables are never scanned. The retired `FAB_AGENT_*`, `FAB_CLIS` and `FAB_PROVIDERS` variables are no longer read (fab says once per process that they are ignored and that `gig preset` replaces them); the similarly named `FAB_AGENTS` is unrelated and has no config meaning. The file-layer behavior is otherwise unchanged: an absent or malformed/unreadable system file is skipped (with a warning for malformed/unreadable), while a malformed *project* file still errors. Warnings never change stdout contracts or exit codes.

### fab config show `[key] [--origin] [--json]`

Pure query (no file writes) for the current repo. Config resolves over a four-tier cascade — environment > system `~/.config/fab-kit/config.yaml` > project > built-in defaults — with per-leaf deep merge and empty-skip (an empty value never overrides a set one).

| Mode | Output |
|------|--------|
| `fab config show` | Fully composed environment-over-system-over-project-over-built-in-defaults config as YAML |
| `fab config show --origin` | Effective values including defaults, WINNER only — one line per leaf with origin `$ENV_VARIABLE` / `system path` / `project path` / `default`; map fields (`dispatch`, `stage_hooks`) drill down per key |
| `fab config show <key>` | Effective value including the built-in default; scalar/list values are raw, map values are YAML subtrees |
| `fab config show <key> --origin` | The key's FULL STACK — one line per tier that defines it, highest first, as `key = value  # <tier> <label>  (effective\|shadowed)`; a map-valued key drills down per leaf, each leaf listing its own tiers |
| `fab config show --json` | The composed config as ONE JSON object, typed values |
| `fab config show <key> --json` | The key's effective value as one JSON value (string, number, bool, array, object, or `null`) |
| `fab config show --origin --json` | JSON array of leaf rows, WINNER only — the same leaves and order as the text form |
| `fab config show <key> --origin --json` | JSON array of leaf rows forming the key's full stack, winner first (a map-valued key drills down per leaf) |

```
fab config show                        # fully composed effective config as YAML
fab config show --origin               # each field: value + origin ($ENV_VARIABLE / system path / project path / default)
fab config show dispatch.mode          # one effective value
fab config show dispatch.mode --origin # every tier that defines it, winner first
fab config show --origin --json        # machine-readable provenance, one typed row per leaf
```

The keyed `--origin` listing is the answer to "why is my override not taking effect" — a shadowed tier is printed rather than inferred:

```
dispatch.mode = pane      # env $FAB_DISPATCH_MODE  (effective)
dispatch.mode = headless  # system /home/u/.config/fab-kit/config.yaml  (shadowed)
dispatch.mode = native    # default  (shadowed)
```

Accepts at most one known dotted key; unknown keys fail non-zero naming the key (nothing is printed to stdout). Works with or without a fab repo: outside a project it degrades to the project-free tiers (environment > system > built-in defaults) instead of failing. Writes no file. Bare output is the fully composed YAML view; `--origin` changes presentation by adding provenance, not composition.

**`--json` is a pure format switch** over the four forms above — same leaves, same order, same semantics; text output is byte-unchanged without it. Every document is one JSON value plus a trailing newline, indented two spaces like `fab config explain --json`. Values are **typed** (an int prints `45`, a bool `true`, a list a JSON array) — never a pre-rendered string. The two `--origin --json` forms share one row schema:

```json
{
  "key": "dispatch.mode",
  "value": "pane",
  "origin": "env",
  "origin_detail": "FAB_DISPATCH_MODE",
  "status": "effective"
}
```

| Field | Meaning |
|-------|---------|
| `key` | Dotted leaf key |
| `value` | The leaf's value, typed (string / number / bool / array / `null`) |
| `origin` | The tier supplying the row: exactly one of `default`, `env`, `system`, `project` |
| `origin_detail` | The environment variable NAME without `$` (a leaf under a map-valued env row names the registry-row variable, e.g. `FAB_STAGE_HOOKS`), the absolute file path for `system`/`project`, or `""` for `default`. Always present |
| `status` | `effective` or `shadowed`. Every row of the winner-only form is `effective`; in the keyed full-stack form the first row per leaf is `effective` (the winner) and the rest `shadowed` |

The keyed full-stack form lists, per leaf, one row per defining tier, winner first:

```json
[
  {"key": "dispatch.mode", "value": "pane",     "origin": "env",     "origin_detail": "FAB_DISPATCH_MODE",                   "status": "effective"},
  {"key": "dispatch.mode", "value": "headless", "origin": "system",  "origin_detail": "/home/u/.config/fab-kit/config.yaml", "status": "shadowed"},
  {"key": "dispatch.mode", "value": "native",   "origin": "default", "origin_detail": "",                                   "status": "shadowed"}
]
```

Edge cases mirror the text form: a key no tier defines prints `[]`; a descendant whose ancestor a higher tier replaces with a non-map prints exactly one row — the requested key, `value: null`, the replacing tier's `origin`/`origin_detail`, `status: effective`.


### fab config set / unset

```
fab config set <key> <value> [--system]
fab config unset <key> [--system]
```

Both route through `internal/configupgrade`'s comment-preserving path splicer and atomic writer; neither marshals the whole document. `set` accepts only documented **scalar leaves** and a single-line, comment-free YAML scalar value (`string`, `bool`, `int`, or `float`). It refuses structural map keys, collection-valued leaves, collection/null values, multiline input, and YAML comments with an explicit manual-edit remedy. An **EMPTY value is refused** as well, naming `fab config unset` as the verb that was meant: an empty leaf falls through to the next tier and can never be effective, so writing one is never what a user wants. The test is applied to the **parsed** value, not to the argument string, so the quoted-empty spellings (`''`, `""`) and an explicit `null` are refused alongside a blank or whitespace-only argument. Fence-only deep fields materialize every ancestor from the registry renderer before the scalar is inserted.

A `set` whose key a **higher tier already defines** still writes and still exits 0, but prints a `fab: warning:` on stderr naming the tier that wins (`fab: warning: dispatch.mode is shadowed by env $FAB_DISPATCH_MODE — the written value is not in effect`). Writing `--system` over a project-file value is NOT shadowed — the system tier outranks it.

`unset` stays kind-ungated so it can repair any current value shape, removes only the live override, and lets the fence advertise the field again. Unsetting a known absent key exits 0 with a notice that names the tier where the key IS live and the command that would remove it (`live in system ~/.config/fab-kit/config.yaml — use: fab config unset dispatch.mode --system`; for an environment tier it says so and notes that `unset` cannot remove a variable). A key supplied only by the built-in default gets the bare no-op notice. The shared value parser remains collection-aware (flow or block style) solely because environment overlays accept lists and maps; that broader ENV contract does not widen `set`. Relative to the pre-2.17.3 env layer, four degenerate spellings now warn-and-skip instead of resolving to surprising values: whitespace-only, comment-only, multi-document, and bare-date (`!!timestamp`) env values are rejected per-variable, fail-open.

**Value-domain validation** (write-time only). After the kind check, `set` — and the `fab setup` wizard's writes — refuse a value outside the key's accepted set or range, exiting non-zero with an `ERROR:` line that names the key, the value, and the accepted set, and writing nothing:

| Key | Accepted |
|-----|----------|
| `dispatch.mode` | `pane`, `native`, `headless` |
| `dispatch.column_width` | integer 1–99 |
| `dispatch.min_cols`, `dispatch.min_rows` | integer ≥ 1 |
| `dispatch.reap_done` | bool (already enforced by the kind check) |

A value that does not parse as the key's kind (`dispatch.column_width abc`) still reports the kind error. The READ path is unchanged and stays fail-open: a hand-edited out-of-range value degrades with a `fab: warning:` to the built-in default (an invalid `dispatch.mode` falls back to `native`). `unset` never inspects a value — it is the repair path.

The shadow warning and `unset`'s live-tier notice resolve the read model the way `show` does, so they fire from a directory outside any fab project too (project-free tiers: environment > system > defaults).


Without `--system`, the target is `fab/project/config.yaml`. With it, the target is `~/.config/fab-kit/config.yaml`; only `scope: system`/`both` keys are accepted, and a missing file is created with the canonical fence-owned system header inside its managed reference fence. Live keys stay above that fence, and `set --system` / `unset --system` regenerate it through the same target-aware writer as upgrade. When only the old `~/.fab-kit/config.yaml` exists, a system-targeted write first moves it (so settings never split across two files). A `$HOME` that is not set is an actionable error for system-targeted commands (`ERROR: $HOME is not set; cannot locate ~/.config/fab-kit/config.yaml`). Unknown keys — including the retired agent keys — fail naming the key and point to `fab config explain`.

### fab config init `[--system] [--print] [--force]`

Bare `fab config init` selects project mode. `--project` is retained for compatibility; `--system` selects the system scaffold, and passing both explicit flags errors.

**`--system`** writes a `~/.config/fab-kit/config.yaml` **scaffold** — **only** the system-overridable fields (`scope: system`/`both` — today `dispatch`), **all commented inside a managed fence** whose preamble carries the canonical precedence header — generated from the same per-field metadata table as `fab config explain` so it cannot drift from the schema — rendering each field's SHORT file-bound advert (see § fab config upgrade), not the explain essays. It is the user's answer to "what can I safely override at the system level".

**`--project`** generates a fresh `fab/project/config.yaml` from the registry — the retirement path for the hand-maintained scaffold `config.yaml` (deleted in 2.15.0). It writes the **A-class identity fields** (`--name`, `--description`, `--source-path` repeatable, `--test-path` repeatable) **live** above the managed reference fence, then the fence of commented C fields. No `agent:` key is pinned (presence=intent — an init-pinned knob or role profile would be an accidental override that stops tracking fab-kit's defaults). It shares the same fence renderer as `fab config upgrade`, so a generated file and an upgraded file carry a byte-identical fence. This is the shell-out target `fab init` (the fab-kit binary) calls to bootstrap a project config; when the installed fab-go predates it, `fab init` fails closed with a non-zero error naming the fab-go upgrade remedy — the minimal embedded stub fallback is retired, no stub is written.

```
fab config init --name X --description Y --source-path src/ [--test-path "**/*_test.go"]
fab config init --system      # write the ~/.config/fab-kit/config.yaml scaffold (refuses to overwrite without --force)
fab config init --print       # preview the exact file on stdout; zero writes, never blocked by an existing file
```

Both modes **refuse to overwrite** an existing target file (non-zero exit, message naming the path) unless **`--force`** is given — the file is user-owned once created; refusal stays the default. **`--print`** renders the exact file init would write to stdout with **zero writes**: it composes with bare/`--project` (including the seed flags) and `--system`, is never blocked by an existing target (a preview, not a write), and `--print --force` is a pure preview (print wins, nothing is written). The `--system` scaffold is fully commented (inert until uncommented).

### fab config upgrade `[--project|--system|--all] [--check]`

The whole-file reconciliation command for the project config, the system config, or both. It shares `internal/configupgrade`'s comment-aware writing engine and fence renderer with surgical `set`/`unset`.

```
fab config upgrade                  # project layer (default; repo required)
fab config upgrade --project        # explicit project layer (repo required)
fab config upgrade --system         # system layer only (repo-free)
fab config upgrade --all            # project + system, with labelled output (repo required)
fab config upgrade --system --check # zero-write drift probe for the system layer
fab config upgrade --all --check    # zero-write probe; non-zero when either layer drifts
```

`--project`, `--system`, and `--all` are mutually exclusive. Bare upgrade remains project-only. `--system` resolves `~/.config/fab-kit/config.yaml` directly and never asks for a fab root, after moving the file from the old `~/.fab-kit/config.yaml` when only that exists (a `rename`; with both present the new file is reconciled and the old one is left untouched, ignored and reported); `--all` includes the project layer and therefore keeps the repo requirement. In `--all` mode each layer receives its own `project:` / `system:` result line, and applying mode reconciles both just as checking mode computes both.

Reconciliation, under the A/B/C field-category model:

- **Live (A) fields kept verbatim**, including the user's own comments. *Presence = intent*: a live field is an override even when its value equals the default — it is NEVER auto-removed (B-hygiene "equals default — remove?" is an advisory report line only).
- **The managed fence (C fields)**: eligible fields not currently overridden are regenerated as a fully-commented scaffold (including parent keys — a live `dispatch:` over comment-only children is exactly the `dispatch: null` the old masher produced) inside byte-exact splice anchors: `# >>> fab reference (kit X.Y.Z) >>> …` / `# <<< end fab reference <<< …`. The project target includes `advertise: true` rows and retains top-level-block suppression. The system target includes every `scope: system`/`both` row and suppresses live leaves within a shared block, so a live `dispatch.mode` still leaves `dispatch.column_width` discoverable; its fence preamble carries the canonical **fence-owned** precedence header inside the anchors. Each advert is the registry row's SHORT file-bound form (`configref.ShortSegment`, 260809-wll4): 1–4 short description lines ending with a `[project|system|both]` scope tag, then — for `scope: both` fields — a `# Settable machine-wide: fab config set --system <key> <value>` pointer, then a `# Full prose: fab config explain <key>` pointer, then the field's YAML block. The long prose essays live in exactly one place — `fab config explain`'s LONG form (`Segment`), whose output is unchanged. Upgrade rewrites ONLY between the anchors; everything outside is the user's. Content the user places BELOW the fence is never dropped — it is **hoisted above** the fence on the next run and classified like any other live key.
- **Legacy system adoption**: the first `--system` run recognizes the old unfenced generated header and commented short-segment scaffold, discards only those recognized generated lines, preserves live YAML and unrecognized comments byte-for-byte above the new fence, and avoids duplicate adverts. Unknown live keys use the same parking path as project reconciliation.
- **Retired agent keys deleted, not parked**: the live top-level keys `agent` (the whole block), `agent_presets`, `clis` and `providers` — the fixed retired-keys list — are **deleted** with their value block and their own leading comment lines, one report line each (`removed retired key "agent_presets" (agent presets live in gig now — see `gig preset`)`); commented scaffold lines are never touched, and a second run reports nothing and leaves the bytes identical. No agent setting is imported into gig; re-create preferences with `gig preset`.
- **Machine-file move** (`--system` and `--all`): when `~/.fab-kit/config.yaml` exists and `~/.config/fab-kit/config.yaml` does not, the file is moved (a `rename`, falling back to copy-and-remove across devices; `~/.config/fab-kit/` created 0755) and then reconciled in place, reporting `moved ~/.fab-kit/config.yaml to ~/.config/fab-kit/config.yaml`. With both present nothing is moved or merged: only the new file is reconciled, the old one is left untouched and reported (`~/.fab-kit/config.yaml left in place and ignored (~/.config/fab-kit/config.yaml exists) — delete it when done`). The kit cache `~/.fab-kit/versions/` does not move. The `/fab-setup migrations` step `2.31.2-to-2.32.0` runs this and verifies it.
- **Other unknown fields parked, never deleted**: a live key no longer in the registry is parked in a `# removed in … (parked by fab config upgrade — delete when done):` block below the fence, its value serialized — appended exactly once, never regenerated away.
- **Renames carried mechanically**: a live field matching a registry row's `renamed_from` is carried to the new key, value verbatim (empty on every row today). A carry is **skipped** (and reported) if the target key is already live, so it never emits a duplicate top-level key.

**Byte-stable and idempotent** — running a mode twice yields byte-identical files (the `fab docs-index` discipline). Before writing, each reconciled document is **validated as YAML** and a run that would produce an unparseable file is **refused** (original left untouched). Writes are atomic (`internal/atomicfile`). Bare/`--project` and `--all` require a fab repo; `--system` does not. `cobra.NoArgs`. `fab upgrade-repo` **auto-runs** the bare project form after sync (fail-open: if the installed fab-go predates the subcommand, it prints a reminder and the upgrade continues).

**`--check` — the drift probe.** Composes with every target mode and computes exactly the same reconciliation (`configupgrade.Check` shares `Upgrade`'s render/validate path, so the probe can never disagree with a real run about what would change) but **writes nothing**: it prints the would-change report — the same report lines the applying run prints — and exits non-zero (operational, exit 1) when the selected file has drifted: a stale fence kit-version stamp, unparked removed keys, a missing fence, or any rendered-content delta — including a missing config file, which a real run would create. `--all --check` exits non-zero when either layer drifts and zero only when both are clean. On a clean target it prints `already up to date`; files remain byte-identical.

---

## fab doctor

Prerequisite check. Lives in `fab-kit` so it works before `config.yaml` exists; used as `/fab-setup` Phase 0 gate.

```
fab doctor [--porcelain]
```

**Checks** (7): git, fab, bash, yq (v4+), jq, gh, direnv (with zsh/bash hook detection).

**Output**: `  ✓ {tool} {version}` (pass) / `  ✗ {tool} — not found` + install hint (fail) / summary line. When `FAB_KIT_PATH` is non-empty, normal output also includes `kit: <absolute-dir> (FAB_KIT_PATH override)` as informational provenance; it is not an eighth check and does not affect the failure count or exit code. The line exposes the configured path even when reader commands would reject it as invalid.

`--porcelain`: errors only (no passes/hints/summary/provenance). Exit code still = failure count. Empty stdout + exit 0 = all good.

---

## fab migrations-status

Migration discovery. Lives in `fab-kit` (registered in the router's `fabKitArgs` allowlist). Resolves `fab/.kit-migration-version` (local) and the engine `VERSION` from `FAB_KIT_PATH` when set, otherwise from the cached kit for the pinned version (`fab/.fab-version`, the sole version source), scans that kit's `migrations/` dir, and runs the discovery algorithm. The override is absolutized and must name an existing directory; invalid values fail loudly with no cache fallback. Consumed by both `/fab-setup migrations` (via `--json`) and as a standalone query.

```
fab migrations-status [--json]
```

**Human output**: `Local version` / `Engine version`, then either `No migrations apply.` or `Migrations to apply (N):` with an ordered `[i/N] FROM -> TO (file)` list, followed by any gap-skip lines and any overlap warning.

**`--json` output**: `{local, engine, applicable:[{from,to,file}], gap_skips, overlaps}` — `applicable` is the ordered chain to apply (FROM ascending), `gap_skips` are skip log lines, `overlaps` are conflicting filename pairs (non-empty = malformed migration set).

**Exit code**: `0` on any clean query — including the no-op case AND the overlap case (overlap is surfaced via the `overlaps` field). Non-zero only on a genuine error (missing `fab/.kit-migration-version`, missing engine `VERSION`, unreadable migrations dir). **Distinct exit `3` for the unmanaged-repo precondition**: run outside a fab-managed repo, `migrations-status` prints `not in a fab-managed repo. Run 'fab init' to set one up` to stderr and exits `3` — the same "not applicable here" signal `sync` uses, shared via `internal.RequireManagedRepo()` (the `internal.ExitNotManaged` constant), distinct from the generic exit `1` = failure above. This is the same branchable-code contract documented in the `sync` row of § Workspace Command Exit Semantics; contrast `fab upgrade-repo`, which is unaffected and still exits `1` in that scenario. Read-only — never writes `fab/.kit-migration-version`.

---

## fab kit-path

```
fab kit-path
```

Prints the absolute resolved kit directory. A non-empty `FAB_KIT_PATH` wins over the normal exe-sibling `kit/` next to `fab-go`; relative values are absolutized and a missing/non-directory value errors loudly naming the variable, with no exe-sibling fallback. Output is a single newline-terminated line — the path followed by exactly one `\n` — with no other decoration. Exit 0 on success; non-zero with stderr error on failure. Used by skills to reference kit content: `$(fab kit-path)/templates/`, `$(fab kit-path)/migrations/`, etc.. The same per-process variable is honored by fab-kit's reader paths (`sync`, `migrations-status`), so every kit-content reader follows one source; binary resolution remains version-pinned and unchanged.

---

## fab setup

```
fab setup              # interactive setup wizard (interview over the setup-check probe)
fab setup --defaults   # non-interactive defaults; zero preference writes (a stale system scaffold may refresh)
fab setup --project    # write fab/project/config.yaml instead of the system tier
fab setup check        # read-only environment doctor
```

Bare `fab setup` runs the **interactive setup wizard**: it first reconciles an existing system scaffold (silent when clean, one advisory when changed, warn-and-continue on error; a missing file stays missing), then probes once via `internal/setupcheck` (the same call `check` makes — capability is detected, never asked), prints a scope banner (write target is the **system tier** `~/.config/fab-kit/config.yaml` by default; `--project` retargets the repo's config and errors outside a fab repo), and walks a default path of one question — `dispatch.mode` (options filtered by $TMUX/capability viability, ladder-ceiling semantics stated; agent choice is not asked — gig chooses agents, so set it with `gig preset`) — plus an opt-in advanced section (`dispatch.column_width`, `dispatch.reap_done`). Every question defaults to the current effective value with its origin and points at `fab config explain <key>`; an all-Enter run writes no preference values ("nothing to change"), and the whole run is zero-write when the system scaffold is clean or missing. Changed answers get a diff-before-write summary (`<key>: <old> → <new>` + target tier) and a confirmation; writes go through the surgical `fab config set` path in-process (never a whole-file rewrite), with the shared shadow warning per key. Prompts are bare stdin line reads — no TUI. Non-TTY stdin without `--defaults` fails with a hint naming the flag. `setup` is a fab-go command — NOT in the router's workspace allowlist, so the shim's default route forwards it.

`fab setup check` is the **read-only setup-state doctor**: it writes nothing (no config mutation, no trust-store seeding, no agent/pane launches, no prompts) and is safe to re-run identically. It **coexists with `fab doctor` by distinct job** — `doctor` (fab-kit binary) checks system prerequisites ("is this machine good enough to use fab-kit"); `setup check` diagnoses fab's own setup state. Probes (all in `internal/setupcheck`, the same probe layer the wizard consumes):

- **CLI roster** — the CLIs gig resolves the shipped roles to, with binary presence (the leading executable of gig's `start` command) and the capabilities gig reports. A CLI that gig resolves a shipped role to (`gig who session|worker|review|quick`, reported as `gig role(s): …`) with no binary on PATH is a **failure** — including a CLI only gig defines (`~/.config/gig/clis/<name>.yaml`), which joins the roster from gig's answer; an unconfigured CLI's absence is informational. With gig not installed the roles resolve to the Claude Code fallback.
- **Environment** — `$TMUX` presence (the `internal/dispatch` pane-viability classification), `gh`/`yq` presence (warnings when absent), `rk` (informational only — fail-silent optional tooling).
- **Version triplet + skew** — binary version vs kit-cache `VERSION` vs the `fab/.fab-version` project pin; mismatches warn (a `dev` binary is reported, never compared).
- **Config sanity** — `dispatch.mode` viability via `internal/dispatch.SelectMode` itself, fed by gig's `worker` answer (its `start` command, `can.run`, `can.native`), echoing the exact descent reasons (`pane unavailable: no tmux`, …): a working descent warns, no reachable rung fails.

**Exit code**: `0` healthy or warnings-only, `1` when any failure-severity finding exists (CI-able), `2` usage error via the standard `run()` seam. Works outside a fab repo (degrades to the system+env config tiers, no project pin).
