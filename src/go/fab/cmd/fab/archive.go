package main

import (
	"errors"
	"fmt"

	archivePkg "github.com/sahil87/fab-kit/src/go/fab/internal/archive"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

// reportFlagUsage is shared by `fab change archive` and `fab change restore`.
const reportFlagUsage = "Print a human-readable report instead of YAML"

func changeArchiveCmd() *cobra.Command {
	var description string
	var report bool

	// render picks the output form. complete is false on the partial-failure
	// path, where the human report must not claim completion; the YAML form
	// is the same either way.
	render := func(result *archivePkg.ArchiveResult, complete bool) string {
		if report {
			return archivePkg.FormatArchiveReport(result, complete)
		}
		return archivePkg.FormatArchiveYAML(result)
	}

	cmd := &cobra.Command{
		Use:   "archive <change>",
		Short: "Archive a change",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			result, err := archivePkg.ArchiveWithBacklog(fabRoot, args[0], description)
			if err != nil {
				if errors.Is(err, archivePkg.ErrAlreadyArchived) {
					fmt.Printf("already archived: %s\n", args[0])
					return nil
				}
				// A non-nil result means the archive move succeeded but a
				// post-archive step (index update or backlog mark) failed.
				// Emit the report so the success is visible, then surface
				// the failure as the command error.
				if result != nil {
					fmt.Println(render(result, false))
				}
				return err
			}
			fmt.Println(render(result, true))
			return nil
		},
	}

	cmd.Flags().StringVar(&description, "description", "", "Description for archive index (optional; defaults to intake title)")
	cmd.Flags().BoolVar(&report, "report", false, reportFlagUsage)

	return cmd
}

func changeRestoreCmd() *cobra.Command {
	var doSwitch bool
	var report bool

	// render mirrors changeArchiveCmd's: see there for complete.
	render := func(result *archivePkg.RestoreResult, complete bool) string {
		if report {
			return archivePkg.FormatRestoreReport(result, complete)
		}
		return archivePkg.FormatRestoreYAML(result)
	}

	cmd := &cobra.Command{
		Use:   "restore <change>",
		Short: "Restore an archived change",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			result, err := archivePkg.Restore(fabRoot, args[0], doSwitch)
			if err != nil {
				// A non-nil result means the restore move succeeded but the
				// index update failed. Emit the report so the partial
				// success is visible, then surface the index failure as the
				// command error.
				if result != nil {
					fmt.Println(render(result, false))
				}
				return err
			}
			fmt.Println(render(result, true))
			return nil
		},
	}

	cmd.Flags().BoolVar(&doSwitch, "switch", false, "Activate the restored change")
	cmd.Flags().BoolVar(&report, "report", false, reportFlagUsage)

	return cmd
}

func changeArchiveListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "archive-list",
		Short: "List archived changes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			results, err := archivePkg.List(fabRoot)
			if err != nil {
				return err
			}
			for _, r := range results {
				fmt.Println(r)
			}
			return nil
		},
	}
}
