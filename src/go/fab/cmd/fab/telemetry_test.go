package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
// cleared, notice long since shown) and stamps this binary as a release.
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
	return c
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

// A handler that ends the process itself still gives the ping its moment.
func TestExitWaitsForThePing(t *testing.T) {
	c := newCollector(t)
	exited := -1
	orig := exitProcess
	exitProcess = func(code int) { exited = code }
	t.Cleanup(func() { exitProcess = orig })

	code := runCounted([]string{"docs-index", "--check"}, func() int {
		exit(2)
		return 0
	})
	if exited != 2 || code != 0 {
		t.Errorf("exit(2) ended the process with %d, want 2", exited)
	}
	if got := c.count(); got != 1 {
		t.Errorf("%d pings by the time the handler exited, want 1", got)
	}

	// With no ping started (run called directly) exit is plain os.Exit.
	ping = nil
	exit(3)
	if exited != 3 {
		t.Errorf("exit(3) without a ping ended the process with %d, want 3", exited)
	}
}

// The hot path: fab runs many times a minute, and on a day already reported
// the sender reads two small files and starts nothing.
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
