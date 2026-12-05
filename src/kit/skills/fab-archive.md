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

The command requires a `.status.yaml` in HEAD and a valid, stageable ledger.
Resolve any ledger or backlog merge conflict before retrying. The guard lists
all offending paths in one refusal, grouped by reason. Commit or discard
untracked or changed files, move ignored files aside, and clear Git's
`assume-unchanged` or `skip-worktree` flags. The guard allows preflight's changes
to a committed `.status.yaml` and Fab's empty lock files.

The command derives the title from the intake, falling back to the humanized
slug. It appends to `fab/changes/archive.jsonl`, stages the deletion of the
change folder, marks the exact-ID backlog item, clears the pointer if it
targets this change, and removes transient dispatch state on a best-effort
basis. The command stages the ledger. It stages a tracked backlog only when
the working file exactly matches the staged version with this one mark
applied. If other unstaged edits are present, the mark stays in the worktree
and the report shows `done (not staged — fab/backlog.md has other changes)`.

If stdout gives `already archived: <name>`, display the soft skip. A retry
restages the ledger and uses the same comparison for the backlog, including
when a previous attempt wrote the mark before staging failed. Staging errors
produce a non-zero exit.

For legacy projects, run `fab change archive --migrate-legacy --report`. See
`_cli-fab.md` § fab change for its behavior.

## Restore

Run restore without preflight or the hydrate guard. Pass the required archived
change name, case-insensitive substring, or four-character ID. Use `--switch`
to activate the restored change.

```sh
fab change restore <change-name> [--switch] --report
```

The command uses the ledger's historical path to recover files from Git and
requires `.status.yaml` at that revision. It uses HEAD when the deletion is
staged. If the active folder and Git index already match HEAD after an
interrupted restore, a retry stages the ledger cleanup. A legacy source still
tracked in HEAD and the index produces an error and keeps the ledger entry.
The restored folder and ledger update are staged for the caller to commit.
Git supplies the original artifacts and status, and dispatch state stays absent.

Use `fab change list --archive` if the name did not match. If multiple entries
match, use the complete name or a unique ID.

## Output

Print the command's stdout verbatim. On error, show stderr and any partial
report, then stop. On success, use the `_preamble.md` state table for the
`Next:` line. Use the initialized state after archive and the restored
change's state after restore. Include the activation preamble when restoring
without `--switch`.
