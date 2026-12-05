package archive

import (
	"fmt"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
)

func FormatArchiveYAML(r *ArchiveResult) string {
	return fmt.Sprintf("action: %s\nname: %s\ndelete: %s\nledger: %s\npointer: %s\nbacklog: %s",
		r.Action, r.Name, r.Delete, r.Ledger, r.Pointer, r.Backlog)
}

func FormatRestoreYAML(r *RestoreResult) string {
	return fmt.Sprintf("action: %s\nname: %s\nrestore: %s\nledger: %s\npointer: %s",
		r.Action, r.Name, r.Restore, r.Ledger, r.Pointer)
}

const (
	reportDone       = "✓ "
	reportNoop       = "— "
	reportFailed     = "✗ "
	reportLabelWidth = 10
)

func reportLine(label, value string, known map[string]string) string {
	message, ok := known[value]
	if !ok {
		message = value
	}
	return fmt.Sprintf("%-*s%s", reportLabelWidth, label+":", message)
}

func formatReport(title, name string, statusLines []string, complete bool) string {
	out := fmt.Sprintf("%s: %s\n\n%s", title, name, strings.Join(statusLines, "\n"))
	if complete {
		out += fmt.Sprintf("\n\n%s complete.", title)
	}
	return out
}

func FormatArchiveReport(r *ArchiveResult, complete bool) string {
	return formatReport("Archive", r.Name, []string{
		reportLine("Deleted", r.Delete, map[string]string{
			"deleted": reportDone + changePath(r.Name) + "/ (staged)",
			"failed":  reportFailed + "deletion failed",
			"skipped": reportNoop + "skipped",
		}),
		reportLine("Ledger", r.Ledger, map[string]string{
			"appended": reportDone + "entry appended to " + ledgerPath,
			"failed":   reportFailed + "ledger update failed",
		}),
		reportLine("Backlog", r.Backlog, map[string]string{
			"marked":    fmt.Sprintf("%s[%s] marked done", reportDone, resolve.ExtractID(r.Name)),
			"already":   reportNoop + "already done",
			"not_found": reportNoop + "no match",
			"failed":    reportFailed + "backlog update failed",
		}),
		reportLine("Pointer", r.Pointer, map[string]string{
			"cleared": reportDone + ".fab-status.yaml removed",
			"skipped": reportNoop + "skipped, not active",
			"failed":  reportFailed + "active pointer removal failed",
		}),
	}, complete)
}

func FormatRestoreReport(r *RestoreResult, complete bool) string {
	return formatReport("Restore", r.Name, []string{
		reportLine("Restored", r.Restore, map[string]string{
			"restored":           reportDone + changePath(r.Name) + "/ (staged)",
			"already_in_changes": reportNoop + "already restored",
		}),
		reportLine("Ledger", r.Ledger, map[string]string{
			"removed":   reportDone + "entry removed from " + ledgerPath,
			"not_found": reportNoop + "entry not found",
			"failed":    reportFailed + "ledger update failed",
		}),
		reportLine("Pointer", r.Pointer, map[string]string{
			"switched": reportDone + ".fab-status.yaml updated",
			"skipped":  reportNoop + "not requested",
			"failed":   reportFailed + "activation failed",
		}),
	}, complete)
}
