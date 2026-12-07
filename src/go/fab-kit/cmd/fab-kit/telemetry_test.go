package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab-kit/internal"
	"github.com/sahil87/shll/src/telemetry"
	"github.com/sahil87/shll/src/telemetry/telemetrytest"
)

// releaseVersion stands in for a release stamp (-X main.version=x.y.z).
const releaseVersion = "2.41.0"

// pingSeen is the part of one received ping these tests assert on.
type pingSeen struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
}

// collector is a local stand-in for the usage collector. telemetrytest.Isolate
// points the sender at it, so no test here can reach the real one.
type collector struct {
	mu      sync.Mutex
	pings   []pingSeen
	arrived chan struct{}
}

// newCollector isolates the sender (temporary HOME, CI and DO_NOT_TRACK
// cleared, notice long since shown, the upload run inside this process) and
// stamps this binary as a release build with a release version.
func newCollector(t *testing.T) *collector {
	t.Helper()
	c := &collector{arrived: make(chan struct{}, 16)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var seen pingSeen
		_ = json.NewDecoder(r.Body).Decode(&seen)
		c.mu.Lock()
		c.pings = append(c.pings, seen)
		c.mu.Unlock()
		c.arrived <- struct{}{}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	telemetrytest.Isolate(t, server.URL)
	stampVersion(t, releaseVersion)
	stampRelease(t, "true")
	return c
}

// stampRelease stands in for the release workflow's
// -X main.telemetryRelease=true, or with "" for a build without it.
func stampRelease(t *testing.T, stamp string) {
	t.Helper()
	orig := telemetryRelease
	telemetryRelease = stamp
	t.Cleanup(func() { telemetryRelease = orig })
}

// recorded reports whether a use of fab-kit has been written to the isolated
// home's state file.
func recorded(t *testing.T) bool {
	t.Helper()
	dir, err := telemetry.StateDir()
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join(dir, telemetryTool+".json"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

func stampVersion(t *testing.T, v string) {
	t.Helper()
	orig := version
	version = v
	t.Cleanup(func() { version = orig })
}

func (c *collector) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.pings)
}

// await blocks until a ping reaches the collector. A command that lasts until
// then keeps the "one was sent" assertions independent of the 300 ms Wait.
func (c *collector) await(t *testing.T) {
	t.Helper()
	select {
	case <-c.arrived:
	case <-time.After(10 * time.Second):
		t.Fatal("no ping reached the collector")
	}
}

// used is a command that runs until its ping has been received.
func (c *collector) used(t *testing.T) func() int {
	return func() int {
		c.await(t)
		return 0
	}
}

func quick() int { return 0 }

// managedRepo makes the working directory a fab-managed repo: a config.yaml
// to find and, unless pin is empty, the fab/.fab-version beside it.
func managedRepo(t *testing.T, pin string) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "fab", "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fab", "project", "config.yaml"), []byte("project:\n  name: t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if pin != "" {
		if err := os.WriteFile(filepath.Join(root, "fab", ".fab-version"), []byte(pin+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
}

// A release build reports once per UTC day, as tool "fab-kit" with this
// binary's own version: the second run that day sends nothing, the next day
// sends again.
func TestRunCountedPingsOncePerDay(t *testing.T) {
	c := newCollector(t)

	runCounted([]string{"doctor"}, c.used(t))
	if got := c.count(); got != 1 {
		t.Fatalf("first run of the day sent %d pings, want 1", got)
	}
	// The collector knows this tool by one name, spelled out here on purpose.
	if got := c.pings[0]; got.Tool != "fab-kit" || got.Version != releaseVersion {
		t.Errorf("ping carried tool %q version %q, want fab-kit %s", got.Tool, got.Version, releaseVersion)
	}

	runCounted([]string{"doctor"}, quick)
	runCounted([]string{"init"}, quick)
	if got := c.count(); got != 1 {
		t.Fatalf("%d pings after three runs on one day, want 1", got)
	}

	telemetrytest.SetNow(t, func() time.Time { return time.Now().Add(24 * time.Hour) })
	runCounted([]string{"upgrade-repo"}, c.used(t))
	if got := c.count(); got != 2 {
		t.Errorf("%d pings after the next day's run, want 2", got)
	}
}

// Only a binary the release workflow built records. `just build` stamps the
// same plain x.y.z version a release carries, so the version alone cannot
// keep a contributor's local build out: without the release stamp runCounted
// never calls into the library.
func TestRunCountedRecordsOnlyFromAReleaseBuild(t *testing.T) {
	for _, stamp := range []string{"", "false", "1"} {
		t.Run("unstamped "+stamp, func(t *testing.T) {
			c := newCollector(t)
			stampRelease(t, stamp)
			managedRepo(t, releaseVersion)
			for _, args := range [][]string{{"doctor"}, {"sync"}} {
				if code := runCounted(args, func() int { return 7 }); code != 7 {
					t.Errorf("runCounted returned %d, want the command's 7", code)
				}
			}
			if ping != nil {
				t.Error("a build without the release stamp started the usage library")
			}
			if recorded(t) {
				t.Error("a build without the release stamp recorded a use")
			}
			if got := c.count(); got != 0 {
				t.Errorf("a build without the release stamp sent %d pings, want 0", got)
			}
		})
	}
	t.Run("stamped", func(t *testing.T) {
		c := newCollector(t)
		runCounted([]string{"doctor"}, c.used(t))
		if !recorded(t) {
			t.Error("a release build recorded no use")
		}
		if got := c.count(); got != 1 {
			t.Errorf("a release build sent %d pings, want 1", got)
		}
	})
	if telemetryRelease != "" {
		t.Errorf("telemetryRelease defaults to %q; only the release workflow may set it", telemetryRelease)
	}
}

// The ping never touches the command: it runs exactly once and its exit code
// comes back unchanged, on the run that pings and on the ones that do not.
func TestRunCountedReturnsTheCommandsExitCode(t *testing.T) {
	newCollector(t)
	for _, want := range []int{0, 1, 3} {
		ran := 0
		got := runCounted([]string{"doctor"}, func() int {
			ran++
			return want
		})
		if got != want || ran != 1 {
			t.Errorf("runCounted returned %d after %d runs, want %d after 1", got, ran, want)
		}
	}
}

func TestRunCountedSendsNothingWhenOff(t *testing.T) {
	t.Run("DO_NOT_TRACK=1", func(t *testing.T) {
		c := newCollector(t)
		t.Setenv("DO_NOT_TRACK", "1")
		runCounted([]string{"doctor"}, quick)
		if got := c.count(); got != 0 {
			t.Errorf("DO_NOT_TRACK=1 still sent %d pings", got)
		}
	})
	t.Run("CI", func(t *testing.T) {
		c := newCollector(t)
		t.Setenv("CI", "true")
		runCounted([]string{"doctor"}, quick)
		if got := c.count(); got != 0 {
			t.Errorf("CI=true still sent %d pings", got)
		}
	})
	for _, dev := range []string{"dev", "", "2.41.0-3-gabc1234", "2.41"} {
		t.Run("development build "+dev, func(t *testing.T) {
			c := newCollector(t)
			stampVersion(t, dev)
			runCounted([]string{"doctor"}, quick)
			if got := c.count(); got != 0 {
				t.Errorf("version %q sent %d pings, want 0", dev, got)
			}
		})
	}
}

// Housekeeping invocations are other programs asking the tool about itself.
func TestRunCountedSkipsHousekeeping(t *testing.T) {
	c := newCollector(t)
	for _, args := range [][]string{
		{"update"},
		{"update", "--skip-brew-update"},
		{"--version"},
		{"-v"},
		{"--help"},
		{"sync", "--help"},
		{"help", "sync"},
		{"completion", "zsh"},
	} {
		runCounted(args, quick)
	}
	if got := c.count(); got != 0 {
		t.Errorf("housekeeping invocations sent %d pings, want 0", got)
	}

	// Through the real command tree: same output, same result, still no ping.
	version := func(out *bytes.Buffer) int {
		root := rootCmd()
		root.SetOut(out)
		root.SetErr(out)
		root.SetArgs([]string{"--version"})
		if err := root.Execute(); err != nil {
			return 1
		}
		return 0
	}
	var plain, wrapped bytes.Buffer
	want := version(&plain)
	got := runCounted([]string{"--version"}, func() int { return version(&wrapped) })
	if got != want || wrapped.String() != plain.String() {
		t.Errorf("fab-kit --version behaves differently under runCounted: exit %d output %q", got, wrapped.String())
	}
	if got := c.count(); got != 0 {
		t.Errorf("--version sent %d pings, want 0", got)
	}
}

// wt runs `fab sync` as the default init of every worktree it creates. Outside
// a fab-managed repo that is a no-op ending in exit 3, and it is not use.
func TestRunCountedSkipsSyncOutsideAManagedRepo(t *testing.T) {
	t.Run("sync outside a managed repo", func(t *testing.T) {
		c := newCollector(t)
		t.Chdir(t.TempDir())
		for _, args := range [][]string{{"sync"}, {"sync", "--shim"}} {
			runCounted(args, quick)
		}
		if got := c.count(); got != 0 {
			t.Errorf("fab sync outside a fab-managed repo sent %d pings, want 0", got)
		}
		if ping != nil {
			t.Error("an uncounted invocation left a ping behind")
		}
	})
	t.Run("sync in a managed repo", func(t *testing.T) {
		c := newCollector(t)
		managedRepo(t, "2.41.0")
		runCounted([]string{"sync"}, c.used(t))
		if got := c.count(); got != 1 {
			t.Errorf("fab sync in a fab-managed repo sent %d pings, want 1", got)
		}
	})
	t.Run("sync in a managed repo with a broken pin", func(t *testing.T) {
		c := newCollector(t)
		managedRepo(t, "")
		runCounted([]string{"sync"}, c.used(t))
		if got := c.count(); got != 1 {
			t.Errorf("fab sync in a repo with no fab/.fab-version sent %d pings, want 1", got)
		}
	})
	for _, command := range []string{"init", "doctor", "migrations-status", "upgrade-repo"} {
		t.Run(command+" outside a managed repo", func(t *testing.T) {
			c := newCollector(t)
			t.Chdir(t.TempDir())
			runCounted([]string{command}, c.used(t))
			if got := c.count(); got != 1 {
				t.Errorf("fab %s sent %d pings, want 1", command, got)
			}
		})
	}
	if got := syncCmd().Name(); got != syncCommand {
		t.Errorf("the sync command is registered as %q, counted looks for %q", got, syncCommand)
	}
}

// One use of fab is one ping at most, whichever fab-kit binary it lands in.
// The router never sends (see cmd/fab), and the fab-go runtime sends under the
// same tool name with its own version, so a day it has reported is a day this
// binary stays quiet.
func TestRunCountedDoesNotRepeatTheRuntimesPing(t *testing.T) {
	c := newCollector(t)
	runtime := telemetry.Start(telemetryTool, "2.40.1", []string{"status"})
	c.await(t)
	runtime.Wait()

	managedRepo(t, "2.40.1")
	runCounted([]string{"sync"}, quick)
	runCounted([]string{"doctor"}, quick)
	if got := c.count(); got != 1 {
		t.Errorf("%d pings after the runtime and the manager ran on one day, want 1", got)
	}
}

// The endings that never return to main still give the ping its moment:
// doctor's own exit code, and the two inside package internal (the
// not-managed exit and versionGuard's re-exec), which go through BeforeExit.
func TestEveryEndingWaitsForThePing(t *testing.T) {
	origExit := exitProcess
	t.Cleanup(func() { exitProcess = origExit })

	t.Run("exit", func(t *testing.T) {
		c := newCollector(t)
		exited := -1
		exitProcess = func(code int) { exited = code }
		runCounted([]string{"doctor"}, func() int {
			exit(4)
			return 0
		})
		if exited != 4 {
			t.Errorf("exit(4) ended the process with %d, want 4", exited)
		}
		if got := c.count(); got != 1 {
			t.Errorf("%d pings by the time the handler exited, want 1", got)
		}
	})
	t.Run("internal.BeforeExit", func(t *testing.T) {
		c := newCollector(t)
		atExit := -1
		runCounted([]string{"migrations-status"}, func() int {
			internal.BeforeExit()
			atExit = c.count()
			return internal.ExitNotManaged
		})
		if atExit != 1 {
			t.Errorf("%d pings by the time package internal ended the process, want 1", atExit)
		}
	})
	t.Run("no ping started", func(t *testing.T) {
		newCollector(t)
		exited := -1
		exitProcess = func(code int) { exited = code }
		t.Chdir(t.TempDir())
		runCounted([]string{"sync"}, func() int {
			internal.BeforeExit()
			exit(internal.ExitNotManaged)
			return 0
		})
		if exited != internal.ExitNotManaged {
			t.Errorf("exit ended the process with %d, want %d", exited, internal.ExitNotManaged)
		}
	})
}
