package main

import (
	"errors"
	"fmt"

	archivePkg "github.com/sahil87/fab-kit/src/go/fab/internal/archive"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// reportFlagUsage is shared by `fab change archive` and `fab change restore`.
const reportFlagUsage = "Print a human-readable report instead of YAML"

func changeArchiveCmd() *cobra.Command {
	var description string
	var report, migrateLegacy bool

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
		Use:   "archive <change> | archive --migrate-legacy",
		Short: "Stage a change folder deletion and record it in the archive ledger",
		Long: "Stage a change folder deletion and record it in the archive ledger. " +
			"Archive requires a valid, stageable ledger and a .status.yaml in HEAD. It reports all offending paths together, " +
			"including unmerged ledger or backlog entries and local change files that cannot be archived safely. " +
			"Use --migrate-legacy without a change to convert the legacy archive tree.",
		Args: func(cmd *cobra.Command, args []string) error {
			if migrateLegacy {
				if cmd.Flags().Changed("description") {
					return fmt.Errorf("--description cannot be used with --migrate-legacy")
				}
				return cobra.NoArgs(cmd, args)
			}
			return cobra.ExactArgs(1)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			if migrateLegacy {
				return runLegacyMigration(cmd, fabRoot, report)
			}
			result, err := archivePkg.ArchiveWithBacklog(fabRoot, args[0], description)
			if err != nil {
				if errors.Is(err, archivePkg.ErrAlreadyArchived) {
					fmt.Fprintln(cmd.OutOrStdout(), err)
					if result != nil && result.Backlog == archivePkg.BacklogDoneUnstaged {
						fmt.Fprintln(cmd.OutOrStdout(), "backlog:", result.Backlog)
					}
					return nil
				}
				if result != nil {
					fmt.Fprintln(cmd.OutOrStdout(), render(result, false))
				}
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), render(result, true))
			return nil
		},
	}

	cmd.Flags().StringVar(&description, "description", "", "Title for the archive ledger (optional; defaults to intake title)")
	cmd.Flags().BoolVar(&report, "report", false, reportFlagUsage)
	cmd.Flags().BoolVar(&migrateLegacy, "migrate-legacy", false, "Convert the legacy archive tree to the ledger and stage clean folder deletions")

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
		Short: "Restore an archived change from Git history and stage it",
		Long:  "Restore an archived change from Git history (or HEAD for a staged deletion), and stage the folder and ledger update.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}
			result, err := archivePkg.Restore(fabRoot, args[0], doSwitch)
			if err != nil {
				if result != nil {
					fmt.Fprintln(cmd.OutOrStdout(), render(result, false))
				}
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), render(result, true))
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
				fmt.Fprintln(cmd.OutOrStdout(), r)
			}
			return nil
		},
	}
}

func runLegacyMigration(cmd *cobra.Command, fabRoot string, report bool) error {
	result, err := archivePkg.MigrateLegacy(fabRoot)
	if result == nil {
		return err
	}
	if report || result.Absent {
		fmt.Fprintln(cmd.OutOrStdout(), archivePkg.FormatMigrationReport(result))
		return err
	}
	out, marshalErr := yaml.Marshal(result)
	if marshalErr == nil {
		fmt.Fprint(cmd.OutOrStdout(), string(out))
	}
	return errors.Join(err, marshalErr)
}
