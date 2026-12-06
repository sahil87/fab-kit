package main

import (
	"os"

	"github.com/sahil87/fab-kit/src/go/fab-kit/internal"
	"github.com/sahil87/shll/src/telemetry"
)

// telemetryTool is the one name the usage collector knows this tool by. Every
// fab-kit binary that reports — this manager and the fab-go runtime — sends
// under it, so they share one sent-today marker and a machine reports once a
// day whichever binary a command lands in.
const telemetryTool = "fab-kit"

// syncCommand is the workspace command counted has to recognize.
const syncCommand = "sync"

// ping is the day's usage ping while main's command runs. It stays nil when
// nothing was started (an uncounted invocation, or a test driving the command
// tree directly); Wait on a nil ping returns at once.
var ping *telemetry.Run

// exitProcess is os.Exit behind a seam, so a test can follow exit to its end.
var exitProcess = os.Exit

// runCounted runs one invocation with the toolkit's usage ping around it. The
// ping starts first, travels beside the command, and gets its moment once the
// command is done: at most 300 ms, and only when a request is in flight.
//
// The shared sender decides everything else — at most once per UTC day, never
// from a development build, under CI or DO_NOT_TRACK, after `shll telemetry
// disable`, or for a housekeeping invocation (update, --help, --version).
// Apart from its one-time notice it never prints, and it never fails, so the
// command's output and exit code pass through untouched.
//
// The workspace commands report from here because this process is the one
// that lives to their end: the `fab` router execs into it and is gone. The
// version sent is this binary's own, the one Homebrew installed.
func runCounted(args []string, command func() int) int {
	ping = nil
	if counted(args) {
		ping = telemetry.Start(telemetryTool, version, args)
	}
	internal.BeforeExit = ping.Wait
	code := command()
	ping.Wait()
	return code
}

// counted reports whether an invocation is someone using fab. Beyond the
// sender's own housekeeping list exactly one is not: `fab sync` outside a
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
// (doctor's failure count). That ending never returns to main, so the ping
// gets its moment here.
func exit(code int) {
	ping.Wait()
	exitProcess(code)
}
