package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sahil87/shll/src/telemetry"
	"github.com/sahil87/shll/src/telemetry/telemetrytest"
)

// releaseVersion stands in for a release stamp (-X main.version=x.y.z).
const releaseVersion = "2.40.1"

// pingSeen is the part of one received ping these tests assert on.
type pingSeen struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Channel string `json:"channel"`
}

// collector is a local stand-in for the usage collector. telemetrytest.Isolate
// points the sender at it, so no test here can reach the real one.
type collector struct {
	mu      sync.Mutex
	pings   []pingSeen
	arrived chan struct{}
	release chan struct{} // closed: answer at once; open: hold each request
}

// newCollector isolates the sender (temporary HOME, CI and DO_NOT_TRACK
// cleared, notice long since shown, the upload run inside this process) and
// stamps this binary as a release build with a release version.
func newCollector(t *testing.T) *collector {
	t.Helper()
	c := &collector{arrived: make(chan struct{}, 16), release: make(chan struct{})}
	close(c.release)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var seen pingSeen
		_ = json.NewDecoder(r.Body).Decode(&seen)
		c.mu.Lock()
		c.pings = append(c.pings, seen)
		release := c.release
		c.mu.Unlock()
		c.arrived <- struct{}{}
		<-release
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
func stampRelease(t testing.TB, stamp string) {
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

// hold makes the collector sit on every request until the returned func runs.
func (c *collector) hold() (release func()) {
	gate := make(chan struct{})
	c.mu.Lock()
	c.release = gate
	c.mu.Unlock()
	return sync.OnceFunc(func() { close(gate) })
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

// A release build reports once per UTC day, as tool "fab-kit" with this
// binary's own version: the second run that day sends nothing, the next day
// sends again.
func TestRunCountedPingsOncePerDay(t *testing.T) {
	c := newCollector(t)
	args := []string{"status", "current-stage"}

	runCounted(args, c.used(t))
	if got := c.count(); got != 1 {
		t.Fatalf("first run of the day sent %d pings, want 1", got)
	}
	// The collector knows this tool by one name, spelled out here on purpose.
	if got := c.pings[0]; got.Tool != "fab-kit" || got.Version != releaseVersion {
		t.Errorf("ping carried tool %q version %q, want fab-kit %s", got.Tool, got.Version, releaseVersion)
	}

	runCounted(args, quick)
	runCounted([]string{"preflight"}, quick)
	if got := c.count(); got != 1 {
		t.Fatalf("%d pings after three runs on one day, want 1", got)
	}

	telemetrytest.SetNow(t, func() time.Time { return time.Now().Add(24 * time.Hour) })
	runCounted(args, c.used(t))
	if got := c.count(); got != 2 {
		t.Errorf("%d pings after the next day's run, want 2", got)
	}
}

// Only a binary the release workflow built records. `just build` and `just
// install` stamp the same plain x.y.z version a release carries, so the
// version alone cannot keep a contributor's local build out: without the
// release stamp runCounted never calls into the library.
func TestRunCountedRecordsOnlyFromAReleaseBuild(t *testing.T) {
	for _, stamp := range []string{"", "false", "1"} {
		t.Run("unstamped "+stamp, func(t *testing.T) {
			c := newCollector(t)
			stampRelease(t, stamp)
			if code := runCounted([]string{"status", "current-stage"}, func() int { return 7 }); code != 7 {
				t.Errorf("runCounted returned %d, want the command's 7", code)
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
		runCounted([]string{"status", "current-stage"}, c.used(t))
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

// The runtime lives in the ~/.fab-kit cache, so its own path never looks like
// a Homebrew install. The router that started it hands over its own path, and
// the install channel is read from that. Without it (an older router, or the
// runtime run directly) the channel is this binary's own.
func TestRunCountedReadsTheChannelFromTheRoutersPath(t *testing.T) {
	t.Run("router installed by Homebrew", func(t *testing.T) {
		c := newCollector(t)
		t.Setenv(routerExeEnv, "/opt/homebrew/Cellar/fab-kit/"+releaseVersion+"/bin/fab")
		runCounted([]string{"status"}, c.used(t))
		if got := c.count(); got != 1 {
			t.Fatalf("%d pings, want 1", got)
		}
		if got := c.pings[0].Channel; got != "brew" {
			t.Errorf("channel %q with a Homebrew router's path handed over, want brew", got)
		}
	})
	t.Run("router installed some other way", func(t *testing.T) {
		c := newCollector(t)
		t.Setenv(routerExeEnv, "/usr/local/bin/fab")
		runCounted([]string{"status"}, c.used(t))
		if got := c.count(); got != 1 {
			t.Fatalf("%d pings, want 1", got)
		}
		if got := c.pings[0].Channel; got != "other" {
			t.Errorf("channel %q with a non-Homebrew router's path handed over, want other", got)
		}
	})
	for name, value := range map[string]*string{"no router path": nil, "empty router path": new(string)} {
		t.Run(name, func(t *testing.T) {
			c := newCollector(t)
			if value == nil {
				unsetenv(t, routerExeEnv)
			} else {
				t.Setenv(routerExeEnv, *value)
			}
			runCounted([]string{"status"}, c.used(t))
			if got := c.count(); got != 1 {
				t.Fatalf("%d pings, want 1", got)
			}
			// Falls back to telemetry.Start, which reads this test binary's
			// own path.
			if got, want := c.pings[0].Channel, telemetry.Channel(""); got != want {
				t.Errorf("channel %q without a router path, want this binary's own %q", got, want)
			}
		})
	}
}

// unsetenv removes key for the rest of the test and restores it afterwards.
func unsetenv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "") // registers the restore
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

// The usage library records to a file and leaves the upload to shll, so this
// binary links no HTTP client and no TLS stack for it. Both together are about
// 5 MB that every project's cached runtime would carry; nothing else in the
// runtime needs them.
func TestRuntimeLinksNoNetworkStack(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	deps := strings.Fields(string(out))
	if len(deps) < 10 {
		t.Fatalf("go list -deps printed %d packages", len(deps))
	}
	for _, dep := range deps {
		if dep == "net/http" || dep == "crypto/tls" {
			t.Errorf("fab-go links %s (run `go list -deps ./cmd/fab` and `go mod why` to find the importer)", dep)
		}
	}
}

// The ping never touches the command: it runs exactly once and its exit code
// comes back unchanged, on the run that pings and on the ones that do not.
func TestRunCountedReturnsTheCommandsExitCode(t *testing.T) {
	newCollector(t)
	for _, want := range []int{0, 1, 2, 3} {
		ran := 0
		got := runCounted([]string{"resolve"}, func() int {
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
		runCounted([]string{"status"}, quick)
		if got := c.count(); got != 0 {
			t.Errorf("DO_NOT_TRACK=1 still sent %d pings", got)
		}
	})
	t.Run("CI", func(t *testing.T) {
		c := newCollector(t)
		t.Setenv("CI", "true")
		runCounted([]string{"status"}, quick)
		if got := c.count(); got != 0 {
			t.Errorf("CI=true still sent %d pings", got)
		}
	})
	for _, dev := range []string{"dev", "", "2.40.1-3-gabc1234", "2.40"} {
		t.Run("development build "+dev, func(t *testing.T) {
			c := newCollector(t)
			stampVersion(t, dev)
			runCounted([]string{"status"}, quick)
			if got := c.count(); got != 0 {
				t.Errorf("version %q sent %d pings, want 0", dev, got)
			}
		})
	}
}

// Housekeeping invocations are other programs asking the tool about itself.
// They go through the real command tree here, so the test also shows the
// output and exit code are the command's own.
func TestRunCountedSkipsHousekeeping(t *testing.T) {
	c := newCollector(t)
	for _, args := range [][]string{
		{"--version"},
		{"--help"},
		{"status", "--help"},
		{"help", "status"},
		{"help-dump"},
		{"shell-init", "zsh"},
		{"completion", "zsh"},
		{"__complete", "sta"},
		// Agents read the kit's usage page with `fab skill`; that is the
		// tool describing itself, like help.
		{"skill"},
		{"skill", "topics"},
		{"-v"},
	} {
		var plainOut, plainErr, countedOut, countedErr bytes.Buffer
		want := run(args, &plainOut, &plainErr)
		got := runCounted(args, func() int { return run(args, &countedOut, &countedErr) })
		if got != want || countedOut.String() != plainOut.String() || countedErr.String() != plainErr.String() {
			t.Errorf("fab %v behaves differently under runCounted (exit %d, want %d)", args, got, want)
		}
	}
	if got := c.count(); got != 0 {
		t.Errorf("housekeeping invocations sent %d pings, want 0", got)
	}

	// The same tree does count a real command, with its behavior unchanged.
	args := []string{"resolve", "definitely-not-a-real-change-xyz"}
	var plainOut, plainErr, countedOut, countedErr bytes.Buffer
	want := run(args, &plainOut, &plainErr)
	got := runCounted(args, func() int {
		code := run(args, &countedOut, &countedErr)
		c.await(t)
		return code
	})
	if got != want || countedOut.String() != plainOut.String() || countedErr.String() != plainErr.String() {
		t.Errorf("fab %v behaves differently under runCounted (exit %d, want %d)", args, got, want)
	}
	if got := c.count(); got != 1 {
		t.Errorf("a counted command sent %d pings, want 1", got)
	}
}

// One use of fab is one ping at most, whichever fab-kit binary it lands in.
// The router never sends (it execs away; see cmd/fab in the fab-kit module),
// and the manager sends under the same tool name with its own version, so its
// ping — finished or still in flight — holds this runtime's back.
func TestRunCountedDoesNotRepeatTheManagersPing(t *testing.T) {
	const managerVersion = "2.41.0"

	t.Run("manager already reported today", func(t *testing.T) {
		c := newCollector(t)
		manager := telemetry.Start(telemetryTool, managerVersion, []string{"sync"})
		c.await(t)
		manager.Wait()
		runCounted([]string{"status"}, quick)
		if got := c.count(); got != 1 {
			t.Errorf("%d pings after the manager and the runtime ran on one day, want 1", got)
		}
	})

	// `fab init` and `fab upgrade-repo` run this binary as a child while the
	// manager's own ping may still be on the wire.
	t.Run("manager's ping still in flight", func(t *testing.T) {
		c := newCollector(t)
		release := c.hold()
		defer release()
		manager := telemetry.Start(telemetryTool, managerVersion, []string{"init"})
		c.await(t)

		runCounted([]string{"config", "upgrade"}, quick)
		if got := c.count(); got != 1 {
			t.Errorf("%d requests while the manager's ping was in flight, want 1", got)
		}
		release()
		manager.Wait()
	})
}

// A handler returning an explicit non-zero exit code still gives the ping its
// moment before runCounted returns to main.
func TestExitWaitsForThePing(t *testing.T) {
	c := newCollector(t)

	code := runCounted([]string{"docs-index", "--check"}, func() int {
		return 2
	})
	if code != 2 {
		t.Errorf("runCounted returned %d, want 2", code)
	}
	if got := c.count(); got != 1 {
		t.Errorf("%d pings by the time runCounted returned, want 1", got)
	}

	// Non-zero exit codes from run() (e.g., usage error exit 2) also return
	// cleanly through runCounted with Wait completed.
	code = runCounted([]string{"score", "--nope"}, func() int {
		return run([]string{"score", "--nope"}, &bytes.Buffer{}, &bytes.Buffer{})
	})
	if code != 2 {
		t.Errorf("runCounted(score --nope) = %d, want 2", code)
	}
}

// The hot path: fab runs many times a minute, and on a day already reported
// the library reads two small files, writes nothing and starts nothing.
func BenchmarkRunCountedAlreadySentToday(b *testing.B) {
	arrived := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		arrived <- struct{}{}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	telemetrytest.Isolate(b, server.URL)
	orig := version
	version = releaseVersion
	defer func() { version = orig }()
	stampRelease(b, "true")

	args := []string{"status", "current-stage"}
	runCounted(args, func() int {
		<-arrived
		return 0
	})

	b.ResetTimer()
	for b.Loop() {
		runCounted(args, quick)
	}
}
