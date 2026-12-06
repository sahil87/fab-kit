package internal

import "os"

// BeforeExit runs just before this package ends the process on its own: the
// not-managed exit in RequireManagedRepo and versionGuard's re-exec. Neither
// returns to main, so anything main would do last has to happen here. The
// fab-kit command points it at the usage ping's wait; the `fab` router, which
// reports nothing, leaves it alone.
var BeforeExit = func() {}

// exitProcess is os.Exit behind a seam, so a test can follow an exit to its end.
var exitProcess = os.Exit
