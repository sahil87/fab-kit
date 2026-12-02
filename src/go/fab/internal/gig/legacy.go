package gig

import (
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
)

// RetiredConfigKeys are the top-level keys fab no longer reads: gig decides which
// agent plays a role, so fab's agent.*, agent_presets and clis keys (and the
// pre-2.31 spelling of the latter, providers) have no effect. `fab config upgrade`
// deletes them (see internal/configupgrade); until then the only runtime effect of
// having one is the notice below.
var RetiredConfigKeys = []string{"agent", "agent_presets", "clis", "providers"}

// retiredEnvPrefixes mark environment variables of the retired agent layer
// (FAB_AGENT_PRESET, FAB_AGENT_WORKERS, FAB_AGENT_PROFILES_..., FAB_CLIS_...); the
// underscore keeps the unrelated FAB_AGENTS (the `fab sync` target override) out.
var retiredEnvPrefixes = []string{"FAB_AGENT_", "FAB_CLIS", "FAB_PROVIDERS"}

// NoteLegacyConfig prints, once per process, that retired agent keys found in the
// project config at projectPath (empty: none), the machine config the loader reads
// or the environment are ignored. It is a notice, never an error, and it reads
// nothing but the raw config files' top-level key names, so resolution never
// depends on them. A machine config holding only dispatch.* (and the other live
// keys) prints nothing.
func NoteLegacyConfig(w io.Writer, projectPath string) {
	var where []string
	if projectPath != "" && HasRetiredKey(readConfigMap(projectPath)) {
		where = append(where, projectPath)
	}
	if src, err := config.ResolveSystemSource(); err == nil && HasRetiredKey(readConfigMap(src.Path)) {
		if src.Legacy {
			where = append(where, config.LegacySystemConfigDisplay)
		} else {
			where = append(where, config.SystemConfigDisplay)
		}
	}
	if hasRetiredEnv() {
		where = append(where, "the environment")
	}
	if len(where) == 0 {
		return
	}
	noticeOnce(w, "legacy", fmt.Sprintf(
		"fab: agent.*, agent_presets and clis in %s are ignored — gig now chooses agents; use `gig preset` to set them, and `fab config upgrade` (or `/fab-setup migrations`) deletes the keys",
		joinWhere(where)))
}

// readConfigMap reads a config file's top-level keys; an absent or malformed
// file reads as empty (the notice is best-effort, never a failure).
func readConfigMap(path string) map[string]any {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil
	}
	return m
}

// HasRetiredKey reports whether a decoded config layer carries a live retired key.
// An empty value (`agent: {}`, `clis: null`) defines nothing and does not count.
func HasRetiredKey(layer map[string]any) bool {
	for _, key := range RetiredConfigKeys {
		switch v := layer[key].(type) {
		case nil:
		case map[string]any:
			if len(v) > 0 {
				return true
			}
		default:
			return true
		}
	}
	return false
}

func hasRetiredEnv() bool {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		for _, prefix := range retiredEnvPrefixes {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
	}
	return false
}

// joinWhere renders sources as prose: "A", "A and B", "A, B and C".
func joinWhere(where []string) string {
	if len(where) == 1 {
		return where[0]
	}
	return strings.Join(where[:len(where)-1], ", ") + " and " + where[len(where)-1]
}
