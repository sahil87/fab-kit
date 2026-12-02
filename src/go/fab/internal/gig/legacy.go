package gig

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// legacyConfigKeys are the top-level keys fab no longer reads for agent choice:
// gig decides now. They stay parseable by `fab config` until the keys are
// removed, so the only runtime effect of having them is the notice below.
var legacyConfigKeys = []string{"agent", "agent_presets", "clis"}

// legacyEnvPrefixes mark environment variables of the retired agent layer
// (FAB_AGENT_PRESET, FAB_AGENT_WORKERS, FAB_AGENT_PROFILES_..., FAB_CLIS_...); the
// underscore keeps the unrelated FAB_AGENTS (the `fab sync` target override) out.
var legacyEnvPrefixes = []string{"FAB_AGENT_", "FAB_CLIS", "FAB_PROVIDERS"}

const legacySystemConfig = "~/.fab-kit/config.yaml"

// NoteLegacyConfig prints, once per process, that agent.*, agent_presets and
// clis found in the project config at projectPath (empty: none), the system
// config or the environment are ignored. It is a notice, never an error, and it
// reads nothing but the raw config files' top-level key names, so resolution never
// depends on them.
func NoteLegacyConfig(w io.Writer, projectPath string) {
	var where []string
	if projectPath != "" && hasLegacyKey(readConfigMap(projectPath)) {
		where = append(where, projectPath)
	}
	if home, err := os.UserHomeDir(); err == nil && hasLegacyKey(readConfigMap(filepath.Join(home, ".fab-kit", "config.yaml"))) {
		where = append(where, legacySystemConfig)
	}
	if hasLegacyEnv() {
		where = append(where, "the environment")
	}
	if len(where) == 0 {
		return
	}
	noticeOnce(w, "legacy", fmt.Sprintf(
		"fab: agent.*, agent_presets and clis in %s are ignored — gig now chooses agents; use `gig preset` to set them",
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

func hasLegacyKey(layer map[string]any) bool {
	for _, key := range legacyConfigKeys {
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

func hasLegacyEnv() bool {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		for _, prefix := range legacyEnvPrefixes {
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
