package internal

// sync.go holds the Sync coordinator, its version guard, and the small
// step helpers the coordinator owns directly (repo-root resolution, direnv
// allow, project sync scripts). The mechanics it dispatches to live in
// sibling files: semver.go (version parsing/compare), prereqs.go (tool
// checks), scaffold.go (tree-walk + merge mini-engines), skills.go (agent
// skill deployment + legacy cleanup).

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// runSync indirects Sync for Init/Upgrade so tests can stub the sync step
// (full Sync needs git/yq/direnv/network). Same seam pattern as isBrewInstalled.
var runSync = Sync

// Sync performs the full workspace sync using the resolved kit directory.
// systemVersion is the embedded version of the fab-kit binary (feeds the
// version guard). kitVersion is the kit content version to sync; when empty
// (the plain `fab sync` path) it is read from fab/.fab-version.
// Init and Upgrade pass kitVersion explicitly so fab/.fab-version can be stamped
// only AFTER a successful sync (and so the guard compares the real binary
// version, not the kit version against itself).
// shimOnly runs steps 1-5 only; projectOnly runs step 6 only.
func Sync(systemVersion, kitVersion string, shimOnly, projectOnly bool) error {
	// Resolve the kit version from fab/.fab-version unless the caller provided it
	// (RequireManagedRepo → readFabVersion reads that plain-text sibling — the sole
	// source since 260708-j0qm). The managed-repo check is a fab/project/config.yaml
	// walk-up that does not depend on git, so it MUST gate before gitRepoRoot(): a
	// directory that is neither git-tracked nor fab-managed exits with ExitNotManaged
	// (3), the distinguishable "not a fab-managed repo" signal, rather than collapsing
	// to the git-root-resolution error's generic exit 1. This keeps `fab sync`
	// symmetric with `fab-kit migrations-status`, which has no git precondition
	// and already exits 3 in the same directory. Init/Upgrade pass kitVersion
	// explicitly (fab/.fab-version is not yet stamped), so they skip this check.
	fabVersion := kitVersion
	if fabVersion == "" {
		cfg, err := RequireManagedRepo()
		if err != nil {
			return err
		}
		fabVersion = cfg.FabVersion
	}

	// Resolve repo root via git. A managed repo without git context fails here
	// with a genuine error → exit 1 (R2: real failures are unchanged).
	repoRoot, err := gitRepoRoot()
	if err != nil {
		return fmt.Errorf("cannot determine repo root: %w", err)
	}

	fabDir := filepath.Join(repoRoot, "fab")

	kitDir, err := ResolveKitDir(fabVersion)
	if err != nil {
		return err
	}
	overrideActive := os.Getenv(KitPathEnv) != ""
	if overrideActive {
		fmt.Printf("kit: %s (%s override)\n", kitDir, KitPathEnv)
	}

	// Collected (non-aborting) deployment failure — sync continues its
	// remaining repair steps but MUST exit non-zero at the end.
	var deployErr error

	if !projectOnly {
		// Step 1: Prerequisites check
		if err := checkPrerequisites(); err != nil {
			return err
		}

		if !overrideActive {
			// Step 2: Version guard
			if err := versionGuard(fabVersion, systemVersion); err != nil {
				return err
			}

			// Step 3: Ensure cache
			fmt.Printf("Resolving kit v%s from cache...\n", fabVersion)
			if _, err := EnsureCached(fabVersion); err != nil {
				return err
			}
			kitDir = CachedKitDir(fabVersion)
		}

		// Share the Claude gate across scaffolding and skill deployment.
		claudeAvailable := agentAvailable("claude")

		// Step 4: Workspace scaffolding from the resolved kit.
		if err := scaffoldDirectories(repoRoot, fabDir, kitDir, fabVersion); err != nil {
			return fmt.Errorf("scaffolding failed: %w", err)
		}

		scaffoldDir := filepath.Join(kitDir, "scaffold")
		if dirExists(scaffoldDir) {
			if err := scaffoldTreeWalk(scaffoldDir, repoRoot, claudeAvailable); err != nil {
				return fmt.Errorf("scaffold tree-walk failed: %w", err)
			}
		}

		deployErr = deploySkills(repoRoot, kitDir, claudeAvailable)
		cleanRetiredUserOperatorSkills()

		// No hook registration: fab no longer produces agent-state, so the whole
		// `fab hook` command family (and hook sync) was removed. Settings-side
		// cleanup of any lingering `fab hook …` entries is handled by the
		// 2.13.6-to-2.14.0 migration, not by sync.

		if claudeAvailable {
			cleanLegacyAgents(repoRoot, kitDir)
		}

		// Step 5: Direnv allow
		runDirenvAllow(repoRoot)
	}

	if !shimOnly {
		// Step 6: Project-level sync scripts
		if err := runProjectSyncScripts(fabDir, repoRoot); err != nil {
			return err
		}
	}

	if deployErr != nil {
		return fmt.Errorf("skill deployment failed: %w", deployErr)
	}

	fmt.Println("Done.")
	return nil
}

// reexecEnvVar marks a process started by versionGuard's re-exec, so the
// guard re-execs at most once (loop guard).
const reexecEnvVar = "FAB_KIT_REEXEC"

// reexecFabKit replaces the current process with the fab-kit binary now on
// PATH, with the same argv tail and reexecEnvVar set to the installed version.
// It only returns on failure. The binary is resolved via PATH, never
// os.Executable(): brew's post-upgrade cleanup deletes the old Cellar dir the
// running binary lives in. Package var = test seam (same pattern as
// installedBinaryVersion / isBrewInstalled).
var reexecFabKit = func(installed string) error {
	bin, err := exec.LookPath("fab-kit")
	if err != nil {
		return fmt.Errorf("fab-kit not found on PATH: %w", err)
	}
	argv := append([]string{bin}, os.Args[1:]...)
	return syscall.Exec(bin, argv, reexecEnv(os.Environ(), installed))
}

// reexecEnv returns environ with exactly one reexecEnvVar entry, set to
// installed. syscall.Exec passes the slice through without de-duplication and
// Go's Getenv reads the first match, so an inherited entry (even an exported
// empty one) would shadow an appended marker and defeat the loop guard.
func reexecEnv(environ []string, installed string) []string {
	prefix := reexecEnvVar + "="
	env := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if !strings.HasPrefix(kv, prefix) {
			env = append(env, kv)
		}
	}
	return append(env, prefix+installed)
}

// versionGuard ensures fab_version <= system fab-kit version.
// If the system version is too old, attempts auto-update via Update() and
// then verifies POST-STATE: it re-checks the installed binary version on PATH
// instead of trusting Update's return value (which is nil on the brew
// release-lag no-op, and used to be nil on the not-brew path too).
//
// When the update landed (the binary on PATH is now new enough), the guard
// re-execs that binary with the same arguments, so a single invocation
// completes on the new code; the old process never runs another sync step.
// The re-exec happens at most once (reexecEnvVar). If it is skipped or fails,
// the guard returns "updated, re-run 'fab sync'". Every other trip returns
// actionable too-old instructions. It never continues the current sync on a
// binary known to be older than fab_version.
func versionGuard(fabVersion, systemVersion string) error {
	if systemVersion == "dev" {
		return nil // dev build, skip guard
	}
	if compareSemver(fabVersion, systemVersion) <= 0 {
		return nil // fab_version <= system version
	}

	fmt.Printf("Project needs v%s but system has v%s. Attempting update...\n", fabVersion, systemVersion)
	updateErr := Update(systemVersion, false)

	// Post-state check: what version is actually installed now?
	installed, verErr := installedBinaryVersion()
	if verErr == nil && compareSemver(fabVersion, installed) <= 0 {
		if os.Getenv(reexecEnvVar) == "" {
			fmt.Printf("Re-running with fab-kit v%s...\n", installed)
			BeforeExit()
			// Success replaces this process; reaching the next line means it failed.
			if err := reexecFabKit(installed); err != nil {
				fmt.Fprintf(os.Stderr, "WARN: cannot re-exec upgraded fab-kit: %v\n", err)
			}
		}
		return fmt.Errorf("fab-kit was updated to v%s — re-run 'fab sync'", installed)
	}

	manualHint := "update fab-kit manually (brew upgrade fab-kit, or reinstall: brew install sahil87/tap/fab-kit), then re-run 'fab sync'"
	if updateErr != nil {
		return fmt.Errorf("system fab-kit v%s is older than project fab_version %s and auto-update did not succeed (%v) — %s",
			systemVersion, fabVersion, updateErr, manualHint)
	}
	if verErr != nil {
		return fmt.Errorf("system fab-kit v%s is older than project fab_version %s and the installed version could not be verified after update (%v) — %s",
			systemVersion, fabVersion, verErr, manualHint)
	}
	return fmt.Errorf("installed fab-kit v%s is still older than project fab_version %s after update — the Homebrew tap may lag the release; %s",
		installed, fabVersion, manualHint)
}

// gitRepoRoot resolves the repo root via git rev-parse.
func gitRepoRoot() (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("not in a git repo: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// runDirenvAllow runs direnv allow if .envrc exists.
func runDirenvAllow(repoRoot string) {
	envrc := filepath.Join(repoRoot, ".envrc")
	if _, err := os.Stat(envrc); err == nil {
		cmd := exec.Command("direnv", "allow")
		cmd.Dir = repoRoot
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Run() // best-effort, don't fail sync on direnv issues
	}
}

// runProjectSyncScripts discovers and executes fab/sync/*.sh scripts.
func runProjectSyncScripts(fabDir, repoRoot string) error {
	syncDir := filepath.Join(fabDir, "sync")
	if !dirExists(syncDir) {
		return nil
	}

	entries, err := os.ReadDir(syncDir)
	if err != nil {
		return nil
	}

	var scripts []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".sh") {
			scripts = append(scripts, e.Name())
		}
	}
	sort.Strings(scripts)

	if len(scripts) > 0 {
		fmt.Println("Running project-level sync scripts...")
	}

	for _, script := range scripts {
		scriptPath := filepath.Join(syncDir, script)
		fmt.Printf("  -> %s\n", script)
		cmd := exec.Command("bash", scriptPath)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Dir = repoRoot
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("project sync script %s failed: %w", script, err)
		}
	}

	return nil
}
