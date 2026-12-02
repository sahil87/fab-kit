package agent

import "strings"

// modelAliasPrefixes maps a Claude full-ID family prefix to the Claude-Code
// short alias the Agent tool's `model` enum accepts (opus/sonnet/haiku/fable).
// Prefix-matched so dated/versioned variants (claude-haiku-4-5-20251001) resolve
// to their family alias.
var modelAliasPrefixes = []struct{ prefix, alias string }{
	{"claude-opus-", "opus"},
	{"claude-sonnet-", "sonnet"},
	{"claude-haiku-", "haiku"},
	{"claude-fable-", "fable"},
}

// ModelAlias maps a full Claude model ID to its Claude-Code short alias (the
// Agent tool's `model` enum: opus/sonnet/haiku/fable). Returns the input VERBATIM
// when no mapping applies — an empty string (preserving the "inherit the session
// model" signal) or an unrecognized/non-Claude ID. This keeps the alias adapter
// from becoming a Claude-only validator (CLI neutrality): a role pointed at
// another CLI's model still gets its string through unchanged. Matched by
// family prefix so claude-haiku-4-5-20251001 → haiku.
func ModelAlias(model string) string {
	for _, m := range modelAliasPrefixes {
		if strings.HasPrefix(model, m.prefix) {
			return m.alias
		}
	}
	return model
}

// IsModelAlias reports whether model already IS one of the Agent tool's `model`
// aliases (opus/sonnet/haiku/fable) — the form gig's built-in Claude fills ship in.
// ModelAlias passes such a value through verbatim, so callers that need "does this
// model have a native alias" check ModelAlias's result with IsModelAlias rather
// than comparing it to the input.
func IsModelAlias(model string) bool {
	for _, m := range modelAliasPrefixes {
		if model == m.alias {
			return true
		}
	}
	return false
}

// HasNativeModel reports whether the native Agent-tool rung can carry model:
// either it is empty (inherit the session model) or ModelAlias maps it to a
// supported alias.
func HasNativeModel(model string) bool {
	return model == "" || IsModelAlias(ModelAlias(model))
}
