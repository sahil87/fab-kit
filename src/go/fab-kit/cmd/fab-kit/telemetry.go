package main

import (
	"os"

	"github.com/sahil87/fab-kit/src/go/fab-kit/internal"
	"github.com/sahil87/shll/src/telemetry"
)

// telemetryTool is the one name the usage collector knows this tool by. Every
// fab-kit binary that reports — this manager and the fab-go runtime — records
// under it, so they share one state file and a machine reports once a day
// whichever binary a command lands in.
const telemetryTool = "fab-kit"

// telemetryRelease is "true" only in binaries the release workflow builds
// (-X main.telemetryRelease=true in .github/workflows/release.yml). Usage is
// recorded only with it. `just build`, `just install` and the demo rig stamp
// the plain x.y.z from src/kit/VERSION, which the shared library cannot tell
// from a release, so without this a contributor's local build would count.
var telemetryRelease string

// syncCommand is the workspace command counted has to recognize.
const syncCommand = "sync"

// ping is the day's usage record while main's command runs. It stays nil when
// nothing was started (an unstamped build, an uncounted invocation, or a test
// driving the command tree directly); Wait on a nil ping returns at once.
var ping *telemetry.Run

// exitProcess is os.Exit behind a seam, so a test can follow exit to its end.
var exitProcess = os.Exit

// runCounted runs one invocation with the toolkit's usage record around it.
// The record itself makes no network request: the shared library writes the
// use to a small local file and starts `shll telemetry flush` in the
// background, which sends the ping. Wait has nothing to wait for outside
// tests.
//
// Only a release build records (telemetryRelease). The shared library decides
// everything else — at most once per UTC day, never from a development
// version, under CI or DO_NOT_TRACK, after `shll telemetry disable`, or for a
// housekeeping invocation (update, --help, --version, a leading -v). Apart
// from its one-time notice it never prints, and it never fails, so the
// command's output and exit code pass through untouched.
//
// The workspace commands record from here because the `fab` router execs
// into this process and links none of this. The version recorded is this
// binary's own, the one Homebrew installed, and so is the install channel:
// this binary sits beside the router, so the library reads it from its path.
func runCounted(args []string, command func() int) int {
	ping = nil
	if telemetryRelease == "true" && counted(args) {
		ping = telemetry.Start(telemetryTool, version, args)
	}
	internal.BeforeExit = ping.Wait
	code := command()
	ping.Wait()
	return code
}

// counted reports whether an invocation is someone using fab. Beyond the
// library's own housekeeping list exactly one is not: `fab sync` outside a
// fab-managed repo. wt runs `fab sync` as the default init of every worktree
// it creates, in any repo, and there it does nothing and ends in
// internal.ExitNotManaged. That is another program probing, not use. A repo
// whose config cannot be read is still a fab repo, so it counts.
func counted(args []string) bool {
	if len(args) == 0 || args[0] != syncCommand {
		return true
	}
	cfg, err := internal.ResolveConfig()
	return cfg != nil || err != nil
}

// exit ends the process from inside a handler that picks its own exit code
// (doctor's failure count). That ending never returns to main, so the ping's
// Wait is called here.
func exit(code int) {
	ping.Wait()
	exitProcess(code)
}
