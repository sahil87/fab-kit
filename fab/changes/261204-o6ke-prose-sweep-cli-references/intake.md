# Intake: Prose sweep: CLI references

**Change**: 261204-o6ke-prose-sweep-cli-references
**Created**: 2026-12-04

## Origin

> Execute step S2 (Prose sweep: CLI references) of the plan at /home/sahil/code/sahil87/fab-kit/fab/plans/sahil/26-12-03-skill-optimization.md. Read the whole plan first (Decisions and Rules bind you), then implement only the S2 Brief.

One-shot `/fab-new` run against step **S2** of the skill-optimization plan (`fab/plans/sahil/26-12-03-skill-optimization.md`). Its dependencies have merged: L3 (`261204-c0z4-split-cli-fab-by-consumer`, #738) split `_cli-fab.md` into four consumer files, and O1 (`261203-50s1-skill-optimize-audit-signals`) taught `/internal-skill-optimize` the audit's signals. S2 runs in parallel with S3 and S4.

The S2 Brief, verbatim:

> Files: `_cli-fab*.md`, `_cli-fab-pane.md`, `_cli-agents.md`, `_cli-external.md`. Rule: keep the caller-facing contract (signature, exit codes, output forms, refusals, ordering gotchas); drop what `--help` already prints and how Go does it internally. Compare against a source-built `--help` dump (see Current state).
>
> - `fab config` section (26 KB): keep cascade order, empty-falls-through, system outranks project, scope rule, value-domain table, `upgrade --check` exit, retired keys deleted. Drop the JSON row schema essay, fence/anchor mechanics, A/B/C categories, `internal/configupgrade` detail. ~20 KB.
> - `_cli-fab-pane.md`: state the two-arm `ready` mechanics and the `deliver` sequence once under `fab pane`; dispatch verbs add only their record gates. Restart-alias guard stated five times (:108, 254, 336, 343, 370) → once. Drop placement internals (:246-252), `setsid`/`SysProcAttr`, wait's `DeriveState`, reap's "why in Go" passages, map's rk delegation internals, agent-state version history (:30). Target ~30 KB.
> - `_cli-fab.md` workspace exit semantics (:56-67): keep the caller contract, drop sync internals. docs-index: keep the `--check` exit table, JSON fields and warning kinds incl. the sampling lower-bound rule, the manual/generated marker strings. pr-meta: keep call form, required `--type`, empty-stdout rule, marker lines. batch: keep the agent form and refusals.
> - `_cli-agents.md` CLI dictionary (:148-230, 11.6 KB): `gig clis show <cli>` owns argv, prompt mode, fills; keep only observed quirks (trust walls, kimi box-rune echo, `-p` takes an argument, kimi rejects `--yolo` with `-p`). Drop the version-verified claims that conflict with gig's own.
> - Narration, all files (~90 fragments): change IDs, PR/issue numbers, "removed in 2.14.0", "since 260810-1lah", "legacy {has_fab}", "finding F49", "probed live on 2026-08-10"; retired "operator" wording (`_cli-fab-pane.md:3,252`, `_cli-fab.md:65,833`, `_cli-agents.md:3`). Retired-agent-keys notice repeated ~10× → once in `_cli-fab` § fab config.
> - `internal/…` path citations (Constitution V): `_cli-fab.md` ~298, 311, 395, 435, 451, 458, 460, 480, 515-520, 583, 601-604, 643, 844, 855; `_cli-fab-pane.md` 97, 116, 324. Keep the behaviour, drop the paths.
> - Score section: the composite formula and bands are `_srad.md`'s; keep only the penalty curve and gate. migrations-status JSON schema is fab-setup's.
> - Target: `_cli-fab` total ~38 KB, `_cli-fab-pane` ~30 KB, `_cli-agents` ~22 KB, `_cli-external` ~5 KB.
> - Do **not** cut: stage_hooks (incl. the post-hook re-run trap), `--or-none` token rules, dispatch status state tables, the mid-stage refusal, `delivered` reported even when false, the archive soft-skip line, Common Error Messages, the exec contract at `_cli-agents.md:159`.

Binding plan decisions and rules that apply here:

- **Owner-or-pointer holds** — every rule moved or trimmed keeps exactly one owner; everything else points at it.
- **Deployed content cites no fab-kit-only path** — no `src/go/*`, `docs/memory/*`, `docs/specs/*`, `docs/site/*` citation in `src/kit/**` (Constitution V). This includes `internal/…` package paths and `foo.go:NNN` file:line refs.
- **Rule 5** — edit `src/kit/skills/` only, never `.claude/skills/` or `.agents/skills/`; sweep memory and aggregate specs (`skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) up front.
- **Rule 6** — prose-only step: it must not change behaviour. A sentence the agent is unsure is load-bearing is **kept** and noted in the PR body.
- **Baseline line refs are stale.** The Brief cites baseline `a6baa207` line numbers; L3 has since moved `_cli-fab.md` content into `_cli-fab-lifecycle.md`, `_cli-fab-pr.md` and `_cli-fab-docs.md`. Every line ref in the Brief must be re-located by content at apply.

## Why

The CLI references are the biggest skill text an agent loads by pointer. Every "see `_cli-fab-pane.md` § X" read loads the whole 72.7 KB file, and every `_cli-agents` helper load pays for 35 KB. The 2026-12-03 audit found three kinds of waste in them:

1. **Duplication of `--help`.** Large passages restate flag lists and descriptions the binary already prints. `--help` cannot drift from the code, but the markdown copy can.
2. **Go internals.** Many passages explain how Go does something: package paths, `SysProcAttr`, `DeriveState`, the reasons reap's guard lives in Go, the fence/anchor mechanics of `config upgrade`. A caller cannot act on any of this. It also breaks Constitution V when it cites `internal/…` paths, because those paths do not exist in customer repos.
3. **Narration and repetition.** About 90 history fragments survive: change IDs, PR numbers, "removed in 2.14.0", "probed live on …". The same guard or notice is stated up to five or ten times (the restart-alias guard, the retired-agent-keys notice).

If nothing is done, every pipeline worker and every dispatch-driving skill keeps paying for this text on every run. The repeated copies also keep drifting apart, which is the failure the plan's owner-or-pointer decision exists to remove. Cutting along the "caller-facing contract only" line removes the bulk without losing anything a caller acts on. What stays is the signature, exit codes, output forms, refusals and ordering gotchas, which `--help` usually does not carry.

Rejected alternatives: rewriting the references from scratch (too risky for a prose-only step, and it loses the load-bearing refusal and ordering detail the do-not-cut list protects); generating them from `--help` (the contract detail that matters most, such as refusals, state tables and exit tiers, is not in `--help`); moving more text between files (L3 settled the file layout, and S2 changes content only).

## What Changes

### 0. Method (applies to every file)

1. **Build the binaries from source** into a scratch directory. Do not use the pinned `fab` in a checkout, because `fab/.fab-version` makes plain `fab … --help` reflect the pin, not `src/`:
   ```bash
   go build -o <scratch>/fab-go  ./src/go/fab/cmd/fab        # workflow engine: change/status/score/pane/dispatch/config/docs-index/…
   go build -o <scratch>/fab-kit ./src/go/fab-kit/cmd/fab-kit # workspace commands: init/upgrade-repo/sync/update/doctor/migrations-status
   ```
   Dump `--help` for every command and subcommand the seven files document. This dump is the "already printed" baseline.
2. **For each section, sort every sentence into keep or drop:**
   - **Keep** (caller-facing contract): signature and argument forms; exit codes and exit tiers; stdout/stderr output forms (YAML/JSON fields, exact marker strings, exact error/refusal strings); refusals and their conditions; ordering gotchas (what must run before what); anything on the do-not-cut list (§8).
   - **Drop**: flag descriptions that the source-built `--help` prints with the same meaning; how Go implements it (package/file names, struct names, syscalls, internal function names, "why this lives in Go" rationale); history narration; second and later restatements of a rule stated elsewhere in the same file or owned by another file (replace with a pointer to the owner).
   - **Unsure** → keep, and list it in the PR body (Rule 6).
3. **Verify, don't trust.** When a kept sentence makes a factual claim about behaviour (exit code, refusal string, output field), spot-check it against the source-built binary or the Go source. If it is wrong, fix the prose to match the binary and list the fix in the PR body (doc-vs-binary drift).
4. **Keep section headings stable** wherever another `src/kit/**` file points at them (`grep -rn "_cli-fab-pane.md §\|_cli-fab.md §\|_cli-fab-lifecycle.md §\|_cli-fab-pr.md §\|_cli-fab-docs.md §\|_cli-agents.md §\|_cli-external.md §\|_cli-agents §\|_cli-fab §" src/kit`). If a heading has to merge or rename, retarget every pointer in `src/kit/**` in the same change.
5. **Keep each file's `## Contents` list** in sync with its headings (structural-health convention for files over 100 lines).

### 1. `_cli-fab-lifecycle.md` (42,698 B today)

`fab config` (~26 KB across `## fab config` + six `###` subsections) — trim to ~20 KB:

- **Keep**: the cascade order (environment > system `~/.config/fab-kit/config.yaml` > project > built-in defaults); empty values fall through to the next tier; system outranks project; the scope rule (which keys `--system` may set, by `scope:`); the value-domain table; `upgrade --check` exit semantics; retired agent keys are **deleted** by `upgrade`, not parked.
- **Drop**: the JSON row-schema essay under `show --json` (keep only the field names a caller parses); fence/anchor mechanics of `upgrade` (how the managed fence is located and rewritten); the A/B/C key categories; any `internal/configupgrade` (or other `internal/…`) detail.
- **Retired-agent-keys notice → one owner here.** The notice that `agent.session`, `agent.workers`, `agent.profiles`, `agent.preset`, `agent_presets`, `clis`, `providers` and `FAB_AGENT_*` are retired appears in several places today (at least `_cli-fab-lifecycle.md` ~62 and ~243, `_cli-fab-pane.md` ~173, `_cli-agents.md` ~60). State it once under `_cli-fab-lifecycle.md` § fab config. Every other site points there, or drops it if the pointer adds nothing. The plan says "once in `_cli-fab` § fab config"; L3 moved § fab config into `_cli-fab-lifecycle.md`, so that is now its home.
- Do not write the string `fab agent` anywhere (guarded by `src/go/fab/cmd/fab/config_retired_test.go`).

`## Workspace Command Exit Semantics` (7,057 B): keep the caller contract (per-command exit codes, the documented `--shim`/`--project`/`--skip-brew-update` behaviour, auto-download behaviour as a caller sees it). Drop sync internals (how targets are walked, manifest-writing mechanics), and the retired "operator" wording in the `sync` row (~line 34).

`## fab migrations-status` (2,028 B): drop the JSON schema detail. `fab-setup.md` (~line 323) owns the parsed fields (`{local, engine, applicable:[{from,to,file}], gap_skips, overlaps}`). Keep the call form, exit codes, and a pointer to `fab-setup.md` for parsing.

`## upgrade-repo Version Resolution`, `## fab doctor`, `## fab kit-path`, `## fab setup`: same keep/drop rule. Strip the ~10 `internal/…`/`.go` citations in this file (Constitution V), keeping the behaviour each one describes.

### 2. `_cli-fab.md` core (31,119 B today)

- **The router sentence stays byte-identical.** The `## Calling Convention` paragraph starting "`fab <command> <subcommand> [args...]`. `fab` is a router dispatching workspace commands (`init`, `upgrade-repo`, `sync`, `update`, `doctor`, `migrations-status`) to `fab-kit` …" is parsed by `src/go/fab-kit/cmd/fab/clifab_doc_test.go` and `src/go/fab/cmd/fab/lifecycle_collision_test.go`. Do not edit it.
- **`## fab score`**: the composite formula (`0.20*S + 0.30*R + 0.30*A + 0.20*D`) and the grade bands (80/50/20) are owned by `_srad.md` (line ~39, verified at intake). Replace their restatement here with a pointer to `_srad.md`. Keep the **penalty curve** (`penalty(c)` piecewise function, `score = clamp(5.0 − Σ penalty, 0, 5)`), the no-hard-fail / no-coverage-factor rules, and the **gate** (flat 3.0, `--check-gate` exit). Keep `### Schema` and `### Template` if they carry the caller contract; trim history.
- **`### fab batch`**: keep the agent form (`fab batch archive --quiet --yes`) and the refusals (launch requires `$TMUX` then `wt`; non-TTY stdin without `--yes` refuses; `--dry-run` and `--yes` are mutually exclusive; an empty archivable set is a benign exit-0 no-op). Point at `--help` for flags.
- `## fab change`, `## fab status`, `## fab resolve`, `## fab preflight`, `## fab log`: apply the keep/drop rule. Specifically protected: `### stage_hooks` in full, including the post-hook re-run trap; the `--or-none` token rules; the archive soft-skip line; `## Common Error Messages`.
- Narration (2 fragments) and the 1 `internal/…`/`.go` citation in this file.

### 3. `_cli-fab-pr.md` (9,628 B today)

- `## fab pr-meta`: keep the call form, the required `--type`, the empty-stdout rule, and the marker lines (exact strings).
- `## fab impact`, `## fab pr-sync`: keep/drop rule. Keep pr-sync's consumer pointer (`_pipeline.md` § PR Boundary Procedure).
- Strip the 4 `internal/…`/`.go` citations; strip the narration fragment.

### 4. `_cli-fab-docs.md` (8,249 B today)

- Keep the `--check` exit table, the JSON fields, the warning kinds including the **sampling lower-bound rule**, the manual/generated marker strings (`<!-- fab docs-index:manual:start -->` / `…:manual:end -->` and the generated-header line), and the first-run seed-import sentence that C1 added (six skills point at it).
- **Leave the `fab memory-index` alias pointer (~line 125) alone.** Deleting it is S4's job (S4 runs in parallel and owns the older-binary fallbacks it belongs to). Touching it here would collide with S4.

### 5. `_cli-fab-pane.md` (72,667 B today → target ~30 KB)

- **State two things once, under `## fab pane`:** the two-arm `ready` mechanics (the `@rk_pane_agent_state` read arm and the capture/heuristic arm), and the `deliver` sequence. `### ready`/`### deliver` under `## fab dispatch` then add only their record gates (what the dispatch record must hold, the refusals: headless record, dead pane, missing prompt file, delivered-without-result mid-stage).
- **Restart-alias guard → once.** The guard (stated at baseline :108, 254, 336, 343, 370) gets one owner, most likely `### restart`. The other sites point at it or drop it.
- **Drop**: placement internals (baseline :246-252: how the worker column is carved, split geometry mechanics beyond the caller-visible `dispatch.min_cols`/`min_rows` floor and the window fallback); `setsid`/`SysProcAttr` detail in `#### Interactive-shell launch` (keep the caller contract: the `$SHELL -i -c` wrap and the `; exec $SHELL` fallback); wait's `DeriveState` internals (keep wait's tick, timeout, exit codes and the states it reports); reap's "why this lives in Go" passages (keep what reap does, when it acts, and that a missing record is an error); `map`'s rk-delegation internals (keep the identity-key contract and output fields); agent-state version history (baseline :30).
- **Retired "operator" wording** at the description (line 3) and the "two-tier tmux hierarchy: an operator opens worktree agents as windows" passage (~line 256).
- Strip the 2 `internal/…` citations; strip the 5 narration fragments.
- **Keep untouched in substance**: the dispatch status state tables (`running`/`done`/`failed`/`failed (no-result)`/`orphaned`, and the pane arm's three-state subset); the mid-stage refusal; `delivered` reported even when false; `### fab dispatch resolve`'s output contract (the structured YAML: gig's answer verbatim plus fab's `dispatch:` rung); `### open`'s `--reuse-pane <from-stage>` refusals (P2); `### reap` semantics and the deferred-reap rules the `_dispatch.md` helper points at.

### 6. `_cli-agents.md` (34,961 B today → target ~22 KB)

- **CLI dictionary (Half B: `### claude`, `### codex`, `### agy`, `### kimi`, ~8.6 KB + `### Dictionary Discipline` 2.9 KB).** `gig clis show <cli>` owns argv (`start`/`run`), prompt mode (e.g. kimi ships `prompt: flag:-p`), fills and capabilities (checked at intake: `gig clis show kimi` prints all of these). Each per-CLI entry shrinks to: one line pointing at `gig clis show <cli>`, the model-discovery recipe pointer, and **observed quirks only**: trust walls, kimi's box-rune echo, `-p` takes an argument, kimi rejects `--yolo` with `-p`, codex's headless entry being a subcommand (`codex exec`) rather than a flag. Drop version-verified claims that conflict with gig's own definitions.
- **Keep** `### Codex MCP Bridge (recipe)`. The memory Requirement says the dictionary carries it as session-configuration recipe text, and the Brief does not cut it. Trim narration only.
- **Keep the exec contract** (line ~159, "the owner statement — point here, never restate"): a CLI's `start` command MUST exec its binary. It is on the do-not-cut list and owned here (memory `runtime/clis-and-profiles.md` cites it).
- Half A procedures (Spawn Composition 7.7 KB, Pre-Send Validation, Delivery Probe, Peek, Await): apply the keep/drop rule; drop narration (6 fragments) and the retired "operator" wording in the description (line 3); retired-keys mentions point at `_cli-fab-lifecycle.md` § fab config.

### 7. `_cli-external.md` (8,153 B today → target ~5 KB)

Apply the keep/drop rule. `wt`/`idea`/`hop`/`rk` usage is already delegated to `<tool> skill`; trim restated delegation rationale. Keep the fab-owned content: the pipeline-escalation `rk notify` send, the agent-messaging and pane peek/kill/process pointers, the `help-dump` contract and the binary gate. Keep `## tmux` usage notes that are fab-specific gotchas.

### 8. Do-not-cut list (verbatim from the Brief, restated as a checklist for review)

- [ ] `stage_hooks` section, including the post-hook re-run trap (`_cli-fab.md`)
- [ ] `--or-none` token rules (`_cli-fab.md` § fab resolve)
- [ ] dispatch status state tables (`_cli-fab-pane.md`)
- [ ] the mid-stage refusal (`fab dispatch deliver`)
- [ ] `delivered` reported even when false
- [ ] the archive soft-skip line (`_cli-fab.md` § fab change)
- [ ] `## Common Error Messages` (`_cli-fab.md`)
- [ ] the exec contract (`_cli-agents.md` ~159)

### 9. Narration and Constitution V sweep (all seven files)

Measured at intake on current HEAD (narrower regex than the audit's): `internal/`/`.go`/`src/go` citations: lifecycle 10, pr 4, pane 2, core 1. Narration fragments (change IDs, `#NNN`, "removed/added in X.Y", "finding F…", "probed live", "verified …", `has_fab`, "operator"): agents 6, pane 5, lifecycle 3, core 2, pr 1. At apply, sweep with a wider net. The audit counted ~90 fragments across the baseline file, including "since 260810-1lah", "legacy `{has_fab}`" and "finding F49" styles. Rewrite each as present-tense truth or delete it. Keep the behaviour any citation describes; drop the path.

After the sweep, run:
```bash
grep -nE 'internal/|[a-z_]+\.go\b|src/go' src/kit/skills/_cli-*.md          # expect: none
grep -nE '\b2[56][01][0-9]{3}-[a-z0-9]{4}\b|#[0-9]{3}\b' src/kit/skills/_cli-*.md   # expect: none
grep -rn 'fab agent' src/kit/skills                                         # expect: none
```

### 10. Verification

- `go test ./...` in `src/go/fab` and `src/go/fab-kit` (at minimum the three content guards: `clifab_doc_test.go` + `lifecycle_collision_test.go` for the router sentence, `config_retired_test.go` for `fab agent`, and `kit_portability_test.go` for Constitution V citations). No Go code changes, so they must pass unchanged.
- Re-grep every `§` pointer into the seven files from `src/kit/**` and confirm each target heading still exists and still says what the pointer claims.
- Report before/after bytes per file in the PR body, against the targets.

## Affected Memory

- `runtime/agent-primitives`: (modify) Rewrite the Requirement "The CLI dictionary carries stable grammar and discovery recipes, never catalogs" (and the matching scenario and the Design Decision "The CLI Dictionary Ships Discovery Recipes, Not Model Catalogs") so present truth reads: `gig clis show <cli>` owns invocation grammar (argv, prompt mode, fills, capabilities); the dictionary carries only observed quirks, the model-discovery recipe pointer, and the codex MCP-bridge recipe. Record the reason: gig's own definition is the drift-free owner.
- `distribution/kit-architecture`: (modify) In the Design Decision "The CLI Reference Is Split by Consumer" (or a sibling decision), record the content rule: the CLI references carry the caller-facing contract (signatures, exit codes, output forms, refusals, ordering gotchas); `--help` owns flag descriptions; Go internals and history are not documented there. Update the `_cli-agents.md` row description if it claims the dictionary carries invocation grammar.

## Impact

- **Files edited**: `src/kit/skills/_cli-fab.md`, `_cli-fab-lifecycle.md`, `_cli-fab-pr.md`, `_cli-fab-docs.md`, `_cli-fab-pane.md`, `_cli-agents.md`, `_cli-external.md`. Other `src/kit/**` files only if a heading they point at merges or renames (pointer retarget only).
- **Sibling sweep (Rule 5)**: grep `docs/memory/` and the aggregate specs (`docs/specs/skills.md`, `glossary.md`, `architecture.md`, `harness-adapters.md`, `stage-models.md`) for claims about what these files contain, e.g. "the dictionary records invocation grammar" or "`_cli-fab-pane.md` § X documents Y" for a section that moves or is cut. Known memory files citing the CLI references: `runtime/{clis-and-profiles,agent-primitives,dispatch,pane-commands}.md`, `pipeline/{execution-skills,schemas,change-lifecycle}.md`, `distribution/{distribution,kit-architecture}.md`, `_shared/{context-loading,configuration}.md`, `memory-docs/{specs-index,docs-index,distill,templates}.md`. Most cite headings that will stay; re-verify.
- **No Go change, no behaviour change, no migration.** Tests must pass unchanged.
- **Parallel steps**: S3 (intake and git skills) and S4 (docs, code, internal skills) run concurrently on disjoint files. S4 owns the `fab memory-index` alias pointer in `_cli-fab-docs.md`, so S2 leaves it alone. B1 and B3 have already merged.
- **Runtime effect**: every skill or worker that follows a pointer into these files loads less text. The target cut across the seven files is roughly 207 KB → ~95 KB.

## Open Questions

None blocking. The Brief is specific, and its open points have defaults recorded in Assumptions: size targets are directional (#4), the owner of the retired-keys notice moves with L3 (#3), and the S4 boundary (#6).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Scope is the seven `src/kit/skills/_cli-*.md` files (the Brief's `_cli-fab*.md` now means the four post-L3 files: core, lifecycle, pr, docs, plus pane, agents, external) | Plan Brief S2 file list plus L3's merged split (#738) | S:95 R:90 A:95 D:95 |
| 2 | Certain | Prose-only: no behaviour, Go or migration change; a sentence of uncertain load-bearing status is kept and listed in the PR body | Plan Rule 6 and Decision "Load-structure first, prose second" | S:95 R:85 A:95 D:95 |
| 3 | Certain | The retired-agent-keys notice gets its single owner in `_cli-fab-lifecycle.md` § fab config, not `_cli-fab.md` | The plan says "`_cli-fab` § fab config", written before L3 moved that section to lifecycle; the intent is "where fab config is documented" | S:80 R:90 A:90 D:85 |
| 4 | Confident | Size targets are directional; the caller-facing contract and the do-not-cut list win over any byte target; measured before/after bytes are reported in the PR | The plan's numbers conflict (`_cli-fab` total ~38 KB vs config alone ~20 KB vs L3's ~32 KB per-file sum); the plan's goal is "no contract lost" | S:75 R:85 A:80 D:70 |
| 5 | Certain | The comparison baseline is a source-built `--help` dump of both `src/go/fab/cmd/fab` and `src/go/fab-kit/cmd/fab-kit`, not the pinned `fab` | Plan Current state: `fab/.fab-version` pins the repo's `fab` to a release, so plain `--help` reflects the pin | S:90 R:95 A:90 D:90 |
| 6 | Certain | The `fab memory-index` alias pointer in `_cli-fab-docs.md` is left for S4 | The S4 Brief explicitly deletes it with the older-binary fallbacks; S2 ∥ S4 must not collide | S:85 R:90 A:85 D:85 |
| 7 | Certain | Section headings that other `src/kit/**` files point at stay stable; any merge or rename retargets every pointer in the same change | Owner-or-pointer decision; dangling pointers are an O1 audit signal | S:80 R:85 A:85 D:85 |
| 8 | Certain | The `_cli-agents.md` per-CLI entries shrink to a `gig clis show <cli>` pointer plus observed quirks; the codex MCP-bridge recipe and the exec contract stay | The Brief names gig as owner of argv, prompt mode and fills (verified: `gig clis show kimi` prints them); a memory Requirement says the dictionary carries the MCP recipe; the exec contract is on the do-not-cut list | S:80 R:85 A:85 D:80 |
| 9 | Certain | The `## fab score` composite formula and bands become a pointer to `_srad.md`; the penalty curve and 3.0 gate stay in `_cli-fab.md` | The Brief says so, and `_srad.md:39` was verified at intake as the owner of the composite and the 80/50/20 bands | S:90 R:90 A:95 D:90 |
| 10 | Certain | The migrations-status JSON schema is dropped from `_cli-fab-lifecycle.md` in favour of a pointer to `fab-setup.md` | The Brief says so, and `fab-setup.md:323` was verified at intake as the consumer that parses those fields | S:90 R:90 A:90 D:90 |
| 11 | Confident | Affected memory is `runtime/agent-primitives` (dictionary Requirement rewrite) and `distribution/kit-architecture` (content rule); other memory and specs are swept for stale claims but are expected to need few edits | The dictionary Requirement contradicts the Brief's "gig owns argv"; the other memory files cite headings that stay | S:75 R:85 A:80 D:75 |
| 12 | Certain | The router sentence in `_cli-fab.md` § Calling Convention stays byte-identical, and the string `fab agent` never appears in `src/kit/skills` | Go tests parse it (`clifab_doc_test.go`, `lifecycle_collision_test.go`) and guard against it (`config_retired_test.go`) | S:95 R:90 A:95 D:95 |

12 assumptions (10 certain, 2 confident, 0 tentative, 0 unresolved).
