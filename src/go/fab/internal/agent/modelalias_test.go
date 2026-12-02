package agent

import "testing"

func TestModelAlias(t *testing.T) {
	for model, want := range map[string]string{
		"claude-opus-5-5":           "opus",
		"claude-sonnet-5-5":         "sonnet",
		"claude-haiku-4-5-20251001": "haiku",
		"claude-fable-5-2":          "fable",
		"opus":                      "opus", // an alias passes through
		"":                          "",     // empty keeps the inherit signal
		"gpt-6-astra":               "gpt-6-astra",
	} {
		if got := ModelAlias(model); got != want {
			t.Errorf("ModelAlias(%q) = %q, want %q", model, got, want)
		}
	}
}

func TestHasNativeModel(t *testing.T) {
	for model, want := range map[string]bool{
		"":                  true, // inherit the session model
		"opus":              true,
		"claude-sonnet-5-5": true,
		"gpt-6-astra":       false,
		"claude-unknown-1":  false,
	} {
		if got := HasNativeModel(model); got != want {
			t.Errorf("HasNativeModel(%q) = %v, want %v", model, got, want)
		}
	}
	for model, want := range map[string]bool{"opus": true, "haiku": true, "claude-opus-5-5": false, "": false} {
		if got := IsModelAlias(model); got != want {
			t.Errorf("IsModelAlias(%q) = %v, want %v", model, got, want)
		}
	}
}
