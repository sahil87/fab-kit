package main

import (
	"fmt"

	"github.com/sahil87/fab-kit/src/go/fab/internal/change"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

func changeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "change",
		Short: "Change lifecycle management",
	}

	cmd.AddCommand(
		changeNewCmd(),
		changeRenameCmd(),
		changeSwitchCmd(),
		changeListCmd(),
		changeResolveCmd(),
		changeArchiveCmd(),
		changeRestoreCmd(),
		changeArchiveListCmd(),
	)

	return cmd
}

func changeNewCmd() *cobra.Command {
	var slug, changeID, skill, logArgs string

	cmd := &cobra.Command{
		Use:   "new",
		Short: "Create a new change directory",
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			folder, err := change.New(fabRoot, slug, changeID, skill, logArgs)
			if err != nil {
				return err
			}
			fmt.Println(folder)
			return nil
		},
	}

	cmd.Flags().StringVar(&slug, "slug", "", "Folder name suffix (required)")
	cmd.Flags().StringVar(&changeID, "change-id", "", "Explicit 4-char ID (optional)")
	cmd.Flags().StringVar(&skill, "skill", change.DefaultSkill, "Creating skill recorded as the intake driver and command name")
	cmd.Flags().StringVar(&logArgs, "log-args", "", "Text recorded with the command-log entry")

	return cmd
}

func changeRenameCmd() *cobra.Command {
	var folder, slug string

	cmd := &cobra.Command{
		Use:   "rename",
		Short: "Rename a change folder's slug",
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			newName, err := change.Rename(fabRoot, folder, slug)
			if err != nil {
				return err
			}
			fmt.Println(newName)
			return nil
		},
	}

	cmd.Flags().StringVar(&folder, "folder", "", "Current folder name (required)")
	cmd.Flags().StringVar(&slug, "slug", "", "New slug (required)")

	return cmd
}

func changeSwitchCmd() *cobra.Command {
	var none bool

	cmd := &cobra.Command{
		Use:   "switch [name]",
		Short: "Switch the active change",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}

			if none {
				fmt.Println(change.SwitchNone(fabRoot))
				return nil
			}

			if len(args) == 0 {
				return fmt.Errorf("switch requires <name> or --none")
			}

			output, err := change.Switch(fabRoot, args[0])
			if err != nil {
				return err
			}
			fmt.Println(output)
			return nil
		},
	}

	cmd.Flags().BoolVar(&none, "none", false, "Deactivate the current change")
	return cmd
}

func changeListCmd() *cobra.Command {
	var archive, showStats bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List changes with stage info",
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			results, err := change.ListWithOptions(fabRoot, archive, showStats)
			if err != nil {
				return err
			}
			for _, r := range results {
				fmt.Fprintln(cmd.OutOrStdout(), r)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&archive, "archive", false, "List archived change names from the ledger")
	cmd.Flags().BoolVar(&showStats, "show-stats", false, "Append true_impact net column for active changes")

	return cmd
}

// changeResolveCmd is a thin wrapper over the shared resolve implementation
// (runResolve in resolve.go) with the folder output mode fixed — the same
// code path as `fab resolve --folder`, so the two spellings can never drift.
// Deliberately flag-free (the query flags — including --or-none — live on
// top-level `fab resolve` only), so orNone is always false here.
func changeResolveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resolve [override]",
		Short: "Resolve a change name",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			override := ""
			if len(args) > 0 {
				override = args[0]
			}
			return runResolve(cmd, override, "folder", "", false)
		},
	}
}
