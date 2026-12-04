---
name: fab-archive
description: "Optional post-merge housekeeping. Stage a completed change's deletion, record it in the archive ledger, or restore the change from Git."
---

# /fab-archive [<change-name>] | restore <change-name> [--switch]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

## Archive

The optional change name overrides the active change. Run `fab preflight [change-name]`
per `_preamble.md` and require `progress.hydrate: done`. If hydrate has not completed,
report `Hydrate has not completed. Run /fab-continue to hydrate memory first.` and stop.

Run the command with the change ID or name from preflight:

```sh
fab change archive <change> --report
```

The command checks that the folder contains tracked files in a Git work tree.
It refuses untracked files and staged or working-tree changes outside
`.status.yaml`, naming paths to commit or discard. Preflight can refresh
`.status.yaml`.

The command derives the title from the intake, falling back to the humanized
slug. It appends to `fab/changes/archive.jsonl`, stages the deletion of the
change folder, marks the exact-ID backlog item, clears the pointer if it
targets this change, and removes transient dispatch state on a best-effort
basis. The ledger and any tracked backlog update are staged for the caller
to commit.

If stdout gives `already archived: <name>`, display the soft skip. The command
retries the backlog mark on re-archive.

## Restore

Run restore without preflight or the hydrate guard. Pass the required archived
change name, case-insensitive substring, or four-character ID. Use `--switch`
to activate the restored change.

```sh
fab change restore <change-name> [--switch] --report
```

The command uses the ledger's historical path to recover files from Git. A
staged deletion can be undone from HEAD. The restored folder and ledger update
are staged for the caller to commit. Git supplies the original artifacts and
status, and dispatch state stays absent.

Use `fab change list --archive` if the name did not match. If multiple entries
match, use the complete name or a unique ID.

## Output

Print the command's stdout verbatim. On error, show stderr and any partial
report, then stop. On success, use the `_preamble.md` state table for the
`Next:` line. Use the initialized state after archive and the restored
change's state after restore. Include the activation preamble when restoring
without `--switch`.
