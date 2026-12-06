package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestRemovedPaneCommandsExitTwoWithRKPointer(t *testing.T) {
	for _, tt := range []struct {
		verb, pointer string
	}{
		{"ready", "hexokit mux await --ready <pane>"},
		{"deliver", `hexokit mux send <pane> "<message>"`},
		{"capture", "hexokit mux capture <pane>"},
		{"kill", "hexokit mux kill <pane>"},
		{"process", "hexokit mux process <pane>"},
	} {
		t.Run(tt.verb, func(t *testing.T) {
			for _, extra := range [][]string{nil, {"%5", "--raw", "-l", "20"}, {"--help", "--unknown"}} {
				out, stderr, code := runFabCLI(t, append([]string{"pane", tt.verb}, extra...)...)
				if code != 2 || out != "" || !strings.Contains(stderr, "was removed") || !strings.Contains(stderr, tt.pointer) {
					t.Errorf("pane %s %v = %q, %q, %d, want a usage error pointing to %q", tt.verb, extra, out, stderr, code, tt.pointer)
				}
			}
		})
	}
}

func TestRemovedPaneCommandsAreHidden(t *testing.T) {
	help, stderr, code := runFabCLI(t, "pane", "--help")
	if code != 0 {
		t.Fatalf("pane --help exited %d: %s", code, stderr)
	}
	listed := regexp.MustCompile(`(?m)^  (map|open|ready|deliver|capture|kill|process)\s`)
	var names []string
	for _, m := range listed.FindAllStringSubmatch(help, -1) {
		names = append(names, m[1])
	}
	want := []string{"map", "open"}
	if !slices.Equal(names, want) {
		t.Errorf("pane --help lists %v, want %v", names, want)
	}

	dump, stderr, code := runFabCLI(t, "help-dump")
	if code != 0 {
		t.Fatalf("help-dump exited %d: %s", code, stderr)
	}
	var doc HelpDoc
	if err := json.Unmarshal([]byte(dump), &doc); err != nil {
		t.Fatal(err)
	}
	for _, node := range doc.Root.Commands {
		if node.Name == "pane" {
			names = names[:0]
			for _, child := range node.Commands {
				names = append(names, child.Name)
			}
			if !slices.Equal(names, want) {
				t.Errorf("pane help dump lists %v, want %v", names, want)
			}
			return
		}
	}
	t.Error("pane is missing from help-dump")
}
