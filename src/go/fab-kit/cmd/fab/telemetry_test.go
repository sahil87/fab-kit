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

// telemetryModule is the toolkit's shared usage library, which the fab-kit
// manager and the fab-go runtime import.
const telemetryModule = "github.com/sahil87/shll/src/telemetry"

// The router never records usage. It hands every command off with a
// process-replacing exec (syscall.Exec in execFabKit and execFabGo), and the
// binary that runs the command records it, under its own version. A router
// that recorded too would add a second version for the same use. Its only
// part is to hand its own path over (routerExeEnv), so the runtime can say how
// fab-kit was installed. This guard keeps the library out of the router's
// build altogether.
//
// Package internal is checked too: the router links it, so a library imported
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
					t.Errorf("%s imports %s: the router must not carry the usage library", path, imported)
				}
			}
		}
		if checked == 0 {
			t.Errorf("no Go source found in %s", dir)
		}
	}
}
