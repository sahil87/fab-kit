---
name: _memory-write
description: "Write discipline for memory writers: post-write self-check, refuse-before-regen guard, generated indexes and logs, and index stubs."
user-invocable: false
disable-model-invocation: true
metadata:
  internal: true
---
# Memory Write Discipline

## Post-write self-check

Before regeneration, re-read the memory files written this run. Strip newly introduced transition phrasing (`renamed`, `now`, `previously`, `no longer`, ``was `old.value` ``), change-keyed deltas below existing text on the same topic, and change IDs in headings. Confirm each touched `description:` still routes and meets the rules in `$(fab kit-path)/templates/memory.md`. Leave corpus debt to `/docs-distill-memory`.

## Refuse before regeneration

The guard applies to every memory writer except `/docs-reorg-memory`, which handles remediation and regenerates after the user approves its proposal (see `docs-reorg-memory.md` § Step 5: User Confirmation & Apply).

Before regenerating, run `fab docs-index docs/memory --check`. On destructive loss (exit 2), refuse to regenerate and print:

```
→ run /docs-reorg-memory to remediate (it relocates removal-history rows to _shared/removed-domains.md and backfills description: frontmatter via /docs-hydrate-memory) before regenerating.
```

See `_cli-fab-docs.md` § fab docs-index for exit tiers, blocking findings, and first-run adoption.

## Regenerate generated files

Run `fab docs-index docs/memory` to write the root (domains only), domain and sub-domain indexes, and folder logs. Never hand-edit generated rows or hand-merge generated `index.md` or `log.md`: resolve topic files and any seed inputs, rerun the generator, and take its output wholesale (`$(fab kit-path)/reference/fkf.md` §5). See `_cli-fab-docs.md` § fab docs-index for the `manual` block.

## Stub before indexing

Before regeneration, create each new domain or sub-domain `index.md` as a stub containing only its one-line `description:` frontmatter. The generator fills the body and preserves the description.
