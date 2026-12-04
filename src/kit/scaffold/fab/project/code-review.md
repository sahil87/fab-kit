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

## Parsimony Pass

<!-- Single project-level knob for the review-stage parsimony pass.
     Threshold values (100 net added lines) and the change-type skip list
     (docs, chore, ci) are hard-coded in the kit and NOT configurable here. -->

- Enabled: true

## Project-Specific Review Rules

<!-- Name each rule and identify the ones that are must-fix. Examples:
     - All public APIs need integration tests
     - No new dependencies without justification in the spec
     - Database migrations must be reversible
     - All user-facing strings must be internationalized -->
