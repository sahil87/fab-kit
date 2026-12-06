package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/prmeta"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/spf13/cobra"
)

// gh seams (the runner-variable convention used across cmd/fab, such as
// pane_map.go's rkPanesRunner) so tests stub the two network
// calls without a live gh. prBodyReader errors when the branch has no open PR
// (gh pr view exits non-zero); prBodyWriter applies a new body via stdin.
// The body is decoded from the JSON object — NOT `-q .body`, whose jq
// formatting appends a presentation newline that would corrupt the exact
// bytes the byte-stability contract compares against.
var prBodyReader = func(repoDir string) (string, error) {
	cmd := exec.Command("gh", "pr", "view", "--json", "body")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	var payload struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return "", err
	}
	return payload.Body, nil
}

var prBodyWriter = func(repoDir, body string) error {
	cmd := exec.Command("gh", "pr", "edit", "--body-file", "-")
	cmd.Dir = repoDir
	cmd.Stdin = strings.NewReader(body)
	return cmd.Run()
}

func prSyncCmd() *cobra.Command {
	var prType string
	var issues string

	cmd := &cobra.Command{
		Use:   "pr-sync <change>",
		Short: "Refresh the marker-delimited `## Meta` block of the branch's open PR",
		Long: "Renders the `## Meta` block for a change (the same inputs as " +
			"pr-meta) and reads the current PR body via gh. A marked block must " +
			"have exactly one occurrence each of `<!-- fab pr-meta:start -->` and " +
			"`<!-- fab pr-meta:end -->`, in order on their own lines, with " +
			"`## Meta` immediately after the start marker. Only blank or whitespace-only " +
			"lines may precede the block. Lines between the heading and end marker " +
			"must be blank or start at column 0 with `|`, `<sub>`, `**Pipeline`, " +
			"`**Impact`, or `**Issues`. A second Meta heading after the block causes " +
			"refusal. The fresh render must consist entirely of a valid marked block.\n\n" +
			"If neither marker occurs, any Meta heading, including a Setext variant, " +
			"causes refusal. When neither markers nor Meta headings are present, the " +
			"block is prepended. Bare carriage returns cause refusal before layout checks. " +
			"Inserted lines follow the body's first line ending.\n\n" +
			"Unsupported layouts produce a refusal notice on stdout and exit 0 " +
			"without editing. Accepted updates use `gh pr edit --body-file -` " +
			"only when the body changes. " +
			"Exits non-zero with no side effects when there is no fab context " +
			"or no open PR on the branch, mirroring pr-meta's " +
			"graceful-degradation contract. Sequencers call this at stage " +
			"boundaries; stage workers never do.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fabRoot, err := resolve.FabRoot()
			if err != nil {
				return err
			}

			data, ok, err := prmeta.Gather(fabRoot, args[0], prType, issues)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("no fab context for %q (change unresolved or .status.yaml absent)", args[0])
			}
			// Same version-provenance seam as prMetaCmd: package main's
			// `version` is threaded here so Render stays a pure function of Data.
			data.Version = version

			// Branch-matches-change guard (the pr-sync analog of git-pr.md Step
			// 0 item 4): the gh seams below operate on the CURRENT branch's PR,
			// so without this check `fab pr-sync change-A` run on branch B would
			// overwrite B's PR body with A's Meta block.
			if err := branchMatchesChange(data.Branch, data.Name); err != nil {
				return err
			}

			repoDir := filepath.Dir(fabRoot)
			outcome, reason, err := syncPRBody(prmeta.Render(data),
				func() (string, error) { return prBodyReader(repoDir) },
				func(body string) error { return prBodyWriter(repoDir, body) })
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), prSyncMessage(outcome, reason))
			return nil
		},
	}

	cmd.Flags().StringVar(&prType, "type", "", "Resolved PR type (feat|fix|refactor|docs|test|ci|chore) — required")
	cmd.Flags().StringVar(&issues, "issues", "", "Space-joined issue IDs (e.g. \"DEV-1 DEV-2\") — optional")
	_ = cmd.MarkFlagRequired("type")

	return cmd
}

type prSyncOutcome int

const (
	prSyncNoOp prSyncOutcome = iota
	prSyncApplied
	prSyncRefused
)

const prSyncRefusedFormat = "PR meta not refreshed — %s; body left unchanged"

func prSyncMessage(outcome prSyncOutcome, reason string) string {
	switch outcome {
	case prSyncApplied:
		return "PR meta refreshed"
	case prSyncRefused:
		return fmt.Sprintf(prSyncRefusedFormat, reason)
	default:
		return "PR meta already current — no edit"
	}
}

// syncPRBody writes a changed, accepted splice. A refused splice carries its
// reason and skips the write. Read and write failures return an error.
func syncPRBody(rendered string, read func() (string, error), write func(string) error) (outcome prSyncOutcome, reason string, err error) {
	body, err := read()
	if err != nil {
		return prSyncNoOp, "", fmt.Errorf("no open PR on the current branch (gh pr view failed): %w", err)
	}
	spliced, refused := prmeta.Splice(body, rendered)
	if refused != "" {
		return prSyncRefused, refused, nil
	}
	if spliced == body {
		return prSyncNoOp, "", nil
	}
	if err := write(spliced); err != nil {
		return prSyncNoOp, "", fmt.Errorf("gh pr edit: %w", err)
	}
	return prSyncApplied, "", nil
}

// branchMatchesChange enforces the pr-sync analog of git-pr.md Step 0 item
// 4's branch guard: the command's gh seams operate on the CURRENT branch's
// PR, so the resolved change folder and the checked-out branch must agree
// (exact match, or the folder appearing as a substring of the branch). An
// empty branch means a detached HEAD.
func branchMatchesChange(branch, changeFolder string) error {
	if branch == "" {
		return fmt.Errorf("cannot sync PR meta from a detached HEAD — check out the change's branch first (run /git-branch)")
	}
	if branch != changeFolder && !strings.Contains(branch, changeFolder) {
		return fmt.Errorf("branch %q does not match change %q — the gh seams would edit this branch's PR with that change's Meta block; check out the change's branch first", branch, changeFolder)
	}
	return nil
}
