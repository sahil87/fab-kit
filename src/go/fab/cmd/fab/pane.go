package main

import "github.com/spf13/cobra"

func paneCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pane",
		Short: "Tmux pane operations",
		Long:  "Map existing tmux panes or open a new pane. Use rk mux for pane input and inspection.",
	}

	cmd.PersistentFlags().StringP("server", "L", "", "Target tmux socket label (passed as 'tmux -L <name>'). Defaults to $TMUX / tmux default socket.")

	cmd.AddCommand(
		paneMapCmd(),
		paneOpenCmd(),
		removedPaneStub("ready", "rk mux await --ready <pane>"),
		removedPaneStub("deliver", `rk mux send <pane> "<message>"`),
		removedPaneStub("capture", "rk mux capture <pane>"),
		removedPaneStub("kill", "rk mux kill <pane>"),
		removedPaneStub("process", "rk mux process <pane>"),
	)

	return cmd
}
