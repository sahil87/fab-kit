package configref

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/configscope"
	"github.com/sahil87/fab-kit/src/go/fab/internal/configvalue"
)

// TestFieldKeysMatchConfigscopeDottedKeys is the cycle-free registry parity
// lint. internal/config cannot import this package (configref imports config),
// so its generic environment walk consumes configscope.DottedKeys instead. This
// guard makes the leaf enumeration equivalent to the canonical registry rather
// than allowing a copied list to drift.
func TestFieldKeysMatchConfigscopeDottedKeys(t *testing.T) {
	want, err := FieldKeys()
	if err != nil {
		t.Fatalf("FieldKeys: %v", err)
	}
	got := configscope.DottedKeys()
	if !slices.Equal(got, want) {
		t.Fatalf("configscope dotted keys do not match configref registry:\n configscope: %v\n configref:   %v", got, want)
	}
}

func TestResolveKey(t *testing.T) {
	tests := []struct {
		key       string
		wantOK    bool
		wantField string
		wantOwner string
		wantKind  configvalue.Kind
		wantErr   bool
	}{
		{key: "stage_hooks.apply.pre", wantOK: true, wantField: "stage_hooks", wantOwner: "stage_hooks", wantKind: configvalue.KindString},
		{key: "source_paths", wantOK: true, wantField: "source_paths", wantOwner: "source_paths", wantKind: configvalue.KindSequence},
		{key: "dispatch.column_width", wantOK: true, wantField: "dispatch.column_width", wantOwner: "dispatch.mode", wantKind: configvalue.KindInt},
		{key: "dispatch.min_cols", wantOK: true, wantField: "dispatch.min_cols", wantOwner: "dispatch.mode", wantKind: configvalue.KindInt},
		{key: "dispatch.min_rows", wantOK: true, wantField: "dispatch.min_rows", wantOwner: "dispatch.mode", wantKind: configvalue.KindInt},
		{key: "project", wantOK: true, wantField: "project.name", wantOwner: "project.name", wantKind: configvalue.KindMapping},
		{key: "stage_hooks.apply", wantOK: true, wantField: "stage_hooks", wantOwner: "stage_hooks", wantKind: configvalue.KindMapping},
		{key: "dispatch.colum_width"},
		{key: "stage_hooks.unknown.pre"},
		// The retired agent rows are unknown keys now: gig owns agent choice.
		{key: "agent"},
		{key: "agent.session"},
		{key: "agent.workers"},
		{key: "agent.preset"},
		{key: "agent.profiles"},
		{key: "agent.profiles.review.model"},
		{key: "agent_presets"},
		{key: "agent_presets.mine.workers"},
		{key: "clis"},
		{key: "clis.codex"},
		{key: "clis.codex.headless_command"},
		{key: "clis.codex.profiles.review.effort"},
		{key: "providers"},
		{key: `"dispatch".mode`},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			got, ok, err := ResolveKey(tt.key)
			if tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), "dotted config-key grammar") {
					t.Fatalf("ResolveKey(%q) error = %v, want dotted-key-grammar refusal", tt.key, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveKey: %v", err)
			}
			if ok != tt.wantOK {
				t.Fatalf("ResolveKey(%q) ok = %v, want %v", tt.key, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if got.Field.Key != tt.wantField || got.Owner.Key != tt.wantOwner || got.Kind != tt.wantKind {
				t.Fatalf("ResolveKey(%q) = field %q owner %q kind %q; want %q %q %q", tt.key, got.Field.Key, got.Owner.Key, got.Kind, tt.wantField, tt.wantOwner, tt.wantKind)
			}
		})
	}
}

func TestRetiredKeysDoNotRender(t *testing.T) {
	for _, key := range []string{"agent.workers", "agent_presets", "clis.codex.interactive_command", "providers"} {
		if _, err := RenderKey(key); err == nil {
			t.Errorf("RenderKey(%q) succeeded; a retired key must be unknown", key)
		}
		if _, err := RenderJSONKey(key); err == nil {
			t.Errorf("RenderJSONKey(%q) succeeded; a retired key must be unknown", key)
		}
	}
	text, err := Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, retired := range []string{"agent.session", "agent.workers", "agent_presets", "clis:", "FAB_AGENT"} {
		if strings.Contains(text, retired) {
			t.Errorf("the reference still documents retired %q", retired)
		}
	}
}

func TestRenderedRegistryGuidanceUsesExplain(t *testing.T) {
	text, err := Render()
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(text, "fab config reference") {
		t.Fatalf("current registry guidance advertises the invisible alias:\n%s", text)
	}
	for _, want := range []string{"fab config explain"} {
		if !strings.Contains(text, want) {
			t.Errorf("registry guidance is missing %q", want)
		}
	}
}

func TestKeyedRenderUsesOwningSegment(t *testing.T) {
	dispatchText, err := RenderKey("dispatch.min_rows")
	if err != nil {
		t.Fatalf("RenderKey: %v", err)
	}
	if !strings.Contains(dispatchText, "dispatch:") || !strings.Contains(dispatchText, "column_width:") {
		t.Fatalf("dispatch descendant did not resolve to the owning dispatch segment:\n%s", dispatchText)
	}

	jsonText, err := RenderJSONKey("dispatch.column_width")
	if err != nil {
		t.Fatalf("RenderJSONKey: %v", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(jsonText), &rows); err != nil {
		t.Fatalf("keyed JSON is invalid: %v", err)
	}
	var keys []string
	for _, row := range rows {
		keys = append(keys, row["key"].(string))
	}
	want := []string{"dispatch.mode", "dispatch.column_width", "dispatch.min_cols", "dispatch.min_rows", "dispatch.reap_done"}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("keyed JSON keys = %v, want %v", keys, want)
	}
}

func TestRegistryRowsDeclareValueKinds(t *testing.T) {
	fields, err := Fields()
	if err != nil {
		t.Fatalf("Fields: %v", err)
	}
	for _, field := range fields {
		if !configvalue.Valid(field.Kind) {
			t.Errorf("field %q has invalid kind %q", field.Key, field.Kind)
		}
	}
}

// TestShortSegmentsCarryScopeAnnotationsAndRealExplainKeys is the 260809-wll4
// R6/R7 registry contract for the file-bound short form: every ShortSegment
// carries its row's [project|system|both] scope tag, exactly one
// `fab config explain <key>` pointer whose key is a REAL registry key (a pointer
// at an unresolvable key would strand the reader), and — for preference-class
// (scope both) rows — the `fab config set --system` machine-wide pointer. The
// lint pins tag/pointer presence at construction; this guard pins the pointer
// TARGETS (ResolveKey calls Fields, so the lint itself cannot).
func TestShortSegmentsCarryScopeAnnotationsAndRealExplainKeys(t *testing.T) {
	fields, err := Fields()
	if err != nil {
		t.Fatalf("Fields: %v", err)
	}
	explainRe := regexp.MustCompile(`fab config explain (\S+)`)
	short := 0
	for _, f := range fields {
		if f.ShortSegment == "" {
			continue
		}
		short++
		if tag := "[" + string(f.Scope) + "]"; !strings.Contains(f.ShortSegment, tag) {
			t.Errorf("field %q ShortSegment is missing its scope tag %q", f.Key, tag)
		}
		matches := explainRe.FindAllStringSubmatch(f.ShortSegment, -1)
		if len(matches) != 1 {
			t.Errorf("field %q ShortSegment carries %d explain pointers, want exactly 1", f.Key, len(matches))
		}
		for _, m := range matches {
			if _, ok, err := ResolveKey(m[1]); err != nil || !ok {
				t.Errorf("field %q ShortSegment points at %q, which does not resolve to a registry key (ok=%v err=%v)", f.Key, m[1], ok, err)
			}
		}
		if f.Scope == configscope.ScopeBoth && !strings.Contains(f.ShortSegment, "fab config set --system ") {
			t.Errorf("field %q is scope both — its ShortSegment must point at `fab config set --system <key> <value>`", f.Key)
		}
	}
	if short == 0 {
		t.Fatal("no ShortSegments — the file-bound renderers would render nothing")
	}
}

// TestDocsIndexRootsRowDocumentsExclude pins the registry row for the manual
// block rename + exclude field: the description must document exclude and the
// manual block (never the retired "curated" block wording), and the segment
// must carry a commented exclude example.
func TestDocsIndexRootsRowDocumentsExclude(t *testing.T) {
	fields, err := FieldsForKey("docs_index.roots")
	if err != nil || len(fields) != 1 {
		t.Fatalf("FieldsForKey: %v (%d rows)", err, len(fields))
	}
	row := fields[0]
	if !strings.Contains(row.Description, "exclude") || !strings.Contains(row.Description, "manual block") {
		t.Errorf("description must document exclude and the manual block: %s", row.Description)
	}
	if strings.Contains(row.Description, "curated") {
		t.Errorf("description must drop the curated block wording: %s", row.Description)
	}
	if !strings.Contains(row.Segment, "#     #   exclude:") {
		t.Errorf("segment must carry a commented exclude example:\n%s", row.Segment)
	}
}
