# fab-kit Constitution

## Core Principles

### I. Pure Prompt Play
All workflow logic MUST live in markdown skill files and scripts. There SHALL be no package managers, no build steps, and no runtime frameworks. External tool dependencies MUST be limited to single-binary utilities (e.g., `yq`, `gh`) that require no runtime or library installation. Any AI agent that can read markdown and execute shell commands can drive the workflow.

### II. Docs Are Source of Truth
Centralized documentation in `docs/memory/` SHALL be the authoritative source for system behavior and design decisions. Specifications and plans are transient artifacts within changes; the hydrated memory is permanent. All agents MUST consult memory files before generating specs or plans.

### III. Idempotent Operations
All skills MUST be safe to re-run without side effects. Running a skill twice with the same inputs SHALL produce the same result. Skills MUST NOT corrupt or lose data on repeated invocation. This enables fearless experimentation and recovery from interruptions.

### IV. Markdown-Only Artifacts
Workflow artifacts MUST use plain Markdown, YAML for configuration and status, or JSONL for append-only machine logs such as a change's `.history.jsonl` and `fab/changes/archive.jsonl`. No binary formats, no proprietary document formats, no generated images. This ensures artifacts are diffable, versionable, and readable by any tool.

### V. Portability
Kit content (skills, templates, migrations) lives in the system cache at `~/.fab-kit/versions/<version>/kit/`, managed by the `fab` binary (`brew install fab-kit`). User projects contain only `fab/` (config, changes, backlog), `.agents/skills/` (always deployed), and `.claude/skills/` (deployed when `claude` is available). Both deployed copies are ignored via the generated per-target `.gitignore` manifests `fab sync` writes. The kit SHALL have no assumptions about the host project's structure, language, or toolchain beyond the presence of a `fab/` directory. Project-specific configuration belongs in `fab/project/config.yaml` and `fab/project/constitution.md`, not in the kit.

Deployed kit content (`src/kit/skills/`, `src/kit/templates/`, `src/kit/migrations/`, `src/kit/scaffold/`, `src/kit/reference/`) MUST NOT reference files that exist only in the fab-kit repository. A deployed file MAY cite another kit skill or helper (e.g. `_cli-fab-pane.md` § fab dispatch), a `fab` command, a `fab/project/` file, a `$(fab kit-path)/…` deployed asset, or a documented convention path in the host project (e.g. `docs/memory/index.md`). It MUST NOT cite fab-kit's own `docs/specs/*`, `docs/memory/*`, `docs/site/*`, or `src/go/*` as an authority or rule owner; external repositories' doc paths are covered by the same prohibition — an external standard or spec is named in prose or by URL, never by a bare relative path. Rule ownership that lives in fab-kit's docs is carried into the deployed file by restating the operative rule, not by pointer; the fab-kit doc may then point at the skill.

### VI. Specs Are Pre-Implementation Design Intent
Specifications in `docs/specs/` are human-curated, pre-implementation artifacts that capture the *planned* design. Their specification content MUST NOT be auto-generated or overwritten by tooling. Index/navigation files are an exception: tooling MAY generate index tables as navigation aids. For marker-delimited generated blocks, prose outside the block remains human-owned and MUST NOT be changed by generation. Specs record the "why" and conceptual intent behind features; `docs/memory/` records what actually shipped. Agents SHOULD consult specs for design rationale and architectural context when generating change artifacts.

### VII. Test Integrity
Tests MUST conform to the implementation spec — never the other way around. When tests fail, the fix SHALL either (a) update the tests to match the spec, or (b) update the implementation to match the spec. Modifying implementation code solely to accommodate test fixtures or test infrastructure is prohibited. Specs are the source of truth; tests verify conformance to specs.

## Additional Constraints

- Research documentation SHOULD maintain clear attribution to source projects (SpecKit, OpenSpec)
- Cross-cutting findings SHOULD reference the specific analyses they synthesize
- All markdown MUST use standard CommonMark syntax for maximum compatibility
- Changes to the `fab` CLI (Go binary) MUST include corresponding test updates and MUST update the CLI reference partial that owns the command's family — `src/kit/skills/_cli-fab.md` (core pipeline commands `fab change`, `fab status`, `fab score`, `fab preflight`, `fab log`, `fab resolve`, plus `fab batch`, `fab shell-init`, `fab skill`, `fab fab-help`, and `fab help-dump`), `_cli-fab-lifecycle.md` (workspace commands, `fab config`, `fab doctor`, `fab migrations-status`, `fab setup`, `fab kit-path`), `_cli-fab-pr.md` (`fab impact`, `fab pr-meta`, `fab pr-sync`), `_cli-fab-docs.md` (`fab docs-index`), and `_cli-fab-pane.md` (`fab pane`, `fab dispatch`) — with any new or changed command signatures
- `src/kit/` is the canonical source for all kit content (skills, templates, migrations). `.agents/skills/` (always) and `.claude/skills/` (when `claude` is available) contain deployed copies produced by `fab sync` — fab's copies are ignored via generated per-target `.gitignore` manifests, and the directories are never edited directly.
- The core pipeline is six stages (`intake → apply → review → hydrate → ship → review-pr`). All human judgment is frontloaded to intake (the sole confidence gate); everything after intake through `ship` — the terminal stage — runs unattended unless review-rework exhausts. `review-pr` remains a valid stage in the state machine but is entered only manually via `/git-pr-review`; the pipeline never activates it on its own. Requirement capture is co-generated into `plan.md`'s `## Requirements` section at apply entry — there is no separate `spec` stage or `spec.md` artifact

### Toolkit Standards

This tool is part of the shll toolkit and MUST conform to the toolkit's published standards. The standards are enumerated by running `shll standards` — each entry names what it governs; read one with `shll standards <name>`. Before changing the CLI surface, help output, README.md, or docs/site/, the change MUST be checked against the standards governing that surface. If shll is unavailable, the canonical sources are the shllai/shll-cli repository's docs/site/standards/ tree (rendered on https://shll.ai). Standards added or revised there bind this repo without further amendment to this constitution.

## Governance

**Version**: 1.10.0 | **Ratified**: 2026-02-06 | **Last Amended**: 2026-12-04

<!-- 2026-06-01 (260601-j6cs): Merged the `spec` stage into `apply` and frontloaded
     SRAD scoring to intake — pipeline 7→6 stages, single intake gate, spec.md absorbed
     into plan.md `## Requirements`. Dated + explained per the change's governance note;
     no new normative MUST-rule was added (the existing constraints already cover it). -->

<!-- 2026-06-11 (260611-zc9m): Extended the skill helper model — new `_srad` helper
     (SRAD framework extracted from `_preamble.md`, declared via `helpers:` by the six
     planning skills) and stage-conditional in-body helper loading (used by fab-continue
     for `_generation`/`_review`). Content relocation only, zero semantic loss; the
     `_cli-fab.md` reference in the CLI constraint above is unaffected. No new normative
     MUST-rule was added. -->

<!-- 2026-07-18 (260717-y8it): Added the `### Toolkit Standards` article under Additional
     Constraints — binds this repo to the sahil87 toolkit's published standards via the
     `shll standards` enumeration (canonical source: sahil87/shll docs/site/standards/,
     rendered on https://shll.ai). Deliberately enumerates nothing (no standard names,
     counts, or per-standard URLs) so the article stays correct as standards evolve.
     New normative MUST-rule added → minor version bump 1.3.0 → 1.4.0. -->

<!-- 2026-07-18 (260718-udwv): Renamed the toolkit "sahil87 toolkit" → "shll toolkit"
     in the `### Toolkit Standards` article body, tracking the upstream toolkit rename
     (sahil87/shll#56). Cosmetic wording only — no normative rule changed, no
     enumeration added or removed; the `sahil87/shll` canonical-source reference is a
     repo identifier and stays verbatim. No version bump (stays 1.4.0); Last Amended
     already 2026-07-18. -->

<!-- 2026-08-11 (260811-xy7a): Narrowed the SPEC-mirror rule in Additional
     Constraints — a `src/kit/skills/*.md` change now MUST update its
     `docs/specs/skills/SPEC-*.md` mirror only when it alters the skill's flow, tool
     usage, or sub-agent structure; prose-only edits no longer trigger mirror
     updates. The mirrors themselves were condensed to structural quick-reference
     (title + header + Flow + Tools + Sub-agents) in the same change, with
     load-bearing Summary content migrated into `docs/memory/` as present truth.
     Narrows/rewords a normative MUST rule → minor version bump 1.4.0 → 1.5.0. -->

<!-- 2026-08-11 (260811-rehi): Removed the SPEC-mirror rule from Additional
     Constraints outright and deleted the `docs/specs/skills/` mirror tree (36
     `SPEC-*.md` files) — the mirrors' main output had become work about themselves
     (meta-consistency review load, unread drift). The condensed Flow skeletons were
     folded into the per-skill sections of `docs/specs/skills.md` (behavioral partials
     under § Skill Helpers § Partial Flow Skeletons) before deletion, and the
     enforcement/sweep machinery (code-review must-fix rule, code-quality
     anti-pattern + sweep class, skills.md checklist item 6, docs-reorg-specs
     reserved-path carve-outs) was stripped with them. Removes a normative MUST rule
     → minor version bump 1.5.0 → 1.6.0. -->

<!-- 2026-08-29 (260828-jjg0): Reworded the gitignore descriptions in Principle V and
     the `src/kit/` canonical-source constraint — deployed skill copies are now ignored
     via the generated per-target `.gitignore` manifest `fab sync` writes, not by a
     blanket `/.claude` directory ignore (removed in 2.23.0). Wording-only; no MUST-rule
     changed, so no version bump (udwv precedent). -->

<!-- 2026-09-08 (260908-t513): Added `.agents/skills/` alongside `.claude/skills/` in
     Principle V and the canonical-source constraint to reflect both always-on deployed
     copy locations. Wording-only; no MUST-rule changed, so no version bump. -->

<!-- 2026-09-08 (260908-yd9s): Reworded Principle V and the canonical-source
     constraint to distinguish the always-on portable .agents/skills/ target from
     the Claude-gated .claude/skills/ target. Wording-only; no normative rule
     changed, so no version bump (stays 1.6.0). -->

<!-- 2026-09-08 (260908-flt3): Carved index/navigation files out of Principle VI's
     generation prohibition. Generated navigation does not author specification
     content; prose outside generated blocks remains human-owned. User-confirmed
     amendment enables docs-index on docs/specs. Narrows a normative MUST rule
     → minor version bump 1.6.0 → 1.7.0. -->

<!-- 2026-09-10 (260910-d5tk): Added a deployed-content citation rule to Principle V —
     kit content that `fab sync` deploys MUST NOT cite fab-kit-only paths (docs/specs/*,
     docs/memory/*, docs/site/*, src/go/*) as an authority or rule owner; owned rules are
     restated in the deployed file, and the fab-kit doc points at the skill. Motivated by a
     customer-repo report of dead docs/specs/*.md pointers in deployed skills (13 sites, 7
     files, oldest from #308 — the change that introduced Principle V). New normative
     MUST-rule added → minor version bump 1.7.0 → 1.8.0. -->

<!-- 2026-09-11 (260910-si4k): Reworded the CLI⇒docs constraint in Additional
     Constraints and the Principle V example to name the CLI reference's new
     command-family split — `_cli-fab.md` (core), `_cli-fab-pane.md`
     (`fab pane`, `fab dispatch`), `_cli-fab-operator.md` (`fab operator`,
     `fab agent`) — and applied the same wording to the code-quality.md and
     code-review.md restatements. Wording-only; no MUST rule added or changed,
     so no version bump (udwv / jjg0 / t513 / yd9s precedent). -->

<!-- 2026-09-13 (260913-ga0v): Added the user-level operator skill to Principle
     V and the canonical-source constraint — one sentence/clause each naming the
     machine-level `fab-operator` pointer `fab sync` writes to `~/.agents/skills/`
     (always) and `~/.claude/skills/` (when `claude` is available). Wording-only;
     no MUST rule added or changed, so no version bump (udwv / jjg0 / t513 /
     yd9s / si4k precedent). -->

<!-- 2026-10-08 (261007-4p4z): Reworded the trailing clause of the six-stage
     pipeline constraint — `ship` is now the automatic pipeline's terminal stage
     and `review-pr` is entered only manually via `/git-pr-review`. The
     six-stage enumeration stays literally true (`review-pr` remains in the
     state machine); no MUST rule added or changed, so no version bump (j6cs
     precedent — a pipeline-shape change recorded wording-only). -->

<!-- 2026-11-17 (261117-egu4): Removed the retired user-level operator
     pointer from the portability/canonical-source wording and consolidated the
     CLI-reference rule on `_cli-fab.md` (including `fab agent`) and
     `_cli-fab-pane.md`, tracking the deleted fab operator surface. Wording-only;
     no MUST rule added or changed, so no version bump. -->

<!-- 2026-12-02 (261202-8ixj): Dropped "including `fab agent`" from the CLI-reference
     constraint — `fab agent` was removed (it exits 2 with a pointer to gig) and its
     replacement query, `fab dispatch resolve`, belongs to `_cli-fab-pane.md`. Same
     wording applied to the code-quality.md and code-review.md restatements.
     Wording-only; no MUST rule added or changed, so no version bump (egu4 / si4k
     precedent). -->

<!-- 2026-12-04 (261204-c0z4): Split the CLI reference by consumer and named the five
     owning partials in Additional Constraints. The user approved the amendment and
     minor version bump from 1.8.0 to 1.9.0 in the skill-optimization plan on
     2026-12-03. -->

<!-- 2026-12-04 (261204-jmr3): Amended Principle IV to permit JSONL for append-only
     machine logs. This covers per-change history and the archive ledger.
     Minor version bump from 1.9.0 to 1.10.0. -->

<!-- 2026-12-18 (261218-robd): Updated the canonical standards repository pointer
     in `### Toolkit Standards` from `sahil87/shll` to `shllai/shll-cli`, tracking
     the GitHub organization migration and repo rename. Wording-only; no normative
     MUST-rule added or changed, so no version bump (stays 1.10.0; udwv precedent). -->
