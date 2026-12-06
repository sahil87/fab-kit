# Operator

The operator is owned by HexoKit. Use `hexokit operator` to launch it, `hexokit skill
operator` to read its agent-facing skill, and `hexokit operator autopilot` for merge
automation.

Fab no longer resolves or launches agents: which agent plays the operator (the `session` role)
is gig's answer (`gig who session`, `gig start`), which HexoKit uses when launching the coordinator. Fab ships no
`/fab-operator` skill at project or user level.

`fab sync` removes stale user-level copies that carry fab's generated-by marker
while preserving foreign files and symlinks. Fab's former operator state file is
left on disk for `hexokit operator adopt` to read.
