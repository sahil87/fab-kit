# Code Review

<!-- Optional review policy consumed by the validation sub-agent during review.
     Projects opt in by creating this file. All sections are independently optional.
     Delete or leave empty any section that doesn't apply to your project.

     This file guides the REVIEWING agent (critic). For the WRITING agent (author),
     see code-quality.md. Different cognitive modes, different concerns. -->

## Severity Definitions

<!-- Set project severity definitions within the kit's must-fix floor. -->

- **Must-fix** requires a basis under the kit-fixed floor in `_review.md` § Findings & Verdict. Declare any additional project must-fix classes under `## Project-Specific Review Rules`.
- **Should-fix**: Code quality issues, pattern inconsistencies — addressed when clear and low-effort
- **Nice-to-have**: Style suggestions, minor improvements — may be skipped

## Review Scope

<!-- What the review sub-agent inspects. Adjust to exclude generated code,
     vendor directories, or other paths that shouldn't be reviewed. -->

- Changed files only (files touched during apply)
- Skip generated code and vendor directories
- Skip binary files and assets

## False Positive Policy

<!-- How to suppress or override findings the reviewer flags incorrectly.
     Use inline comments in source code to mark intentional deviations. -->

- Inline `<!-- review-ignore: {reason} -->` in markdown files
- Inline `// review-ignore: {reason}` or `# review-ignore: {reason}` in code files
- Suppressed findings are noted in the review report but not counted as failures

## Rework Budget

<!-- Applies to the autonomous loop. See `_pipeline.md` § Auto-Rework Loop
     for the fixed escalation rule. -->

- Max cycles: 3

## Project-Specific Review Rules

<!-- These are must-fix unless noted. They encode the constitution's Additional
     Constraints and the recurring rework causes for this repo. -->

- **CLI ⇒ docs + tests** — a change to the `fab` Go binary's command signatures MUST update the CLI reference partial that owns the command's family — `src/kit/skills/_cli-fab.md` (core pipeline commands `fab change`, `fab status`, `fab score`, `fab preflight`, `fab log`, `fab resolve`, plus `fab batch`, `fab shell-init`, `fab skill`, `fab fab-help`, and `fab help-dump`), `_cli-fab-lifecycle.md` (workspace commands, `fab config`, `fab doctor`, `fab migrations-status`, `fab setup`, `fab kit-path`), `_cli-fab-pr.md` (`fab impact`, `fab pr-meta`, `fab pr-sync`), `_cli-fab-docs.md` (`fab docs-index`), and `_cli-fab-pane.md` (`fab pane`, `fab dispatch`) — and include corresponding test updates.
- **Canonical source only** — flag any edit under `.agents/skills/` (always deployed) or `.claude/skills/` (deployed when `claude` is available by `fab sync`, ignored via the generated per-target manifest); kit changes belong in `src/kit/`.
- **Migrations for user-data restructuring** — changes touching config/`.status.yaml`/archive layout MUST ship a `src/kit/migrations/` file, not an ad-hoc script.
- **Go changes ship tests** — a `.go` change without accompanying test updates is a must-fix gap; tests conform to the spec, never the reverse (Constitution VII).
- **Markdown-only artifacts** — no binary/proprietary formats; standard CommonMark.
- **Deployed content cites fab-kit-only paths** — any `src/kit/**` file that names fab-kit's `docs/specs/*`, `docs/memory/*` (outside the host convention paths), `docs/site/*`, or `src/go/*` as an authority is a must-fix; restate the rule in the skill instead (Constitution V; the Go guard fails on it).
