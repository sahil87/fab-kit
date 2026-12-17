---
type: memory
description: "What fab still owns of the operator after its handover to HexoKit: the kept spawn-contract surfaces (`fab pane`, `fab dispatch`, `fab status set-base-branch`, `/fab-new` / `/fab-proceed` prompts), and fab's operator state file left on disk for `hexokit operator adopt`. The `fab operator` verbs, the `/fab-operator` skill (project and user level) and `autopilot.merge_mode` are gone."
---
# Operator

**Domain**: runtime

## Overview

The operator — the long-lived coordination session that tracks agents across tmux panes and repos, answers their prompts, spawns dependency-ordered work, merges, and recovers stuck PRs — is **owned by HexoKit (hexokit)**: `hexokit operator` launches it, `hexokit skill operator` serves its chat skill, `hexokit operator autopilot` runs the unattended loop, and the tracked-item state, tick, and cron cadence live in hexokit. fab ships **no operator surface**: there is no `fab operator` command family, no `/fab-operator` skill at project or user level, and no operator configuration key. What fab keeps is the small contract HexoKit's operator builds on.

## Requirements

### Kept Contract Surfaces

| Surface | What the operator uses it for |
|---------|-------------------------------|
| `gig who session` / `gig start session` | Not a fab surface: gig resolves and starts the `session` role, which is what `hexokit operator` launches. fab keeps no operator selector, alias or launcher; the roles fab itself resolves are in [clis-and-profiles.md](/runtime/clis-and-profiles.md) |
| `fab pane map`, `fab pane open` | Pane listing and record-free agent spawn. Pane interaction uses `hexokit mux`. See [pane-commands.md](/runtime/pane-commands.md) and [agent-primitives.md](/runtime/agent-primitives.md) |
| `fab dispatch *` | The stage-dispatch machinery the operator's spawned agents run on; see [dispatch.md](/runtime/dispatch.md) |
| `fab status set-base-branch <change> <branch>` | Records a change's dependency branch (stacked-PR topology) in `.status.yaml`; see [pipeline/schemas.md](/pipeline/schemas.md) |
| `.status.yaml` reads, `/fab-new` and `/fab-proceed` spawn prompts | The per-change state and the prompts the operator hands the agents it spawns. HexoKit's `fabstatus` / `operator.BuiltInCompleted` reads `.fab-status.yaml` → `.status.yaml` directly using the same 5-tier `DisplayStage` rule and treats `display_stage == "ship"` with `display_state` `done` or `skipped` as automatic-pipeline completion for default (`stop_stage: null`) items — never `prs:` or OPEN draft PR presence (draft PRs open at `apply` exit via `_pipeline.md`) (baju) |

### Removed Surfaces

- **`fab operator`** (bare launcher, `track`, `tick-start`, `clock`, `state`, `branch-map`, `time`) is an unknown command. Replacements: `hexokit operator`, `hexokit operator track|check`, `hexokit cron …`, `hexokit operator autopilot`.
- **`/fab-operator`** is not shipped at any level. `hexokit skill operator` is the only operator entry point. The `fab-operator` project skill and the user-level pointer template are deleted, so `fab sync` deploys neither; it removes a previously written fab-generated user-level `fab-operator` copy (see [distribution/setup.md](/distribution/setup.md)).
- **`autopilot.merge_mode`** is not a fab config key; hexokit reads `operator.merge_mode` from its own settings. A leftover `autopilot:` block in a project or system config is ignored silently (an unknown key). The migration note spells out the manual `hexokit settings set operator.merge_mode <value>` step (see [distribution/migrations.md](/distribution/migrations.md)).

### Operator State File

fab's former operator state file, `$XDG_STATE_HOME/fab/operator/<slug>.yaml`, is **never read, written, or deleted** by any fab command. It stays on disk so `hexokit operator adopt` can import items it still holds.

## Design Decisions

### Operator Ownership Lives in HexoKit; fab Keeps Only the Contract Surfaces

**Decision**: fab deletes the operator command family, the operator skill, the operator-only configuration and the `operator` role selector, keeping the pane / dispatch / base-branch primitives HexoKit's operator calls.
**Why**: Two repos owning one operator made the seam the historical source of breakage; HexoKit shipped the whole replacement (state engine, check, Operator Tasks, chat skill, loop, Go autopilot). HexoKit resolves the `session` role through gig itself, so no selector is left to keep, and the verbs and skill were dead weight.
**Rejected**: Keeping fab's operator indefinitely as a fallback (two operators alive, the seam the move exists to remove; HexoKit is a hard prerequisite of the operator anyway); keeping a deprecation shim for `fab operator` (a removed command should fail as unknown, not silently delegate).
*Introduced by*: 261117-egu4-delete-fab-operator

### No `/fab-operator` Skill at Any Level

**Decision**: fab ships no `/fab-operator` skill — project or user level. `hexokit skill operator` is the sole entry point, and `fab sync` removes stale fab-generated user-level copies (marker-matched; anything else at that path is left alone).
**Why**: HexoKit stopped typing `/fab-operator` from `hexokit operator`, so a pointer skill had no caller left; a stale user-level copy would keep resolving the retired name silently.
**Rejected**: A project-level HexoKit-only pointer (keeps a seam with no consumer); deleting the user-level copies without cleanup (stale pointers keep resolving).
*Introduced by*: 261117-egu4-delete-fab-operator

### `autopilot.merge_mode` Is Retired, Not Migrated by the Binary

**Decision**: The key is removed from every fab surface (config struct, defaults, `fab config explain` / scope tables, validation) and a migration note tells users to run `hexokit settings set operator.merge_mode <value>` by hand.
**Why**: fab cannot write hexokit's settings, and a key nothing honours is a trap — users set it and silently get `cherry-pick-ladder`. Existing blocks stay harmless because unknown keys are dropped at load.
**Rejected**: Keeping the key as an ignored alias (the trap persists); a load-time error on a leftover block (breaks every project that ever set it for no behavioural gain).
*Introduced by*: 261117-egu4-delete-fab-operator

### The State File Stays on Disk

**Decision**: No fab code path reads, writes, or deletes the old operator state file.
**Why**: `hexokit operator adopt` reads it on its own path logic, and leaving it untouched keeps an adoption or rollback possible after the verbs are gone.
**Rejected**: Deleting it at upgrade (loses un-imported items irrecoverably); keeping a read path in fab (retains code whose only consumer left).
*Introduced by*: 261117-egu4-delete-fab-operator
