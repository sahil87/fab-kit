package change

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sahil87/fab-kit/src/go/fab/internal/kitpath"
	"github.com/sahil87/fab-kit/src/go/fab/internal/log"
	"github.com/sahil87/fab-kit/src/go/fab/internal/resolve"
	"github.com/sahil87/fab-kit/src/go/fab/internal/status"
	sf "github.com/sahil87/fab-kit/src/go/fab/internal/statusfile"
)

// DefaultSkill is the creating skill recorded when no skill name is supplied.
const DefaultSkill = "fab-new"

var slugRegex = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+){1,5}$`)
var idRegex = regexp.MustCompile(`^[a-z0-9]{4}$`)
var idChars = "abcdefghijklmnopqrstuvwxyz0123456789"

// New creates a new change directory with initialized .status.yaml.
func New(fabRoot, slug, changeID, skill, logArgs string) (string, error) {
	if slug == "" {
		return "", fmt.Errorf("--slug is required")
	}
	if !slugRegex.MatchString(slug) {
		return "", fmt.Errorf("Invalid slug format '%s' (expected 2-6 lowercase kebab-case words, e.g. 'add-oauth-support')", slug)
	}
	if skill == "" {
		skill = DefaultSkill
	}

	idProvided := changeID != ""
	if idProvided {
		if !idRegex.MatchString(changeID) {
			return "", fmt.Errorf("Invalid change-id '%s' (expected 4 lowercase alphanumeric chars)", changeID)
		}
	}

	changesDir := filepath.Join(fabRoot, "changes")
	datePrefix := time.Now().UTC().Format("060102")

	if idProvided {
		if hasIDCollision(changesDir, changeID) {
			existing := findCollision(changesDir, changeID)
			return "", fmt.Errorf("Change ID '%s' already in use (%s)", changeID, existing)
		}
	} else {
		var err error
		changeID, err = generateUniqueID(changesDir, 10)
		if err != nil {
			return "", err
		}
	}

	folderName := fmt.Sprintf("%s-%s-%s", datePrefix, changeID, slug)
	changeDir := filepath.Join(changesDir, folderName)

	if err := os.Mkdir(changeDir, 0755); err != nil {
		return "", fmt.Errorf("create directory: %w", err)
	}

	createdBy := detectCreatedBy()
	now := time.Now().UTC().Format(time.RFC3339)

	// Initialize .status.yaml from template
	kitDir, err := kitpath.KitDir()
	if err != nil {
		return "", fmt.Errorf("resolve kit directory: %w", err)
	}
	templatePath := filepath.Join(kitDir, "templates", "status.yaml")
	tmplData, err := os.ReadFile(templatePath)
	if err != nil {
		return "", fmt.Errorf("read template: %w", err)
	}

	content := string(tmplData)
	content = strings.ReplaceAll(content, "{ID}", changeID)
	content = strings.ReplaceAll(content, "{NAME}", folderName)
	content = strings.ReplaceAll(content, "{CREATED}", now)
	content = strings.ReplaceAll(content, "{CREATED_BY}", createdBy)

	statusPath := filepath.Join(changeDir, ".status.yaml")
	if err := os.WriteFile(statusPath, []byte(content), 0644); err != nil {
		return "", fmt.Errorf("write .status.yaml: %w", err)
	}

	// Start intake stage
	statusFile, err := sf.Load(statusPath)
	if err != nil {
		return "", fmt.Errorf("load new status: %w", err)
	}
	if err := status.Start(statusFile, statusPath, fabRoot, "intake", skill, "", ""); err != nil {
		return "", fmt.Errorf("start intake: %w", err)
	}

	if logArgs != "" {
		_ = log.Command(fabRoot, skill, folderName, logArgs)
	}

	return folderName, nil
}

// Rename renames a change folder's slug.
func Rename(fabRoot, currentFolder, newSlug string) (string, error) {
	if currentFolder == "" {
		return "", fmt.Errorf("--folder is required")
	}
	if newSlug == "" {
		return "", fmt.Errorf("--slug is required")
	}
	if !slugRegex.MatchString(newSlug) {
		return "", fmt.Errorf("Invalid slug format '%s' (expected 2-6 lowercase kebab-case words, e.g. 'add-oauth-support')", newSlug)
	}

	changesDir := filepath.Join(fabRoot, "changes")
	oldPath := filepath.Join(changesDir, currentFolder)
	if _, err := os.Stat(oldPath); os.IsNotExist(err) {
		return "", fmt.Errorf("Change folder '%s' not found", currentFolder)
	}

	// Extract YYMMDD-XXXX prefix
	parts := strings.SplitN(currentFolder, "-", 3)
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid folder name format")
	}
	prefix := parts[0] + "-" + parts[1]
	newName := prefix + "-" + newSlug

	if newName == currentFolder {
		return "", fmt.Errorf("New name is the same as current name")
	}

	newPath := filepath.Join(changesDir, newName)
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf("Folder '%s' already exists", newName)
	}

	if err := os.Rename(oldPath, newPath); err != nil {
		return "", fmt.Errorf("rename: %w", err)
	}

	// Update .status.yaml name field
	statusPath := filepath.Join(newPath, ".status.yaml")
	statusFile, err := sf.Load(statusPath)
	if err == nil {
		statusFile.Name = newName
		_ = statusFile.Save(statusPath)
	}

	// Update .fab-status.yaml symlink if it points to old folder. Best-effort
	// as before, but via the atomic swap: a failure now leaves the OLD pointer
	// in place (a dangling link that resolve's target validation falls through
	// gracefully) instead of permanently leaving no pointer at all (mz4q F05).
	repoRoot := filepath.Dir(fabRoot)
	symlinkPath := filepath.Join(repoRoot, ".fab-status.yaml")
	if target, err := os.Readlink(symlinkPath); err == nil {
		expectedOld := fmt.Sprintf("fab/changes/%s/.status.yaml", currentFolder)
		if target == expectedOld {
			newTarget := fmt.Sprintf("fab/changes/%s/.status.yaml", newName)
			_ = setActivePointer(repoRoot, newTarget)
		}
	}

	_ = log.Command(fabRoot, "changeman-rename", newName, "--folder "+currentFolder+" --slug "+newSlug)

	return newName, nil
}

// setActivePointer atomically points .fab-status.yaml at target: the symlink
// is created under a unique temp name and renamed over the pointer — rename
// replaces the old link atomically on POSIX, so concurrent readers never
// observe a missing pointer and concurrent switches never race into EEXIST
// (mz4q F05). Shared by Switch and Rename, matching the temp+rename
// convention of statusfile.Save.
func setActivePointer(repoRoot, target string) error {
	symlinkPath := filepath.Join(repoRoot, ".fab-status.yaml")
	tmpPath := filepath.Join(repoRoot, fmt.Sprintf(".fab-status.yaml.%d.tmp", os.Getpid()))
	_ = os.Remove(tmpPath) // stale temp from a crashed prior attempt
	if err := os.Symlink(target, tmpPath); err != nil {
		return fmt.Errorf("create .fab-status.yaml symlink: %w", err)
	}
	if err := os.Rename(tmpPath, symlinkPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("activate .fab-status.yaml symlink: %w", err)
	}
	return nil
}

// Switch changes the active change pointer.
func Switch(fabRoot, name string) (string, error) {
	folder, err := resolve.ToFolder(fabRoot, name)
	if err != nil {
		return "", err
	}

	repoRoot := filepath.Dir(fabRoot)
	target := fmt.Sprintf("fab/changes/%s/.status.yaml", folder)
	if err := setActivePointer(repoRoot, target); err != nil {
		return "", err
	}

	// Derive display info
	statusPath := filepath.Join(fabRoot, "changes", folder, ".status.yaml")
	displayStage := "unknown"
	displayState := "pending"
	routingStage := "unknown"
	confDisplay := "not yet scored"
	allResolved := false
	reviewPRPending := false

	if statusFile, err := sf.Load(statusPath); err == nil {
		ds, dstate := status.DisplayStage(statusFile)
		displayStage = ds
		displayState = dstate
		routingStage = status.CurrentStage(statusFile)
		allResolved = allStagesResolved(statusFile)
		reviewPRPending = statusFile.GetProgress("review-pr") == "pending"

		c := statusFile.Confidence
		totalCounts := c.Certain + c.Confident + c.Tentative + c.Unresolved
		// confidence.indicative is retired (1.10.0): intake scoring is now the
		// sole authoritative source, so there is no "(indicative)" qualifier.
		if c.Score == 0 && totalCounts == 0 {
			confDisplay = "not yet scored"
		} else {
			confDisplay = fmt.Sprintf("%.1f of 5.0", c.Score)
		}
	}

	dnum := sf.StageNumber(displayStage)
	total := len(sf.StageOrder)

	var output strings.Builder
	fmt.Fprintf(&output, ".fab-status.yaml → %s\n", folder)
	fmt.Fprintln(&output)
	fmt.Fprintf(&output, "Stage:       %s (%d/%d) — %s\n", displayStage, dnum, total, displayState)
	fmt.Fprintf(&output, "Confidence:  %s\n", confDisplay)

	// The Next: line mirrors /fab-status: the routing stage paired with the
	// command that drives that stage. When the automatic pipeline has run its
	// course (done/skipped, plus a still-pending manual-only review-pr), the
	// routing stage no longer applies — CurrentStage's all-done fallback
	// returns "review-pr", which mis-prints while review-pr work remains. The
	// terminal rendering splits in two: a still-pending review-pr points at
	// the bare manual-triage command `/git-pr-review`; once review-pr is done
	// or skipped there is no next command, so the block ends with
	// "Pipeline complete." and no Next: line.
	if allResolved {
		if reviewPRPending {
			fmt.Fprintf(&output, "Next:        /git-pr-review")
		} else {
			fmt.Fprintf(&output, "Pipeline complete.")
		}
	} else {
		fmt.Fprintf(&output, "Next:        %s (via %s)", routingStage, defaultCommand(routingStage))
	}

	return output.String(), nil
}

// allStagesResolved reports whether the automatic pipeline has run its
// course: every stage done or skipped. review-pr is manual-only
// (261007-4p4z), so a still-pending review-pr counts as resolved; an active
// or failed review-pr run does not — it surfaces as routing instead.
func allStagesResolved(statusFile *sf.StatusFile) bool {
	for _, stage := range sf.StageOrder {
		state := statusFile.GetProgress(stage)
		if state == "done" || state == "skipped" {
			continue
		}
		if stage == "review-pr" && state == "pending" {
			continue
		}
		return false
	}
	return true
}

// SwitchNone deactivates the current change.
func SwitchNone(fabRoot string) string {
	repoRoot := filepath.Dir(fabRoot)
	symlinkPath := filepath.Join(repoRoot, ".fab-status.yaml")
	if _, err := os.Lstat(symlinkPath); os.IsNotExist(err) {
		return "No active change (already deactivated)."
	}
	os.Remove(symlinkPath)
	return "No active change."
}

// ListWithOptions lists changes with stage info; when showStats is true,
// appends a true_impact column to each row via impactColumn: the compact
// "{impl}i+{tests}t={total}" split when a tests sub-block is present, else the
// single net value ("excluding.net" when present, else "net", else "—").
func ListWithOptions(fabRoot string, archive, showStats bool) ([]string, error) {
	scanDir := filepath.Join(fabRoot, "changes")
	if archive {
		scanDir = filepath.Join(fabRoot, "changes", "archive")
	}

	if _, err := os.Stat(scanDir); os.IsNotExist(err) {
		if archive {
			return nil, nil // empty is valid for archive
		}
		return nil, fmt.Errorf("fab/changes/ not found.")
	}

	entries, err := os.ReadDir(scanDir)
	if err != nil {
		return nil, err
	}

	var results []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if !archive && e.Name() == "archive" {
			continue
		}

		statusPath := filepath.Join(scanDir, e.Name(), ".status.yaml")
		statusFile, loadErr := sf.Load(statusPath)

		if loadErr != nil {
			row := fmt.Sprintf("%s:unknown:unknown", e.Name())
			if showStats {
				row += ":—"
			}
			results = append(results, row)
			// Echo the actual load error (mz4q F06): a YAML parse failure on
			// an existing file (e.g. git merge-conflict markers — the file is
			// git-tracked) must be distinguishable from absence.
			fmt.Fprintf(os.Stderr, "Warning: failed to load .status.yaml for %s: %v\n", e.Name(), loadErr)
			continue
		}

		ds, dstate := status.DisplayStage(statusFile)
		c := statusFile.Confidence
		// confidence.indicative is retired (1.10.0): the row no longer emits a
		// 5th field. Format is now name:display_stage:display_state:score.
		row := fmt.Sprintf("%s:%s:%s:%.1f", e.Name(), ds, dstate, c.Score)
		if showStats {
			row += ":" + impactColumn(statusFile)
		}
		results = append(results, row)
	}

	return results, nil
}

// impactColumn renders the `change list --show-stats` impact cell. When a
// `tests` sub-block is present it shows the compact explicit-equation split
// `{impl_net}i+{tests_net}t={total_net}` (e.g. `102i+400t=502`), where
// total_net = excluding.net (else net) and impl_net = max(0, total_net −
// tests_net). The impl residual is derived here at render time only — it is
// never stored. When tests is absent it falls back to today's single net
// (excluding.net, else net, else "—").
func impactColumn(statusFile *sf.StatusFile) string {
	ti := statusFile.TrueImpact
	if ti == nil {
		return "—"
	}

	totalNet := ti.Net
	if ti.Excluding != nil {
		totalNet = ti.Excluding.Net
	}

	if ti.Tests == nil {
		return formatNet(totalNet)
	}

	testsNet := ti.Tests.Net
	implNet := totalNet - testsNet
	if implNet < 0 {
		// Cross-pass arithmetic went negative (a test glob overlapped an
		// excluded path). Clamp and warn, consistent with the best-effort
		// stderr posture elsewhere. Never render a negative impl.
		fmt.Fprintf(os.Stderr, "fab: clamping negative impl to 0 for %s (total net %d < tests net %d)\n", statusFile.Name, totalNet, testsNet)
		implNet = 0
	}

	return fmt.Sprintf("%di+%dt=%d", implNet, testsNet, totalNet)
}

func formatNet(n int) string {
	if n >= 0 {
		return fmt.Sprintf("+%d", n)
	}
	return fmt.Sprintf("%d", n)
}

func detectCreatedBy() string {
	// Try gh api user
	out, err := exec.Command("gh", "api", "user", "--jq", ".login").Output()
	if err == nil {
		user := strings.TrimSpace(string(out))
		if user != "" {
			return user
		}
	}

	// Try git config
	out, err = exec.Command("git", "config", "user.name").Output()
	if err == nil {
		user := strings.TrimSpace(string(out))
		if user != "" {
			return user
		}
	}

	return "unknown"
}

func generateRandomID() (string, error) {
	b := make([]byte, 4)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(idChars))))
		if err != nil {
			return "", err
		}
		b[i] = idChars[n.Int64()]
	}
	return string(b), nil
}

func generateUniqueID(changesDir string, maxRetries int) (string, error) {
	for i := 0; i < maxRetries; i++ {
		id, err := generateRandomID()
		if err != nil {
			return "", err
		}
		if !hasIDCollision(changesDir, id) {
			return id, nil
		}
	}
	return "", fmt.Errorf("Failed to generate unique change ID after %d attempts", maxRetries)
}

func hasIDCollision(changesDir, changeID string) bool {
	entries, err := os.ReadDir(changesDir)
	if err != nil {
		return false
	}
	pattern := fmt.Sprintf("??????-%s-*", changeID)
	for _, e := range entries {
		if e.IsDir() {
			matched, _ := filepath.Match(pattern, e.Name())
			if matched {
				return true
			}
		}
	}
	return false
}

func findCollision(changesDir, changeID string) string {
	entries, _ := os.ReadDir(changesDir)
	pattern := fmt.Sprintf("??????-%s-*", changeID)
	for _, e := range entries {
		if e.IsDir() {
			matched, _ := filepath.Match(pattern, e.Name())
			if matched {
				return e.Name()
			}
		}
	}
	return ""
}

// defaultCommand maps a routing stage to the command that drives that
// stage's work (aligned with /fab-status and the _preamble.md state table):
// pipeline stages run via /fab-continue, ship via /git-pr, review-pr via
// /git-pr-review. The all-done case is handled by the caller
// (allStagesResolved → bare /git-pr-review while review-pr is pending, else
// "Pipeline complete."), not by this map.
func defaultCommand(stage string) string {
	switch stage {
	case "intake", "apply", "review", "hydrate":
		return "/fab-continue"
	case "ship":
		return "/git-pr"
	case "review-pr":
		return "/git-pr-review"
	default:
		return "/fab-status"
	}
}
