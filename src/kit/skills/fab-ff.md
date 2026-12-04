---
name: fab-ff
description: "Fast-forward through hydrate — confidence-gated pipeline from intake through hydrate, with the one-time light/full lane fork on plan task count (--light/--full override; light lane runs task execution and hydrate inline), sub-agent review in both lanes, bounded auto-rework, and the PR Boundary Procedure (draft PR opened at apply exit; review-pass/hydrate boundaries push + sync Meta) so the run ends with an OPEN draft PR a later /git-pr finalizes. Not for micro changes: a single-spot edit with no memory/spec impact and no behavior-contract change — make it directly and commit, no fab (when unsure, use fab); a follow-up tweak to a change still in flight is not new work — amend that change."
helpers: [_generation, _review, _srad, _pipeline, _dispatch]
---

# /fab-ff [<change-name>] [--force] [--light|--full]

> Read the `_preamble` skill first (deployed to `.agents/skills/` via `fab sync`). Then follow its instructions before proceeding.

---

## Purpose

Run through hydrate, leaving an open draft PR for a later `/git-pr` to finalize.

---

## Arguments

See `_pipeline.md` § Driver Framing.

---

## Behavior

Follow `_pipeline.md` with `{driver} = fab-ff` and `{terminal} = hydrate`.

---

## Output

Use `_pipeline.md` § Driver Framing with header
`/fab-ff — confidence {score} of 5.0, gate passed.`
