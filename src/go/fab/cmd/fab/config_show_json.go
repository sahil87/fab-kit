package main

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// The JSON forms of `fab config show` are a pure format switch over the text
// forms: the same provenance walk produces the rows (originLine), and these
// renderers encode them. Every document is one JSON value plus a newline, indented
// like `fab config explain --json`.

// originRowJSON is the stable row schema of `show --origin --json` (both forms).
type originRowJSON struct {
	Key          string `json:"key"`
	Value        any    `json:"value"`
	Origin       string `json:"origin"`
	OriginDetail string `json:"origin_detail"`
	Status       string `json:"status"`
}

// encodeConfigJSON marshals v as one indented document with a trailing newline, matching
// configref's reference JSON (no HTML escaping).
func encodeConfigJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("encoding config JSON: %w", err)
	}
	return buf.String(), nil
}

// jsonSafe rewrites decoded-YAML maps (map[any]any) into map[string]any all the
// way down so encoding/json can marshal them. Scalars and lists pass through.
func jsonSafe(v any) any {
	if m, ok := asGenericMap(v); ok {
		out := make(map[string]any, len(m))
		for k, val := range m {
			out[k] = jsonSafe(val)
		}
		return out
	}
	if list, ok := v.([]any); ok {
		out := make([]any, len(list))
		for i, item := range list {
			out[i] = jsonSafe(item)
		}
		return out
	}
	return v
}

// renderOriginJSON encodes provenance rows as the JSON array. An undefined-key
// sentinel row (kind "") is not a row: it encodes as `[]`.
func renderOriginJSON(lines []originLine) (string, error) {
	rows := make([]originRowJSON, 0, len(lines))
	for _, line := range lines {
		if line.kind == "" {
			continue
		}
		rows = append(rows, originRowJSON{
			Key:          line.key,
			Value:        jsonSafe(line.value),
			Origin:       line.kind,
			OriginDetail: line.detail,
			Status:       line.status,
		})
	}
	return encodeConfigJSON(rows)
}
