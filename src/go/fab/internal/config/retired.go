package config

// RetiredConfigKeys are the live top-level config keys fab no longer has: gig
// decides which agent CLI, model and effort play a role, so `agent` (every agent.*
// child is retired with it), `agent_presets`, `clis` and `providers` (the pre-2.31
// spelling of `clis`) have no effect. This is the ONE list: the runtime legacy-key
// notice (internal/gig) reads it, and `fab config upgrade` (internal/configupgrade)
// deletes exactly these keys, so the two cannot disagree. Order is report order.
var RetiredConfigKeys = []string{"agent", "agent_presets", "clis", "providers"}
