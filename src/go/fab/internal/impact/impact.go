// Package impact computes git-diff line counts (added/deleted/net) between
// two refs, optionally excluding pathspec patterns. It is the canonical
// shortstat math shared by the fab impact CLI subcommand and the
// status-finish hook for the .status.yaml `true_impact` block.
package impact

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/sahil87/fab-kit/src/go/fab/internal/config"
)

// Result is the canonical shortstat result. It holds only *measured* passes —
// the raw triple (Added/Deleted/Net), the optional Excluding pass, and the
// optional Tests pass. No derived `impl` field is stored here: the impl
// residual (total − tests) is computed at render time in the consumers so it
// cannot drift between the two diff passes.
type Result struct {
	Added     int
	Deleted   int
	Net       int
	Excluding *Pair
	Tests     *Pair
}

// Pair holds a single shortstat triple.
type Pair struct {
	Added   int
	Deleted int
	Net     int
}

var (
	insertionsRe = regexp.MustCompile(`(\d+) insertion`)
	deletionsRe  = regexp.MustCompile(`(\d+) deletion`)
)

// Compute runs `git diff --shortstat <base>...<head>` once unconditionally
// (the raw pass), a second time with `:(exclude)<pattern>` pathspec args when
// excludes is non-empty (the excluding pass), and a third time with the test
// include pathspecs PLUS the excludes when testPaths is non-empty (the test
// pass). The test pass counts test lines WITHIN the scaffolding-excluded
// universe — its pathspec combines the test includes with the same
// `:(exclude)<pattern>` args as the excluding pass — so a test fixture under
// an excluded path is not double-counted. All git invocations run in repoDir
// (via `cmd.Dir`) so callers operating from nested git repos (e.g.,
// submodules) compute diffs against the intended repository. Pass an empty
// repoDir to use the process cwd. On merge-base/git-diff failure it returns
// an error; callers decide whether to abort or skip.
func Compute(repoDir, base, head string, excludes, testPaths []string) (Result, error) {
	if base == "" {
		return Result{}, fmt.Errorf("base ref is empty (merge-base resolution likely failed upstream)")
	}
	if head == "" {
		head = "HEAD"
	}

	rawAdded, rawDeleted, err := runShortstat(repoDir, base, head, nil, nil)
	if err != nil {
		return Result{}, fmt.Errorf("git diff (raw): %w", err)
	}

	res := Result{
		Added:   rawAdded,
		Deleted: rawDeleted,
		Net:     rawAdded - rawDeleted,
	}

	if len(excludes) > 0 {
		exAdded, exDeleted, err := runShortstat(repoDir, base, head, nil, excludes)
		if err != nil {
			return Result{}, fmt.Errorf("git diff (excluding): %w", err)
		}
		res.Excluding = &Pair{
			Added:   exAdded,
			Deleted: exDeleted,
			Net:     exAdded - exDeleted,
		}
	}

	if len(testPaths) > 0 {
		tAdded, tDeleted, err := runShortstat(repoDir, base, head, testPaths, excludes)
		if err != nil {
			return Result{}, fmt.Errorf("git diff (tests): %w", err)
		}
		res.Tests = &Pair{
			Added:   tAdded,
			Deleted: tDeleted,
			Net:     tAdded - tDeleted,
		}
	}

	return res, nil
}

// ComputeForRepo loads `true_impact_exclude` and `test_paths` from fabRoot's
// config and delegates to Compute, pinning all git invocations to the repo
// root (`filepath.Dir(fabRoot)`). fabRoot points to the `fab/` directory.
func ComputeForRepo(fabRoot, base, head string) (Result, error) {
	cfg, err := config.Load(fabRoot)
	if err != nil {
		return Result{}, err
	}
	return Compute(filepath.Dir(fabRoot), base, head, cfg.TrueImpactExclude, cfg.TestPaths)
}

// ResolveBaseRef returns the remote-tracking ref to diff against for a change.
// Order: the per-change base (origin/<baseBranch>) when baseBranch is
// non-empty AND the ref resolves; else origin/HEAD's target when that target
// itself resolves (origin/HEAD can dangle after a default-branch rename or a
// stale fetch — an unverified target would skip the fallbacks and break
// MergeBase); else origin/main; else origin/master. Returns "" when nothing
// resolves — a vanished per-change base (dependency merged, branch deleted)
// falls through to the default chain (fail-open). All git invocations run
// pinned to repoDir (via cmd.Dir) so callers operating from nested git repos
// resolve against the intended repository. Pass an empty repoDir to use the
// process cwd.
func ResolveBaseRef(repoDir, baseBranch string) string {
	if ref := resolvePreferredBaseRef(repoDir, baseBranch); ref != "" {
		return ref
	}
	for _, ref := range []string{"origin/main", "origin/master"} {
		if refExists(repoDir, "refs/remotes/"+ref) {
			return ref
		}
	}
	return ""
}

// ResolveBaseBranch returns the recorded branch name when its origin ref
// resolves, or the repository's default branch otherwise.
func ResolveBaseBranch(repoDir, recorded string) string {
	if branch, ok := strings.CutPrefix(resolvePreferredBaseRef(repoDir, recorded), "origin/"); ok {
		return branch
	}
	if branch := ghDefaultBranch(repoDir); branch != "" {
		return branch
	}
	if refExists(repoDir, "refs/remotes/origin/main") {
		return "main"
	}
	return "master"
}

// ResolveDefaultBranch returns a plain branch name, using the verified origin
// HEAD target, the GitHub default branch, or main/master in that order.
func ResolveDefaultBranch(repoDir string) string {
	return ResolveBaseBranch(repoDir, "")
}

// resolvePreferredBaseRef checks the local rungs shared by both queries.
func resolvePreferredBaseRef(repoDir, baseBranch string) string {
	if baseBranch != "" {
		if ref := "origin/" + baseBranch; refExists(repoDir, "refs/remotes/"+ref) {
			return ref
		}
	}
	// Verify the exact symbolic target so a colliding tag can neither
	// obscure a valid remote ref nor stand in for a dangling one.
	head := trimLineEnding(gitOutput(repoDir, "symbolic-ref", "refs/remotes/origin/HEAD"))
	if strings.HasPrefix(head, "refs/remotes/origin/") && refExists(repoDir, head) {
		return strings.TrimPrefix(head, "refs/remotes/")
	}
	return ""
}

func ghDefaultBranch(repoDir string) string {
	cmd := exec.Command("gh", "repo", "view", "--json", "defaultBranchRef", "-q", ".defaultBranchRef.name")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return trimLineEnding(string(out))
}

func trimLineEnding(out string) string {
	if line, ok := strings.CutSuffix(out, "\r\n"); ok {
		return line
	}
	return strings.TrimSuffix(out, "\n")
}

// MergeBase returns the merge-base of HEAD against baseRef. For origin/
// shorthand from ResolveBaseRef, it verifies the exact ref and uses its OID.
func MergeBase(repoDir, baseRef string) (string, error) {
	if baseRef == "" {
		return "", fmt.Errorf("base ref is empty (no per-change base_branch and no origin/HEAD, origin/main, or origin/master resolved)")
	}
	gitBaseRef := baseRef
	if strings.HasPrefix(baseRef, "origin/") {
		fullRef := "refs/remotes/" + baseRef
		oid, err := gitOutputErr(repoDir, "show-ref", "--verify", "--hash", fullRef)
		if err != nil {
			return "", fmt.Errorf("git show-ref --verify --hash %s: %w", fullRef, err)
		}
		gitBaseRef = trimLineEnding(oid)
	}
	out, err := gitOutputErr(repoDir, "merge-base", gitBaseRef, "HEAD")
	if err != nil {
		return "", fmt.Errorf("git merge-base %s HEAD: %w", baseRef, err)
	}
	base := strings.TrimSpace(out)
	if base == "" {
		return "", fmt.Errorf("git merge-base %s HEAD produced no output", baseRef)
	}
	return base, nil
}

// refExists checks whether the exact, fully qualified ref exists.
func refExists(repoDir, ref string) bool {
	_, err := gitOutputErr(repoDir, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// gitOutput runs git pinned to repoDir and returns stdout verbatim (callers
// trim), or "" on any failure.
func gitOutput(repoDir string, args ...string) string {
	out, err := gitOutputErr(repoDir, args...)
	if err != nil {
		return ""
	}
	return out
}

// gitOutputErr runs git pinned to repoDir (empty repoDir ⇒ process cwd) and
// returns stdout verbatim.
func gitOutputErr(repoDir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if repoDir != "" {
		cmd.Dir = repoDir
	}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// runShortstat runs `git diff --shortstat <base>...<head>` with an optional
// pathspec built from includes and excludes. When includes is non-empty, each
// entry is passed as a `:(glob)<pattern>` magic pathspec (so `**` matches
// across directory boundaries — see the inline note below); otherwise `.` is
// used as the base path so the `:(exclude)` magic pathspecs apply against the
// whole tree. Each exclude is appended as a `:(exclude)<pattern>` magic
// pathspec. When both slices are empty, no `--` pathspec separator is emitted
// (the raw pass).
func runShortstat(repoDir, base, head string, includes, excludes []string) (int, int, error) {
	args := []string{"diff", "--shortstat", base + "..." + head}
	if len(includes) > 0 || len(excludes) > 0 {
		args = append(args, "--")
		if len(includes) > 0 {
			// Use the :(glob) magic pathspec so wildcards behave like
			// .gitignore-style globs (notably `**` matches across directory
			// boundaries, and `*` does NOT match `/`). Without it, a pattern
			// like `**/*_test.go` is interpreted literally and silently misses
			// root-level test files (`*` matching `/`), under-counting tests.
			for _, p := range includes {
				args = append(args, ":(glob)"+p)
			}
		} else {
			args = append(args, ".")
		}
		for _, p := range excludes {
			args = append(args, ":(exclude)"+p)
		}
	}
	cmd := exec.Command("git", args...)
	if repoDir != "" {
		cmd.Dir = repoDir
	}
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	added, deleted := parseShortstat(string(out))
	return added, deleted, nil
}

// parseShortstat extracts insertions/deletions from a git --shortstat line.
// Missing clauses default to zero (e.g., "1 file changed, 5 insertions(+)").
func parseShortstat(line string) (int, int) {
	added := 0
	deleted := 0
	if m := insertionsRe.FindStringSubmatch(line); m != nil {
		added, _ = strconv.Atoi(m[1])
	}
	if m := deletionsRe.FindStringSubmatch(line); m != nil {
		deleted, _ = strconv.Atoi(m[1])
	}
	return added, deleted
}
