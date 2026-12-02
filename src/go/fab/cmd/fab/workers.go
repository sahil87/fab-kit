package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// workersFlagNotice is printed when --workers is supplied. The flag used to set
// FAB_AGENT_WORKERS for the launched session; fab no longer reads that variable
// (gig chooses agents), so the flag is kept for one release as a no-op.
const workersFlagNotice = "fab: --workers has no effect — gig now chooses agents; use `gig preset` to set them"

// noteWorkersFlagIgnored prints the --workers no-op notice.
func noteWorkersFlagIgnored(w io.Writer) { fmt.Fprintln(w, workersFlagNotice) }

// noteWorkersFlagIfSet prints the notice when cmd's --workers flag was supplied
// (cobra's Flag.Changed: an explicit `--workers=` counts).
func noteWorkersFlagIfSet(cmd *cobra.Command) {
	if flag := cmd.Flags().Lookup("workers"); flag != nil && flag.Changed {
		noteWorkersFlagIgnored(cmd.ErrOrStderr())
	}
}
