// Package shellquote provides shell-token quoting shared by command composers.
package shellquote

import "strings"

// Single wraps value in POSIX shell single quotes and escapes embedded single
// quotes with the standard close/escape/reopen sequence.
func Single(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// Word quotes value only when the shell would otherwise split or expand it: a
// word made solely of the characters below is returned as-is, anything else
// (including the empty string) goes through Single. The safe set is the one
// command lines commonly leave bare — it has no glob, expansion, brace or
// separator character.
func Word(value string) string {
	// A leading `=` is zsh's EQUALS expansion (`=ls` → the path of ls), so such a
	// word is quoted even though `=` is safe elsewhere in a word.
	if value == "" || value[0] == '=' {
		return Single(value)
	}
	for _, r := range value {
		if !isSafeWordRune(r) {
			return Single(value)
		}
	}
	return value
}

func isSafeWordRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune("_@%+=:,./-", r)
}

// Join renders argv as one shell command line, quoting each element with Word.
func Join(argv []string) string {
	words := make([]string, len(argv))
	for i, a := range argv {
		words[i] = Word(a)
	}
	return strings.Join(words, " ")
}
