package main

import (
	"os"

	"github.com/sahil87/shll/src/telemetry"
)

// telemetryTool is the one name the usage collector knows this tool by. Every
// fab-kit binary that reports — this runtime and the fab-kit manager — sends
// under it, so they share one sent-today marker and a machine reports once a
// day whichever binary a command lands in.
const telemetryTool = "fab-kit"

// ping is the day's usage ping while main's command runs. It stays nil when
// run is called directly (every test that does not go through runCounted);
// Wait on a nil ping returns at once.
var ping *telemetry.Run

// exitProcess is os.Exit behind a seam, so a test can follow exit to its end.
var exitProcess = os.Exit

// runCounted runs one invocation with the toolkit's usage ping around it. The
// ping starts first, travels beside the command, and gets its moment once the
// command is done: at most 300 ms, and only when a request is in flight.
//
// The shared sender decides everything else — at most once per UTC day, never
// from a development build, under CI or DO_NOT_TRACK, after `shll telemetry
// disable`, or for a housekeeping invocation (shell-init, completion,
// help-dump, --help, --version). Apart from its one-time notice it never
// prints, and it never fails, so the command's output and exit code pass
// through untouched.
//
// This binary reports for the workflow commands because the `fab` router hands
// off with a process-replacing exec: nothing the router starts lives to the
// end of the command, and this process does. The version sent is this binary's
// own, the kit version the project pins, since that is the code that ran.
func runCounted(args []string, command func() int) int {
	ping = telemetry.Start(telemetryTool, version, args)
	code := command()
	ping.Wait()
	return code
}

// exit ends the process from inside a handler that picks its own exit code
// (docs-index's 1 and 2, pane open's 3). Those endings never return to main,
// so the ping gets its moment here.
func exit(code int) {
	ping.Wait()
	exitProcess(code)
}
