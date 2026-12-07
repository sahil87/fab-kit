package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestHandOffEnvCarriesExactlyOneRouterPath(t *testing.T) {
	const exe = "/opt/homebrew/Cellar/fab-kit/2.41.0/bin/fab"
	routerPaths := func(env []string) []string {
		var found []string
		for _, kv := range env {
			if strings.HasPrefix(kv, routerExeEnv+"=") {
				found = append(found, kv)
			}
		}
		return found
	}

	t.Run("set", func(t *testing.T) {
		env := handOffEnv([]string{"A=1", "B=2"}, exe)
		if got := routerPaths(env); len(got) != 1 || got[0] != routerExeEnv+"="+exe {
			t.Errorf("router path entries %q, want exactly %s=%s", got, routerExeEnv, exe)
		}
		if len(env) != 3 || env[0] != "A=1" || env[1] != "B=2" {
			t.Errorf("the rest of the environment changed: %q", env)
		}
	})

	// Go's Getenv reads the first match, so a path inherited from another
	// router (or an exported empty one) must be replaced, not appended to.
	for _, inherited := range []string{routerExeEnv + "=", routerExeEnv + "=/usr/local/bin/fab"} {
		t.Run("replaces inherited "+inherited, func(t *testing.T) {
			env := handOffEnv([]string{"A=1", inherited, "B=2"}, exe)
			if got := routerPaths(env); len(got) != 1 || got[0] != routerExeEnv+"="+exe {
				t.Errorf("router path entries %q, want exactly %s=%s", got, routerExeEnv, exe)
			}
		})
	}

	// A router that cannot tell where it is hands over nothing, and does not
	// pass on what another router said either.
	t.Run("unknown path", func(t *testing.T) {
		env := handOffEnv([]string{"A=1", routerExeEnv + "=/usr/local/bin/fab", "B=2"}, "")
		if got := routerPaths(env); len(got) != 0 {
			t.Errorf("router path entries %q with no path to hand over, want none", got)
		}
		if len(env) != 2 {
			t.Errorf("the rest of the environment changed: %q", env)
		}
	})
}

// The built router, started through a symlink the way Homebrew installs it,
// hands its real path to both binaries it execs: the runtime in the cache and
// the fab-kit beside it. Stand-ins for the two print what they were handed.
func TestRouterHandsItsResolvedPathToWhatItExecs(t *testing.T) {
	root := t.TempDir()
	cellarBin := filepath.Join(root, "Cellar", "fab-kit", "2.41.0", "bin")
	linkBin := filepath.Join(root, "bin")
	home := filepath.Join(root, "home")
	// The router's own version is the unstamped "dev", and outside a fab repo
	// that is the runtime it resolves.
	runtimeDir := filepath.Join(home, ".fab-kit", "local-versions", version)
	work := filepath.Join(root, "work")
	for _, dir := range []string{cellarBin, linkBin, runtimeDir, work} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	router := filepath.Join(cellarBin, "fab")
	if out, err := exec.Command("go", "build", "-o", router, ".").CombinedOutput(); err != nil {
		t.Fatalf("building the router: %v\n%s", err, out)
	}
	if err := os.Symlink(router, filepath.Join(linkBin, "fab")); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(router)
	if err != nil {
		t.Fatal(err)
	}

	standIn := "#!/bin/sh\nprintf '%s' \"${" + routerExeEnv + "-unset}\"\n"
	for _, path := range []string{filepath.Join(runtimeDir, "fab-go"), filepath.Join(linkBin, "fab-kit")} {
		if err := os.WriteFile(path, []byte(standIn), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for name, args := range map[string][]string{
		"runtime": {"status", "current-stage"},
		"fab-kit": {"sync"},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(filepath.Join(linkBin, "fab"), args...)
			cmd.Dir = work
			cmd.Env = []string{
				"HOME=" + home,
				"PATH=" + linkBin + string(os.PathListSeparator) + os.Getenv("PATH"),
				// What a fab that started this shell would have left behind.
				routerExeEnv + "=/somewhere/else/fab",
			}
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("fab %v: %v", args, err)
			}
			if got := string(out); got != want {
				t.Errorf("fab %v handed over %s=%q, want the router's resolved path %q", args, routerExeEnv, got, want)
			}
		})
	}
}

// The router and the runtime are separate Go modules, so the variable's name
// is written in both. This reads the runtime's copy.
func TestRuntimeReadsTheVariableTheRouterSets(t *testing.T) {
	path := filepath.Join("..", "..", "..", "fab", "cmd", "fab", "telemetry.go")
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || spec.Names[0].Name != "routerExeEnv" || len(spec.Values) != 1 {
			return true
		}
		lit, ok := spec.Values[0].(*ast.BasicLit)
		if !ok {
			return true
		}
		found = true
		if got, _ := strconv.Unquote(lit.Value); got != routerExeEnv {
			t.Errorf("the runtime reads %q, the router sets %q", got, routerExeEnv)
		}
		return false
	})
	if !found {
		t.Errorf("no routerExeEnv constant in %s", path)
	}
}
