package shellquote

import "testing"

func TestSingle(t *testing.T) {
	tests := map[string]string{
		"":                 "''",
		"plain":            "'plain'",
		"co'dex; $(touch)": "'co'\\''dex; $(touch)'",
	}
	for input, want := range tests {
		if got := Single(input); got != want {
			t.Errorf("Single(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestWord(t *testing.T) {
	tests := map[string]string{
		"":              "''",
		"plain":         "plain",
		"--flag=value":  "--flag=value",
		"a/b.c-d_e:f,g": "a/b.c-d_e:f,g",
		"two words":     "'two words'",
		"$HOME":         "'$HOME'",
		"it's":          "'it'\\''s'",
		"a;b":           "'a;b'",
		"{model}":       "'{model}'",
		"=ls":           "'=ls'", // zsh EQUALS expansion
		"a=b":           "a=b",
		"--flag=":       "--flag=",
	}
	for input, want := range tests {
		if got := Word(input); got != want {
			t.Errorf("Word(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestJoin(t *testing.T) {
	if got, want := Join([]string{"tool", "--name", "has space", "$X"}), `tool --name 'has space' '$X'`; got != want {
		t.Errorf("Join = %q, want %q", got, want)
	}
	if got := Join(nil); got != "" {
		t.Errorf("Join(nil) = %q, want empty", got)
	}
}
