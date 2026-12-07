package main

import (
	"os"

	"github.com/sahil87/shll/src/telemetry"
)

// telemetryTool is the one name the usage collector knows this tool by. Every
// fab-kit binary that reports — this runtime and the fab-kit manager — records
// under it, so they share one state file and a machine reports once a day
// whichever binary a command lands in.
const telemetryTool = "fab-kit"

// telemetryRelease is "true" only in binaries the release workflow builds
// (-X main.telemetryRelease=true in .github/workflows/release.yml). Usage is
// recorded only with it. `just build`, `just install` and the demo rig stamp
// the plain x.y.z from src/kit/VERSION, which the shared library cannot tell
// from a release, so without this a contributor's local build would count.
var telemetryRelease string

// routerExeEnv is internal plumbing between the `fab` router and this
// runtime, not a setting. The router sets it at the hand-off to its own
// resolved executable path. This binary lives in the ~/.fab-kit cache, so its
// own path never says how fab-kit was installed; the router's does.
const routerExeEnv = "FAB_ROUTER_EXE"

// ping is the day's usage record while main's command runs. It stays nil when
// nothing was started (an unstamped build, or a test that calls run directly);
// Wait on a nil ping returns at once.
var ping *telemetry.Run

// exitProcess is os.Exit behind a seam, so a test can follow exit to its end.
var exitProcess = os.Exit

// runCounted runs one invocation with the toolkit's usage record around it.
// This process makes no network request: the shared library writes the use to
// a small local file and starts `shll telemetry flush` in the background,
// which sends the ping. Wait has nothing to wait for outside tests.
//
// Only a release build records (telemetryRelease). The shared library decides
// everything else — at most once per UTC day, never from a development
// version, under CI or DO_NOT_TRACK, after `shll telemetry disable`, or for a
// housekeeping invocation (shell-init, completion, help-dump, skill, --help,
// --version, a leading -v). Apart from its one-time notice it never prints,
// and it never fails, so the command's output and exit code pass through
// untouched.
//
// This binary records for the workflow commands because the `fab` router
// hands off with a process-replacing exec and links none of this. The version
// recorded is this binary's own, the kit version the project pins, since that
// is the code that ran.
func runCounted(args []string, command func() int) int {
	ping = nil
	if telemetryRelease == "true" {
		ping = startPing(args)
	}
	code := command()
	ping.Wait()
	return code
}

// startPing records the use with the install channel of the router that
// started this runtime. Without the router's path (an older router, or this
// binary run directly) the library reads the channel from this binary's own.
func startPing(args []string) *telemetry.Run {
	if routerExe := os.Getenv(routerExeEnv); routerExe != "" {
		return telemetry.StartFrom(telemetryTool, version, routerExe, args)
	}
	return telemetry.Start(telemetryTool, version, args)
}

// exit ends the process from inside a handler that picks its own exit code
// (docs-index's 1 and 2, pane open's 3). Those endings never return to main,
// so the ping's Wait is called here.
func exit(code int) {
	ping.Wait()
	exitProcess(code)
}
