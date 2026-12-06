package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// telemetryModule is the shared usage sender the fab-kit manager and the
// fab-go runtime import.
const telemetryModule = "github.com/sahil87/shll/src/telemetry"

// The router never reports usage. It hands every command off with a
// process-replacing exec (syscall.Exec in execFabKit and execFabGo), so a ping
// started here would die with the process image before it was sent, and one
// awaited here would hold up every command and then be repeated by the binary
// that actually runs it. The manager and the runtime report instead; this
// guard keeps the sender out of the router's build altogether, which is what
// makes "one use of fab, at most one ping" true for the router/runtime pair.
//
// Package internal is checked too: the router links it, so a sender imported
// there would ride along into this binary.
func TestRouterDoesNotLinkTheUsageSender(t *testing.T) {
	for _, dir := range []string{".", filepath.Join("..", "..", "internal")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			checked++
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				if imported == telemetryModule || strings.HasPrefix(imported, telemetryModule+"/") {
					t.Errorf("%s imports %s: the router must not carry the usage sender", path, imported)
				}
			}
		}
		if checked == 0 {
			t.Errorf("no Go source found in %s", dir)
		}
	}
}
