# Intake: Rename gig role `quick` → `fast`

**Change**: 261204-t3im-rename-gig-role-quick-to-fast
**Created**: 2026-12-04

## Origin

One-shot `/fab-new` invocation. The user's raw input, verbatim:

> Coordinated rename across gig, fab-kit and hexokit: gig's shipped role `quick` becomes `fast`. All three repos are released together, so there is NO transition: no alias, no deprecated spelling, no migration code; `quick` simply stops being a role. The role keeps its meaning and description ("who does the small stuff"), its place (fifth, after review) and its fallback (worker); only the name changes. fab's stage mapping becomes ship -> fast. The English word "quick" elsewhere (quick-launch, quick-picks, "a quick summary") is NOT the role; leave it. This is a breaking contract change: say so in the PR body and link the companion PRs in the other two repos (they are being opened in parallel; near the end, find them with `gh pr list --repo sahil87/<repo> --search fast` and cross-link, best effort). Prepare the PR only: never merge, never release. THIS REPO (fab-kit): fab maps pipeline stages to gig roles. Rename the gig role `quick` -> `fast` in src/go/fab/internal/agent/gigroles.go (GigRoleQuick), `fab dispatch resolve` (its help text lists `fast` among RETIRED selectors that exit 2: `fast` is now the valid gig role and `quick` is no longer a selector), `fab pane open --role` help and examples, setupcheck/doctor, all tests, and the kit skills in src/kit/skills (fab-proceed.md uses `fab dispatch resolve quick` for /fab-switch and /git-branch; _cli-fab-pane.md stage table `ship | quick`; _cli-fab-lifecycle.md role list). Make sure no code path still refuses or remaps `fast` as a retired fab name. Check whether fab stores role names anywhere persistent (config, .fab-dispatch records, migrations); report what you find. Repos deploy kit skills into .agents/skills from a pinned kit version; work out whether a repo still on an older kit (whose skills call `fab dispatch resolve quick`) breaks against the new fab binary, and state in the PR body what consumers must do (e.g. upgrade the kit in each repo). No transition code.

Investigation done during intake (recorded so apply does not need to redo it — see § Findings below): every `quick`-the-role occurrence in Go, kit skills, specs, memory and README was enumerated; the dispatch record, `.status.yaml`, config and migrations were checked for persisted role names; the installed gig (v0.5.0) was probed for unregistered-role behavior; the `fab` router's per-repo version pinning was confirmed from `docs/memory/distribution/kit-architecture.md`.

## Why

gig (the toolkit's agent-role resolver) is renaming its shipped role `quick` to `fast`. fab asks gig for that role by name — it is the role the `ship` stage maps to and the role `/fab-proceed` resolves for its `/fab-switch` and `/git-branch` prefix steps. If fab keeps asking for `quick` after gig drops it, gig no longer recognizes the role: v0.5.0's behavior for an unregistered role is to print `warning: role "quick" is not registered; resolving it as a worker` and resolve it as `worker` — so ship and the prefix steps silently move onto the heavier worker agent, any user `gig preset` tuning of the renamed role stops applying to fab's ship stage, and every such resolution emits a warning.

Worse, fab currently **refuses** `fast`: `fast` is listed (in code comments, help text and tests) as one of fab's own *retired* role aliases (`default`, `operator`, `doing`, `fast`) that exit 2. After the rename `fast` is the live gig role, so that refusal would directly contradict gig.

The three repos (gig, fab-kit, hexokit) release together, so the user chose a clean cut — no alias, no deprecated spelling, no migration. A transition layer would add code that must later be removed and would keep two names for one thing alive in docs and help.

## What Changes

### 1. Go: the role constant and stage map (`src/go/fab/internal/agent/gigroles.go`)

Rename the constant and its value; keep its position (fourth of the four roles fab uses — gig's fifth after `review`) and its meaning:

```go
const (
	GigRoleSession = "session" // the agents a user talks to; intake
	GigRoleWorker  = "worker"  // execution: apply, review-pr, hydrate
	GigRoleReview  = "review"  // review — author/critic separation
	GigRoleFast    = "fast"    // ship and other near-mechanical work
)

var gigStageRoles = map[string]string{
	...
	"ship":      GigRoleFast,
}

var gigRoleNames = map[string]bool{
	GigRoleSession: true, GigRoleWorker: true, GigRoleReview: true, GigRoleFast: true,
}
```

- `GigRoleQuick` is renamed to `GigRoleFast` everywhere it is referenced (`gigroles.go`, `internal/setupcheck/setupcheck.go:273`). No `GigRoleQuick` remains.
- The `GigRole` doc comment currently says "Anything else, including the retired fab role aliases (default, operator, doing, fast), is not a selector". Drop `fast` from that list → `(default, operator, doing)`. Do **not** add `quick` to any retired list — it simply stops being a role and falls under "anything else". No special-case code for `quick` (no alias, no remap, no tailored error message).

### 2. `fab dispatch resolve` (`src/go/fab/cmd/fab/dispatch_resolve.go`)

`Long` help text, current → new:

- `"review, quick) — to the agent gig chooses for it ..."` → `"review, fast) — ..."`
- `"review; ship → quick. Any other selector (the retired default, operator, doing,\nfast included) exits 2."` → `"review; ship → fast. Any other selector (the retired default, operator, doing\nincluded) exits 2."` (reflow lines as needed; keep the ~80-col wrapping style).

Usage errors are generated from `agent.SelectorHelp()`, so they pick up `fast` automatically (`stages: ...; roles: fast, review, session, worker`).

### 3. `fab pane open --role` (`src/go/fab/cmd/fab/pane_open.go`)

- Example line 41: `fab pane open --cli claude --role quick -c /path/to/repo` → `--role fast`.
- Flag help line 50: `"... one of gig's roles: session, worker, review, quick)"` → `"... session, worker, review, fast)"`.

### 4. setupcheck / doctor (`src/go/fab/internal/setupcheck/setupcheck.go`)

`gigResolvedCLIs` iterates `[]string{agent.GigRoleSession, agent.GigRoleWorker, agent.GigRoleReview, agent.GigRoleFast}` — the constant rename covers it. Its output label "gig role(s): ..." then names `fast`.

### 5. Tests (all of them)

Every test that names the role `quick` switches to `fast`; every negative test that lists `fast` as a rejected/retired selector switches to `quick` (so the suite now pins that `quick` exits 2 and `fast` resolves). Known sites:

| File | Change |
|------|--------|
| `src/go/fab/internal/agent/gigroles_test.go` | `"ship": "quick"` → `"fast"`; `{"quick","quick","role"}` → `{"fast","fast","role"}`; `{"ship","quick","stage"}` → `fast`; not-a-selector list (line ~70) `"fast"` → `"quick"`; comment at ~67 drops `fast` from the retired list |
| `src/go/fab/cmd/fab/dispatch_resolve_test.go` | stage map row `{"ship","quick"}` → `fast`; role loop (~66) and valid list (~94) `quick` → `fast`; rejected list (~87) `"fast"` → `"quick"` |
| `src/go/fab/cmd/fab/dispatch_gig_test.go` | `{"ship","quick"}` → `fast` |
| `src/go/fab/cmd/fab/dispatch_start_test.go:94`, `noproject_config_test.go:48`, `setup_test.go:511`, `gig_helpers_test.go:23`, `internal/setupcheck/setupcheck_test.go:52` | role lists `quick` → `fast` |
| `src/go/fab/cmd/fab/pane_open_gig_test.go` | fake `WhoCLI(t, "quick", ...)`, `CodexAnswer("quick")`, argv `--role quick` and expected `who quick --cli codex --json` → `fast` |
| `src/go/fab/internal/agent/stagemodels_doc_test.go` | no code change expected; it pins the Go map against `docs/specs/stage-models.md`, so that spec MUST be updated (§ 7) or it fails |

Apply must re-grep (`grep -rn -w quick src/go`) after editing to catch any site not listed. `just test` / `go test ./...` from `src/go/fab` must pass.

### 6. Kit skills (`src/kit/skills/`)

- `fab-proceed.md` § Subagent Dispatch (Prefix Steps) table: both `/fab-switch` and `/git-branch` rows `fab dispatch resolve quick -o yaml` → `fab dispatch resolve fast -o yaml`.
- `_cli-fab-pane.md` § fab dispatch resolve: stage table row `` | `ship` | `quick` | `` → `` `fast` ``; the sentence "The roles `session`, `worker`, and `quick` produce `kind: role`" → `fast`.
- `_cli-fab-lifecycle.md` § fab setup check: "The CLIs gig resolves for `session`, `worker`, `review`, and `quick`" → `fast`.
- Re-grep `src/kit` for `-w quick`; leave the English-word uses (`fab-help.md` "a quick summary", `fab-status.md` "a quick orientation", `scaffold/docs/specs/index.md` "quick reading").

### 7. Specs, README, docs (factual references to the role name)

- `docs/specs/stage-models.md`: vocabulary row (`quick` (who does the small stuff)) → `fast`; stage table `| ship | quick |` → `fast` (drift-guard test depends on this); "fab uses gig's `session`, `worker`, `review` and `quick` roles" → `fast`; "`quick` for `/fab-switch` and `/git-branch`" → `fast`; the former-role-names sentence "(`default`, `operator`, `doing`, `fast`)" drops `fast`; line ~207 `fab dispatch resolve quick -o yaml` → `fast`.
- `docs/specs/glossary.md` Role row → `fast` (who does the small stuff).
- `docs/specs/architecture.md` ~223/226 comments (`session / worker / review / quick`, `ship: quick`) → `fast`.
- `docs/specs/index.md` manual-block stage-models description (`ship`→`quick`) → `fast`.
- `README.md:150` role list → `fast`.

### 8. Explicitly NOT changed

- Historical change folders under `fab/changes/` (including archive) — immutable history.
- `src/go/fab/internal/configupgrade/configupgrade.go` comments about "operator/fast fills" — these describe old fab-config advert digests of the retired agent-config era; they are historical identities, not the gig role.
- `docs/memory/*/log.md` entries — historical.
- English-word "quick" anywhere (`Quick change:` in `fab_help.go`, quick reference, quick summary, Quick Start, etc.).
- No migration file, no alias, no VERSION bump, no release.

### 9. Findings to report (and to put in the PR body)

**Persisted role names — none.** fab stores no gig role name anywhere persistent:
- `.fab-dispatch/{id}/{stage}.yaml` records (`internal/dispatch/dispatch.go` `Dispatch` struct) persist `pid, pgid, spawn_cmd, started_at, timeout, cli, model, effort, kind, run, pane, window, server, pane_pid, delivered` — `kind` is the launch kind (`fresh|continuation|restart|reuse`), not a role. The record is keyed by stage, and the role is re-derived from the fixed Go map on every launch.
- `fab/project/config.yaml`: fab has no agent/role config (the retired `agent`, `agent_presets`, `clis`, `providers` keys are deleted by `fab config upgrade`); role → CLI/model is gig's config (`gig preset`, repo `gig.yaml`) — gig's PR owns any rename there.
- `.status.yaml` / history: no role field.
- `src/kit/migrations/`: no migration references `quick`.
Hence no migration is needed (consistent with the user's "no migration code").

**Older-kit repos vs. the new binary.** The `fab` router reads each repo's `fab/.fab-version` and execs that version's `fab-go` (`~/.fab-kit/versions/{version}/fab-go`), and the repo's `.agents/skills` were synced from the same kit version. So a repo still pinned to ≤ 2.32.7 runs the *old* fab-go with the *old* skills — `fab dispatch resolve quick` is still accepted there, and the new fab-go never sees it. What changes for that repo is **gig**: the old fab-go asks the new gig `gig who quick --json` (ship stage, and `/fab-proceed`'s `/fab-switch`/`/git-branch` prefix steps). With gig v0.5.0's behavior an unregistered role prints `warning: role "quick" is not registered; resolving it as a worker` and exits 0 — so the old-kit repo does **not** hard-break; it degrades: those steps run on the worker agent (typically a heavier model/effort) with a warning, and any `fast` preset tuning does not reach them. (If the companion gig PR changes unregistered-role handling to an error, this becomes a hard failure of ship dispatch and `/fab-proceed` prefix steps; check gig's PR when cross-linking.)
- The reverse skew (new fab-go + old gig not yet upgraded): new fab asks `gig who fast` → old gig does not know `fast` → same worker fallback + warning.
- A hard break (exit 2) only occurs in the unusual skew where the new fab-go runs old skills — e.g. a `FAB_KIT_PATH` override pointing at an old kit, or a repo whose pin was bumped without resyncing (`fab upgrade-repo` syncs before stamping, so the normal path cannot produce this).

**What consumers must do**: upgrade gig and fab-kit together (`brew upgrade gig fab-kit` or equivalent), then run `fab upgrade-repo` in **each** fab-managed repo to re-pin to the new kit and resync `.agents/skills`/`.claude/skills`; rename any `quick:` role customizations in gig presets / repo `gig.yaml` to `fast:` (per gig's PR).

### 10. PR

Prepare the PR only (via the normal pipeline `/git-pr`) — never merge, never release. The PR body MUST:
- State plainly that this is a **breaking contract change**: `fab dispatch resolve quick` now exits 2; `fast` is the valid selector; `ship` → `fast`.
- Include the persisted-state finding and the older-kit analysis + consumer actions from § 9.
- Cross-link the companion PRs: near the end, run `gh pr list --repo sahil87/gig --search fast` and `gh pr list --repo sahil87/hexokit --search fast` and link the matching open PRs (best effort — if none found, say they are being opened in parallel). Optionally comment back on them with this PR's link (best effort).

## Affected Memory

- `runtime/clis-and-profiles`: (modify) gig role list, stage map `ship`→`fast`, "no aliases" sentence drops `fast` from the retired list, selector-mapping scenario (`... session quick` → `fast`)
- `runtime/dispatch`: (modify) stage map `ship`→`fast` and the "fab uses gig's ... roles" sentence
- `runtime/agent-primitives`: (modify) gig's four shipped roles list → `fast`
- `runtime/index`: (modify) clis-and-profiles row description role list → `fast`
- `distribution/setup`: (modify) setup-check CLI roster role list → `fast`
- `_shared/context-loading`: (modify) stage map `ship`→`fast`; `/fab-proceed` resolves `fast` for `/fab-switch` and `/git-branch`
- `pipeline/execution-skills`: (modify) `/fab-proceed` prefix steps resolve `fab dispatch resolve fast -o yaml`; "why `fast` is multi-referent" wording

## Impact

- **Go (fab-go module `src/go/fab`)**: `internal/agent/gigroles.go`, `internal/setupcheck/setupcheck.go`, `cmd/fab/dispatch_resolve.go`, `cmd/fab/pane_open.go`, plus ~10 test files. No change to the dispatch record schema, config schema, or the fab-kit/router module.
- **Kit skills**: `fab-proceed.md`, `_cli-fab-pane.md`, `_cli-fab-lifecycle.md` (Constitution: CLI changes must update the owning CLI-reference partial — `_cli-fab-pane.md` owns `fab pane`/`fab dispatch`; `_cli-fab-lifecycle.md` owns `fab setup`).
- **Specs/README**: `docs/specs/stage-models.md` (drift-guarded), `glossary.md`, `architecture.md`, `index.md` manual block, `README.md`.
- **External contract**: `fab dispatch resolve quick` → exit 2 (breaking); `fab dispatch resolve fast` → valid; `fab pane open --role fast`; ship stage asks gig for `fast`. Depends on the companion gig release shipping the `fast` role.
- **Toolkit standards**: help-text change for `fab dispatch resolve` / `fab pane open` — wording-only, same structure; check against `shll standards` governing help output if available.

## Open Questions

- Does the companion gig PR keep v0.5.0's "unregistered role → resolve as worker with a warning" behavior? (Determines whether old-kit repos degrade or hard-fail on ship; affects only the PR body's wording, not this repo's code. Check when cross-linking.)

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Clean rename with no alias, no deprecated spelling, no migration; `quick` falls under "anything else" (exit 2) with no special-case code or message | User stated explicitly: "NO transition … `quick` simply stops being a role … No transition code" | S:95 R:85 A:95 D:95 |
| 2 | Certain | Constant renamed `GigRoleQuick` → `GigRoleFast`, value `"fast"`, same position/meaning; `ship` → `fast` | User named the file/constant and the mapping verbatim | S:95 R:90 A:95 D:90 |
| 3 | Certain | Drop `fast` from every "retired fab role aliases" list (code comments, `dispatch resolve` help, tests, specs, memory); do not add `quick` to those lists | User: "Make sure no code path still refuses or remaps `fast`"; listing `quick` as retired would be a deprecated-spelling mention the user excluded | S:85 R:90 A:85 D:80 |
| 4 | Certain | Negative tests swap `fast` → `quick` in the rejected-selector lists so the suite pins `quick` exits 2 | Natural mirror of the rename; keeps the rejection contract tested | S:80 R:95 A:90 D:85 |
| 5 | Certain | English-word "quick" (quick summary, quick reading, Quick change, Quick Start) is left untouched | User said so explicitly | S:95 R:95 A:90 D:95 |
| 6 | Certain | No persistent storage of role names in fab (dispatch records, config, status, migrations) → no migration needed | Verified in code during intake: `Dispatch` struct fields, retired config keys, no `quick` in `src/kit/migrations` | S:90 R:90 A:95 D:95 |
| 7 | Confident | Update `docs/specs/stage-models.md`, `glossary.md`, `architecture.md`, specs `index.md` manual block and `README.md` role references | `stagemodels_doc_test.go` drift guard fails unless stage-models.md matches; the rest are factual name references that would otherwise be wrong. Specs are human-curated, but these are mechanical name corrections the user's rename requires | S:70 R:85 A:80 D:75 |
| 8 | Confident | Leave historical artifacts unchanged: `fab/changes/**`, memory `log.md` files, configupgrade "operator/fast fills" digest comments | Those describe past states/old config-advert identities, not the live gig role | S:70 R:90 A:85 D:80 |
| 9 | Confident | Old-kit repos degrade (worker fallback + warning) rather than hard-break, because the router runs each repo's pinned fab-go with its matching skills; the break is on the gig side. Consumers: upgrade gig + fab-kit, run `fab upgrade-repo` per repo, rename gig preset `quick:` keys | Router pinning confirmed in kit-architecture memory; gig v0.5.0 probed (`gig who fast` → "not registered; resolving it as a worker", exit 0). Companion gig PR may change unregistered-role handling — PR body to note it | S:75 R:90 A:70 D:70 |
| 10 | Certain | Prepare the PR only — no merge, no release, no VERSION bump | User stated explicitly | S:95 R:70 A:95 D:95 |
| 11 | Confident | Cross-link companion PRs best effort via `gh pr list --repo sahil87/{gig,hexokit} --search fast` near PR time; if none found, say they are opened in parallel | User specified the command and "best effort" | S:85 R:95 A:80 D:80 |

11 assumptions (7 certain, 4 confident, 0 tentative, 0 unresolved).
