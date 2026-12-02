package configref

import (
	"encoding/json"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
)

// DefaultsMap projects the registry's canonical defaults into ONE YAML-shaped
// map — the materialized bottom tier of the config read model. Each row whose
// Default is non-nil is nested under its dotted key (dispatch.mode → dispatch →
// mode) and the resulting subtrees are merged, so a top-level key carrying
// several default-bearing rows contributes all of them.
//
// It is the projection `fab config show`, `--origin`, and the set/unset notices
// merge beneath the file and environment layers. The LOADER does not consume it:
// internal/config cannot import this package (configref imports config, so the
// reverse would close an import cycle). Built-in values reach consumers through
// the point-of-use seams instead; this map is the read model's view of that same
// tier.
func DefaultsMap() (map[string]any, error) {
	fields, err := Fields()
	if err != nil {
		return nil, err
	}
	return defaultsMapFromFields(fields), nil
}

// defaultsMapFromFields nests each non-nil Default under its dotted key and
// merges the subtrees. Registry defaults are typed structs/maps; normalizing them
// through JSON gives the same map[string]any/[]any/scalar shape the decoded YAML
// layers use, so the merge and the provenance walk treat every tier uniformly.
func defaultsMapFromFields(fields []Field) map[string]any {
	out := make(map[string]any)
	for _, f := range fields {
		if f.Default == nil {
			continue
		}
		nested := normalizeToGeneric(f.Default)
		segs := strings.Split(f.Key, ".")
		for i := len(segs) - 1; i >= 1; i-- {
			nested = map[string]any{segs[i]: nested}
		}
		layer := map[string]any{segs[0]: nested}
		out = config.MergeLayers(out, layer)
	}
	return out
}

// normalizeToGeneric round-trips a typed registry default into the generic shape
// the layer maps use. It marshals via JSON, NOT YAML: the registry default
// structs carry `json:` tags whose names match the real config keys, whereas they
// carry no `yaml:` tags — a YAML marshal would emit lowercased Go field names that
// would not line up with the layer maps' snake_case keys, producing phantom leaves. Config values are strings/lists/maps, so JSON's
// numeric widening is not a concern; a marshal failure degrades to the typed value
// rather than dropping the row.
func normalizeToGeneric(v any) any {
	data, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return v
	}
	return out
}
