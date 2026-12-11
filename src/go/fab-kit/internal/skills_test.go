package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListSkills(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "fab-new.md"), []byte("# New\n"), 0644)
	os.WriteFile(filepath.Join(dir, "_preamble.md"), []byte("# Preamble\n"), 0644)
	os.WriteFile(filepath.Join(dir, "fab-setup.md"), []byte("# Setup\n"), 0644)
	os.WriteFile(filepath.Join(dir, "README.txt"), []byte("Not a skill\n"), 0644)

	skills := listSkills(dir)
	if len(skills) != 3 {
		t.Errorf("expected 3 skills (.md files), got %d: %v", len(skills), skills)
	}
}

func TestAgentAvailable_FABAgentsOverride(t *testing.T) {
	t.Setenv("FAB_AGENTS", "claude codex")

	if !agentAvailable("claude") {
		t.Error("expected claude to be available via FAB_AGENTS")
	}
	if !agentAvailable("codex") {
		t.Error("expected codex to be available via FAB_AGENTS")
	}
	if agentAvailable("opencode") {
		t.Error("expected opencode to NOT be available when FAB_AGENTS is set without it")
	}

	t.Setenv("FAB_AGENTS", "opencode")
	if !agentAvailable("opencode") {
		t.Error("expected the gated OpenCode target to be available via FAB_AGENTS")
	}
}

// TestAgentAvailable_AnyCandidate pins the helper's any-match semantics for gated
// targets with more than one candidate.
func TestAgentAvailable_AnyCandidate(t *testing.T) {
	candidates := []string{"alpha", "beta", "gamma"}

	for _, only := range candidates {
		t.Setenv("FAB_AGENTS", only)
		if !agentAvailable(candidates...) {
			t.Errorf("with FAB_AGENTS=%q, any matching candidate must be available", only)
		}
	}

	t.Setenv("FAB_AGENTS", "claude opencode")
	if agentAvailable(candidates...) {
		t.Error("with no matching candidate declared, the target must be unavailable")
	}
}

// TestMissingCLIs pins skip-message wording for single- and multi-candidate
// gated targets.
func TestMissingCLIs(t *testing.T) {
	if got, want := missingCLIs([]string{"claude"}), "claude not found in PATH"; got != want {
		t.Errorf("missingCLIs(single) = %q, want %q — a one-candidate target reads oddly as \"none of\"", got, want)
	}

	got := missingCLIs([]string{"codex", "agy", "kimi"})
	if want := "none of codex, agy, kimi found in PATH"; got != want {
		t.Errorf("missingCLIs(generic) = %q, want %q", got, want)
	}
	for _, cli := range []string{"codex", "agy", "kimi"} {
		if !strings.Contains(got, cli) {
			t.Errorf("the generic target's skip message %q must name candidate %q", got, cli)
		}
	}
}

// TestDeploySkills_GenericDirForNonCodexCLI pins the one-target-per-skill-set
// invariant: the generic directory deploys without creating per-brand copies.
func TestDeploySkills_GenericDirForNonCodexCLI(t *testing.T) {
	for _, cli := range []string{"agy", "kimi"} {
		t.Run(cli, func(t *testing.T) {
			kitDir := t.TempDir()
			os.MkdirAll(filepath.Join(kitDir, "skills"), 0755)
			os.WriteFile(filepath.Join(kitDir, "skills", "fab-new.md"), []byte("# New\n"), 0644)

			repoRoot := t.TempDir()
			t.Setenv("FAB_AGENTS", cli)
			if err := deploySkills(repoRoot, kitDir, agentAvailable("claude")); err != nil {
				t.Fatalf("deploySkills: %v", err)
			}

			if _, err := os.Stat(filepath.Join(repoRoot, ".agents", "skills", "fab-new", "SKILL.md")); err != nil {
				t.Errorf("%s must deploy to the generic .agents/skills directory: %v", cli, err)
			}
			if _, err := os.Stat(filepath.Join(repoRoot, ".claude")); !os.IsNotExist(err) {
				t.Errorf("Claude Code target must not deploy without claude: %v", err)
			}
			// No per-brand directory for any of the generic-dir CLIs — one target
			// per skill set is what makes duplicate discovery impossible.
			for _, brandDir := range []string{".gemini", ".agy", ".kimi", ".codex"} {
				if _, err := os.Stat(filepath.Join(repoRoot, brandDir)); !os.IsNotExist(err) {
					t.Errorf("%s must not be created — %s reads .agents/skills natively", brandDir, cli)
				}
			}
		})
	}
}

func TestDeploySkills_AlwaysOnTargetWithNoCLIs(t *testing.T) {
	kitDir := t.TempDir()
	os.MkdirAll(filepath.Join(kitDir, "skills"), 0755)
	os.WriteFile(filepath.Join(kitDir, "skills", "fab-new.md"), []byte("# New\n"), 0644)

	repoRoot := t.TempDir()
	t.Setenv("FAB_AGENTS", "foreign-agent")

	var err error
	out := captureStdout(t, func() {
		err = deploySkills(repoRoot, kitDir, agentAvailable("claude"))
	})
	if err != nil {
		t.Fatalf("deploySkills: %v", err)
	}
	for _, target := range []string{
		filepath.Join(repoRoot, ".agents", "skills", "fab-new", "SKILL.md"),
	} {
		if _, err := os.Stat(target); err != nil {
			t.Errorf("always-on target was not deployed: %s: %v", target, err)
		}
	}
	if _, err := os.Stat(filepath.Join(repoRoot, ".opencode", "commands")); !os.IsNotExist(err) {
		t.Errorf("gated OpenCode target must not deploy without opencode: %v", err)
	}
	if !strings.Contains(out, "Skipping OpenCode: opencode not found in PATH") {
		t.Errorf("expected gated-target skip message, got:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(repoRoot, ".claude")); !os.IsNotExist(err) {
		t.Errorf("gated Claude target must not deploy without claude: %v", err)
	}
	if !strings.Contains(out, "Skipping Claude Code: claude not found in PATH") {
		t.Errorf("expected Claude skip message, got: %s", out)
	}
	if strings.Contains(out, "Warning:") {
		t.Errorf("no global warning should follow successful always-on deployments, got:\n%s", out)
	}
}

func TestDeploySkills_PrunesRemovedFabOperator(t *testing.T) {
	kitDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(kitDir, "skills"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kitDir, "skills", "fab-new.md"), []byte("# New\n"), 0644); err != nil {
		t.Fatal(err)
	}

	repoRoot := t.TempDir()
	t.Setenv("FAB_AGENTS", "claude")
	for _, baseDir := range []string{
		filepath.Join(repoRoot, ".agents", "skills"),
		filepath.Join(repoRoot, ".claude", "skills"),
	} {
		for _, skill := range []string{"fab-new", "fab-operator"} {
			if err := os.MkdirAll(filepath.Join(baseDir, skill), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(baseDir, skill, "SKILL.md"), []byte("# deployed\n"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := writeSkillManifest(baseDir, "directory", []string{"fab-new", "fab-operator"}); err != nil {
			t.Fatal(err)
		}
	}

	captureStdout(t, func() {
		if err := deploySkills(repoRoot, kitDir, true); err != nil {
			t.Errorf("deploySkills: %v", err)
		}
	})
	for _, baseDir := range []string{
		filepath.Join(repoRoot, ".agents", "skills"),
		filepath.Join(repoRoot, ".claude", "skills"),
	} {
		if _, err := os.Stat(filepath.Join(baseDir, "fab-operator")); !os.IsNotExist(err) {
			t.Errorf("removed kit skill was not pruned from %s: %v", baseDir, err)
		}
		if _, err := os.Stat(filepath.Join(baseDir, "fab-new", "SKILL.md")); err != nil {
			t.Errorf("retained kit skill missing from %s: %v", baseDir, err)
		}
	}
}

// TestCleanStaleSkills_Directory: pruning is scoped to the previous manifest —
// an entry is removed only when fab recorded it (in prev) AND the kit dropped
// it. A user-added directory fab never recorded must survive, and a manifest
// entry with no on-disk directory is a silent no-op.
func TestCleanStaleSkills_Directory(t *testing.T) {
	baseDir := t.TempDir()
	repoRoot := filepath.Dir(baseDir)

	// On disk: fab-new (still in kit), fab-old (kit dropped it), my-team-skill (user's).
	os.MkdirAll(filepath.Join(baseDir, "fab-new"), 0755)
	os.WriteFile(filepath.Join(baseDir, "fab-new", "SKILL.md"), []byte("# New\n"), 0644)
	os.MkdirAll(filepath.Join(baseDir, "fab-old"), 0755)
	os.WriteFile(filepath.Join(baseDir, "fab-old", "SKILL.md"), []byte("# Old\n"), 0644)
	os.MkdirAll(filepath.Join(baseDir, "my-team-skill"), 0755)

	// Previous manifest recorded fab-new, fab-old, and gone-skill (no dir on disk).
	prev := map[string]bool{"fab-new": true, "fab-old": true, "gone-skill": true}
	skills := []string{"fab-new"}
	cleanStaleSkills(baseDir, "directory", prev, skills, true, repoRoot)

	if _, err := os.Stat(filepath.Join(baseDir, "fab-old")); !os.IsNotExist(err) {
		t.Error("expected fab-old (previously manifested, dropped from kit) to be removed")
	}
	if _, err := os.Stat(filepath.Join(baseDir, "fab-new", "SKILL.md")); err != nil {
		t.Error("expected fab-new skill to still exist")
	}
	if _, err := os.Stat(filepath.Join(baseDir, "my-team-skill")); err != nil {
		t.Error("user-added directory fab never manifested must NOT be removed")
	}
}

// TestCleanStaleSkills_Flat: same manifest scoping for the flat format —
// a user's .md that fab never recorded must survive.
func TestCleanStaleSkills_Flat(t *testing.T) {
	baseDir := t.TempDir()
	repoRoot := filepath.Dir(baseDir)

	os.WriteFile(filepath.Join(baseDir, "fab-new.md"), []byte("# New\n"), 0644)
	os.WriteFile(filepath.Join(baseDir, "old-skill.md"), []byte("# Old\n"), 0644)
	os.WriteFile(filepath.Join(baseDir, "mine.md"), []byte("# Mine\n"), 0644)

	prev := map[string]bool{"fab-new": true, "old-skill": true, "gone": true}
	skills := []string{"fab-new"}
	cleanStaleSkills(baseDir, "flat", prev, skills, true, repoRoot)

	if _, err := os.Stat(filepath.Join(baseDir, "old-skill.md")); !os.IsNotExist(err) {
		t.Error("expected old-skill.md (previously manifested, dropped from kit) to be removed")
	}
	if _, err := os.Stat(filepath.Join(baseDir, "fab-new.md")); err != nil {
		t.Error("expected fab-new.md to still exist")
	}
	if _, err := os.Stat(filepath.Join(baseDir, "mine.md")); err != nil {
		t.Error("user-added mine.md fab never manifested must NOT be removed")
	}
}

// TestCleanStaleSkills_NoManifestPrunesNothing: without a manifest fab has no
// ownership record, so NOTHING is pruned — and when the directory held a
// non-kit entry, exactly one note is printed instead.
func TestCleanStaleSkills_NoManifestPrunesNothing(t *testing.T) {
	baseDir := t.TempDir()
	repoRoot := filepath.Dir(baseDir)
	os.MkdirAll(filepath.Join(baseDir, "fab-new"), 0755)
	os.MkdirAll(filepath.Join(baseDir, "unknown"), 0755)

	var noteCount int
	out := captureStdout(t, func() {
		cleanStaleSkills(baseDir, "directory", nil, []string{"fab-new"}, false, repoRoot)
	})
	noteCount = strings.Count(out, "has no fab manifest yet")
	if noteCount != 1 {
		t.Errorf("expected the no-manifest note exactly once, got %d in:\n%s", noteCount, out)
	}
	if _, err := os.Stat(filepath.Join(baseDir, "unknown")); err != nil {
		t.Error("no-manifest run must prune nothing — unknown/ must survive")
	}
}

// TestCleanStaleSkills_NoManifestKitOnlyDirPrintsNothing: an all-kit directory
// has nothing to warn about — no note on every fresh checkout.
func TestCleanStaleSkills_NoManifestKitOnlyDirPrintsNothing(t *testing.T) {
	baseDir := t.TempDir()
	repoRoot := filepath.Dir(baseDir)
	os.MkdirAll(filepath.Join(baseDir, "fab-new"), 0755)

	out := captureStdout(t, func() {
		cleanStaleSkills(baseDir, "directory", nil, []string{"fab-new"}, false, repoRoot)
	})
	if strings.Contains(out, "no fab manifest") {
		t.Errorf("kit-only directory must not print the note, got:\n%s", out)
	}
}

// TestCleanStaleSkills_NoManifestCrossShapeEntryPrintsNote: a non-kit entry of
// the wrong shape for the target (a directory in a flat target, a file in a
// directory target) still means the directory isn't kit-only — the note must
// print for it too.
func TestCleanStaleSkills_NoManifestCrossShapeEntryPrintsNote(t *testing.T) {
	t.Run("stray directory in flat target", func(t *testing.T) {
		baseDir := t.TempDir()
		repoRoot := filepath.Dir(baseDir)
		os.WriteFile(filepath.Join(baseDir, "fab-new.md"), []byte("# New\n"), 0644)
		os.MkdirAll(filepath.Join(baseDir, "scratch"), 0755)

		out := captureStdout(t, func() {
			cleanStaleSkills(baseDir, "flat", nil, []string{"fab-new"}, false, repoRoot)
		})
		if !strings.Contains(out, "no fab manifest") {
			t.Errorf("stray directory in a flat target must trigger the note, got:\n%s", out)
		}
	})

	t.Run("stray file in directory target", func(t *testing.T) {
		baseDir := t.TempDir()
		repoRoot := filepath.Dir(baseDir)
		os.MkdirAll(filepath.Join(baseDir, "fab-new"), 0755)
		os.WriteFile(filepath.Join(baseDir, "notes.txt"), []byte("mine\n"), 0644)

		out := captureStdout(t, func() {
			cleanStaleSkills(baseDir, "directory", nil, []string{"fab-new"}, false, repoRoot)
		})
		if !strings.Contains(out, "no fab manifest") {
			t.Errorf("stray file in a directory target must trigger the note, got:\n%s", out)
		}
	})
}

// TestWriteReadSkillManifest_RoundTrip: the manifest is byte-stable, anchored
// per format, self-ignoring, and parses back to exactly the deployed set.
func TestWriteReadSkillManifest_RoundTrip(t *testing.T) {
	for _, tc := range []struct {
		format   string
		deployed []string
		want     string
	}{
		{"directory", []string{"_preamble", "fab-new"},
			manifestHeaderSkills + "/.gitignore\n/_preamble/\n/fab-new/\n"},
		{"flat", []string{"_preamble", "fab-new"},
			manifestHeaderCmds + "/.gitignore\n/_preamble.md\n/fab-new.md\n"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			baseDir := t.TempDir()
			if err := writeSkillManifest(baseDir, tc.format, tc.deployed); err != nil {
				t.Fatalf("writeSkillManifest: %v", err)
			}
			data, err := os.ReadFile(filepath.Join(baseDir, ".gitignore"))
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != tc.want {
				t.Errorf("manifest content mismatch:\n--- want ---\n%s\n--- got ---\n%s", tc.want, data)
			}
			// Byte-stable: a second write with the same list is identical.
			if err := writeSkillManifest(baseDir, tc.format, tc.deployed); err != nil {
				t.Fatal(err)
			}
			data2, _ := os.ReadFile(filepath.Join(baseDir, ".gitignore"))
			if string(data2) != string(data) {
				t.Error("manifest must be byte-stable across two writes")
			}
			// Round-trip: parses back to exactly the deployed set.
			owned, had := readSkillManifest(baseDir, tc.format)
			if !had {
				t.Fatal("readSkillManifest must report the manifest exists")
			}
			if len(owned) != len(tc.deployed) {
				t.Fatalf("owned set %v, want %v", owned, tc.deployed)
			}
			for _, name := range tc.deployed {
				if !owned[name] {
					t.Errorf("owned set missing %q: %v", name, owned)
				}
			}
			if owned[".gitignore"] {
				t.Error("the self-entry must not parse as an owned skill")
			}
		})
	}
}

// TestReadSkillManifest_CorruptLinesSkipped: unparseable lines are skipped,
// not fatal; a missing manifest reports had=false.
func TestReadSkillManifest_CorruptLinesSkipped(t *testing.T) {
	baseDir := t.TempDir()
	content := manifestHeaderSkills + "# comment\n/.gitignore\n/fab-new/\nno-anchor\n/\n\n/\n"
	os.WriteFile(filepath.Join(baseDir, ".gitignore"), []byte(content), 0644)

	owned, had := readSkillManifest(baseDir, "directory")
	if !had {
		t.Fatal("manifest exists — had must be true")
	}
	if len(owned) != 1 || !owned["fab-new"] {
		t.Errorf("corrupt lines must be skipped, owned = %v", owned)
	}

	_, had = readSkillManifest(filepath.Join(t.TempDir(), "nope"), "directory")
	if had {
		t.Error("missing manifest must report had=false")
	}
}

// TestReadSkillManifest_UserGitignoreNotManifest: a .gitignore without the
// generated header is the user's own file, not fab's ownership record —
// it must report had=false so its entries never scope pruning.
func TestReadSkillManifest_UserGitignoreNotManifest(t *testing.T) {
	for _, format := range []string{"directory", "flat"} {
		t.Run(format, func(t *testing.T) {
			baseDir := t.TempDir()
			os.WriteFile(filepath.Join(baseDir, ".gitignore"), []byte("/my-stuff/\n*.log\n"), 0644)

			owned, had := readSkillManifest(baseDir, format)
			if had {
				t.Error("a .gitignore without the generated header is not fab's manifest — had must be false")
			}
			if len(owned) != 0 {
				t.Errorf("user entries must not parse as owned skills, owned = %v", owned)
			}
		})
	}
}

// TestWriteSkillManifest_FailurePropagates: a failed manifest write surfaces
// as an error (jznd fail-loud contract — Sync must exit non-zero).
func TestWriteSkillManifest_FailurePropagates(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	baseDir := t.TempDir()
	roDir(t, baseDir)
	if err := writeSkillManifest(baseDir, "flat", []string{"fab-new"}); err == nil {
		t.Fatal("expected a manifest write failure to propagate as an error")
	}
}

// roDir makes dir read-only for the duration of the test.
func roDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0755) })
}

func TestSyncAgentSkills_CopyWriteFailureCounted(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	skillsDir := t.TempDir()
	os.WriteFile(filepath.Join(skillsDir, "fab-new.md"), []byte("# New\n"), 0644)

	baseDir := filepath.Join(t.TempDir(), "commands")
	os.MkdirAll(baseDir, 0755)
	roDir(t, baseDir) // flat copy into read-only dir fails

	agent := agentConfig{Label: "Test", BaseDir: baseDir, Format: "flat", Mode: "copy"}
	_, err := syncAgentSkills(agent, []string{"fab-new"}, skillsDir)
	if err == nil {
		t.Fatal("expected write failure to surface as an error (was silently counted as created)")
	}
	if !strings.Contains(err.Error(), "failed") {
		t.Errorf("expected failure count in error, got: %v", err)
	}
}

func TestSyncAgentSkills_FailedReplaceDoesNotWriteThroughSymlink(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	skillsDir := t.TempDir()
	os.WriteFile(filepath.Join(skillsDir, "fab-new.md"), []byte("# New\n"), 0644)

	// dest is a symlink pointing at a cache file; its directory is read-only
	// so the replace's os.Remove fails. WriteFile must not follow the
	// leftover symlink and modify its target.
	target := filepath.Join(t.TempDir(), "cached.md")
	os.WriteFile(target, []byte("# Cached\n"), 0644)
	baseDir := filepath.Join(t.TempDir(), "commands")
	os.MkdirAll(baseDir, 0755)
	if err := os.Symlink(target, filepath.Join(baseDir, "fab-new.md")); err != nil {
		t.Fatal(err)
	}
	roDir(t, baseDir)

	agent := agentConfig{Label: "Test", BaseDir: baseDir, Format: "flat", Mode: "copy"}
	_, err := syncAgentSkills(agent, []string{"fab-new"}, skillsDir)
	if err == nil {
		t.Fatal("expected the failed replace to surface as an error")
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != "# Cached\n" {
		t.Errorf("symlink target was modified (write-through): %q", string(got))
	}
}

func TestSyncAgentSkills_SymlinkFailureCounted(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	skillsDir := t.TempDir()
	os.WriteFile(filepath.Join(skillsDir, "fab-new.md"), []byte("# New\n"), 0644)

	baseDir := filepath.Join(t.TempDir(), "commands")
	os.MkdirAll(baseDir, 0755)
	roDir(t, baseDir)

	agent := agentConfig{Label: "Test", BaseDir: baseDir, Format: "flat", Mode: "symlink"}
	_, err := syncAgentSkills(agent, []string{"fab-new"}, skillsDir)
	if err == nil {
		t.Fatal("expected symlink failure to surface as an error")
	}
}

func TestSyncAgentSkills_UnreadableSourceCounted(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	skillsDir := t.TempDir()
	src := filepath.Join(skillsDir, "fab-new.md")
	os.WriteFile(src, []byte("# New\n"), 0644)
	os.Chmod(src, 0000)
	t.Cleanup(func() { os.Chmod(src, 0644) })

	baseDir := filepath.Join(t.TempDir(), "skills")
	agent := agentConfig{Label: "Test", BaseDir: baseDir, Format: "flat", Mode: "copy"}
	_, err := syncAgentSkills(agent, []string{"fab-new"}, skillsDir)
	if err == nil {
		t.Fatal("expected unreadable source to be counted as a failure (was a silent continue)")
	}
}

func TestSyncAgentSkills_BaseDirCreationFailure(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	skillsDir := t.TempDir()
	os.WriteFile(filepath.Join(skillsDir, "fab-new.md"), []byte("# New\n"), 0644)

	parent := t.TempDir()
	roDir(t, parent)
	agent := agentConfig{Label: "Test", BaseDir: filepath.Join(parent, "skills"), Format: "flat", Mode: "copy"}
	_, err := syncAgentSkills(agent, []string{"fab-new"}, skillsDir)
	if err == nil {
		t.Fatal("expected BaseDir MkdirAll failure to surface as an error")
	}
}

func TestDeploySkills_PropagatesAgentFailure(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	kitDir := t.TempDir()
	os.MkdirAll(filepath.Join(kitDir, "skills"), 0755)
	os.WriteFile(filepath.Join(kitDir, "skills", "fab-new.md"), []byte("# New\n"), 0644)

	repoRoot := t.TempDir()
	// .claude exists read-only so the enabled Claude Code target fails.
	claudeDir := filepath.Join(repoRoot, ".claude")
	os.MkdirAll(claudeDir, 0755)
	roDir(t, claudeDir)

	t.Setenv("FAB_AGENTS", "claude")
	err := deploySkills(repoRoot, kitDir, agentAvailable("claude"))
	if err == nil {
		t.Fatal("expected deploySkills to propagate the agent deployment failure (Sync must exit non-zero)")
	}
}

const fabGeneratedUserOperatorSkill = `---
name: fab-operator
description: "Coordinate fab agents."
---

# /fab-operator

> Generated by ` + "`fab sync`" + ` — do not edit.
`

func writeUserOperatorSkill(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCleanRetiredUserOperatorSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tier := range []string{".agents", ".claude"} {
		writeUserOperatorSkill(t, filepath.Join(home, tier, "skills", "fab-operator", "SKILL.md"), fabGeneratedUserOperatorSkill)
	}
	extra := filepath.Join(home, ".claude", "skills", "fab-operator", "notes.md")
	writeUserOperatorSkill(t, extra, "keep me\n")

	out := captureStdout(t, cleanRetiredUserOperatorSkills)
	if got := strings.Count(out, "User-level skill (fab-operator): removed (retired)"); got != 2 {
		t.Errorf("removed tally count = %d, want 2; output:\n%s", got, out)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "fab-operator")); !os.IsNotExist(err) {
		t.Errorf("empty .agents skill directory was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "fab-operator", "SKILL.md")); !os.IsNotExist(err) {
		t.Errorf("generated .claude skill was not removed: %v", err)
	}
	if data, err := os.ReadFile(extra); err != nil || string(data) != "keep me\n" {
		t.Errorf("non-empty directory content changed: %q, %v", data, err)
	}
}

func TestCleanRetiredUserOperatorSkills_PreservesForeignFilesAndSymlinks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	foreign := filepath.Join(home, ".agents", "skills", "fab-operator", "SKILL.md")
	writeUserOperatorSkill(t, foreign, "---\nname: fab-operator\n---\n# user-authored\n")

	target := filepath.Join(home, "target.md")
	writeUserOperatorSkill(t, target, fabGeneratedUserOperatorSkill)
	link := filepath.Join(home, ".claude", "skills", "fab-operator", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	cleanRetiredUserOperatorSkills()
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "---\nname: fab-operator\n---\n# user-authored\n" {
		t.Errorf("foreign file changed: %q, %v", data, err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("symlink was not preserved: %v, %v", info, err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != fabGeneratedUserOperatorSkill {
		t.Errorf("symlink target changed: %q, %v", data, err)
	}
}

func TestCleanRetiredUserOperatorSkills_RemovalFailureOnlyWarns(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".agents", "skills", "fab-operator", "SKILL.md")
	writeUserOperatorSkill(t, path, fabGeneratedUserOperatorSkill)
	roDir(t, filepath.Dir(path))

	stderr := captureStderr(t, cleanRetiredUserOperatorSkills)
	if !strings.Contains(stderr, "WARN: User-level skill (fab-operator): cannot remove") {
		t.Errorf("expected a removal warning, got:\n%s", stderr)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("failed cleanup must leave the file in place: %v", err)
	}
}

// newIgnoreOverrideKit returns a kit dir holding the given skills (fab-new
// alone when none are given), for the ignore-override deploy tests.
func newIgnoreOverrideKit(t *testing.T, skills ...string) string {
	t.Helper()
	if len(skills) == 0 {
		skills = []string{"fab-new"}
	}
	kitDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(kitDir, "skills"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range skills {
		if err := os.WriteFile(filepath.Join(kitDir, "skills", name+".md"), []byte("# "+name+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return kitDir
}

// TestDeploySkills_AgentsDirIgnoreOverride: the .agents/skills target gets a
// generated .ignore that re-includes everything (so CLIs like Pi that honor
// in-directory ignore files still see the skills), the manifest git-ignores
// it, the run is byte-stable, and other targets get no .ignore.
func TestDeploySkills_AgentsDirIgnoreOverride(t *testing.T) {
	kitDir := newIgnoreOverrideKit(t)
	repoRoot := t.TempDir()
	t.Setenv("FAB_AGENTS", "claude")

	for i := 0; i < 2; i++ {
		captureStdout(t, func() {
			if err := deploySkills(repoRoot, kitDir, true); err != nil {
				t.Errorf("deploySkills: %v", err)
			}
		})
	}

	agentsDir := filepath.Join(repoRoot, ".agents", "skills")
	data, err := os.ReadFile(filepath.Join(agentsDir, ".ignore"))
	if err != nil {
		t.Fatalf(".agents/skills/.ignore not written: %v", err)
	}
	if want := ignoreOverrideHeader + "!*\n!*/\n"; string(data) != want {
		t.Errorf(".ignore content mismatch (a helper-free kit lists no helpers):\n%s", data)
	}
	for _, rule := range []string{"\n!*\n", "\n!*/\n"} {
		if !strings.Contains(string(data), rule) {
			t.Errorf(".ignore missing re-include rule %q", strings.TrimSpace(rule))
		}
	}

	manifest, _ := os.ReadFile(filepath.Join(agentsDir, ".gitignore"))
	want := manifestHeaderSkills + "/.gitignore\n/.ignore\n/fab-new/\n"
	if string(manifest) != want {
		t.Errorf("manifest mismatch:\n--- want ---\n%s\n--- got ---\n%s", want, manifest)
	}
	owned, _ := readSkillManifest(agentsDir, "directory")
	if len(owned) != 1 || !owned["fab-new"] {
		t.Errorf("the /.ignore entry must not parse as an owned skill, owned = %v", owned)
	}

	claudeDir := filepath.Join(repoRoot, ".claude", "skills")
	if _, err := os.Stat(filepath.Join(claudeDir, ".ignore")); !os.IsNotExist(err) {
		t.Errorf(".claude/skills must not get an ignore override: %v", err)
	}
}

// TestDeploySkills_UserIgnorePreserved: a pre-existing .ignore without the
// generated marker belongs to the user — sync leaves it byte-for-byte and the
// manifest does not git-ignore it.
func TestDeploySkills_UserIgnorePreserved(t *testing.T) {
	kitDir := newIgnoreOverrideKit(t, "_preamble", "fab-new")
	repoRoot := t.TempDir()
	agentsDir := filepath.Join(repoRoot, ".agents", "skills")
	if err := os.MkdirAll(agentsDir, 0755); err != nil {
		t.Fatal(err)
	}
	userIgnore := "scratch/\n"
	if err := os.WriteFile(filepath.Join(agentsDir, ".ignore"), []byte(userIgnore), 0644); err != nil {
		t.Fatal(err)
	}

	captureStdout(t, func() {
		if err := deploySkills(repoRoot, kitDir, false); err != nil {
			t.Errorf("deploySkills: %v", err)
		}
	})

	data, _ := os.ReadFile(filepath.Join(agentsDir, ".ignore"))
	if string(data) != userIgnore {
		t.Errorf("user .ignore was modified:\n%s", data)
	}
	manifest, _ := os.ReadFile(filepath.Join(agentsDir, ".gitignore"))
	if strings.Contains(string(manifest), "/.ignore") {
		t.Errorf("manifest must not git-ignore a user-owned .ignore:\n%s", manifest)
	}
}

// TestCleanStaleSkills_NoManifestIgnoresOverrideFile: fab's own .ignore is
// not a stray user entry — a kit-only directory holding it prints no note.
func TestCleanStaleSkills_NoManifestIgnoresOverrideFile(t *testing.T) {
	baseDir := t.TempDir()
	os.MkdirAll(filepath.Join(baseDir, "fab-new"), 0755)
	os.WriteFile(filepath.Join(baseDir, ".ignore"), []byte(renderIgnoreOverride([]string{"fab-new"})), 0644)

	out := captureStdout(t, func() {
		cleanStaleSkills(baseDir, "directory", nil, []string{"fab-new"}, false, filepath.Dir(baseDir))
	})
	if strings.Contains(out, "no fab manifest") {
		t.Errorf("fab's .ignore must not trigger the no-manifest note, got:\n%s", out)
	}
}

// TestDeploySkills_IgnoreOverrideHidesKitHelpers: after the `!*` / `!*/`
// re-include lines, the generated .ignore lists each deployed `_` kit helper
// (in kit-list order) so scanners like Pi skip them; non-helper skills and a
// user's own `_` skill are never listed, the bytes are stable across syncs,
// the manifest is unchanged, and a 2.34.0-format generated .ignore (marker,
// no helper lines) is upgraded.
func TestDeploySkills_IgnoreOverrideHidesKitHelpers(t *testing.T) {
	kitDir := newIgnoreOverrideKit(t, "_preamble", "_srad", "fab-new")
	repoRoot := t.TempDir()
	agentsDir := filepath.Join(repoRoot, ".agents", "skills")
	if err := os.MkdirAll(filepath.Join(agentsDir, "_mine"), 0755); err != nil {
		t.Fatal(err)
	}
	oldFormat := generatedMarker + " — re-includes the skills .gitignore lists. Do not edit.\n!*\n!*/\n"
	if err := os.WriteFile(filepath.Join(agentsDir, ".ignore"), []byte(oldFormat), 0644); err != nil {
		t.Fatal(err)
	}

	want := ignoreOverrideHeader + "!*\n!*/\n/_preamble/\n/_srad/\n"
	for i := 0; i < 2; i++ {
		captureStdout(t, func() {
			if err := deploySkills(repoRoot, kitDir, false); err != nil {
				t.Errorf("deploySkills: %v", err)
			}
		})
		data, err := os.ReadFile(filepath.Join(agentsDir, ".ignore"))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Errorf("sync %d: .ignore mismatch:\n--- want ---\n%s\n--- got ---\n%s", i+1, want, data)
		}
	}

	manifest, _ := os.ReadFile(filepath.Join(agentsDir, ".gitignore"))
	wantManifest := manifestHeaderSkills + "/.gitignore\n/.ignore\n/_preamble/\n/_srad/\n/fab-new/\n"
	if string(manifest) != wantManifest {
		t.Errorf("manifest mismatch:\n--- want ---\n%s\n--- got ---\n%s", wantManifest, manifest)
	}
}

// TestRenderIgnoreOverride: an empty or helper-free list renders the header
// and re-include lines only; helper entries follow the input order and come
// after the negations.
func TestRenderIgnoreOverride(t *testing.T) {
	base := ignoreOverrideHeader + "!*\n!*/\n"
	for _, tc := range []struct {
		deployed []string
		want     string
	}{
		{nil, base},
		{[]string{"fab-new", "git-pr"}, base},
		{[]string{"_srad", "fab-new", "_cli-fab-docs", "_cli-fab"}, base + "/_srad/\n/_cli-fab-docs/\n/_cli-fab/\n"},
	} {
		if got := renderIgnoreOverride(tc.deployed); got != tc.want {
			t.Errorf("renderIgnoreOverride(%v):\n--- want ---\n%s\n--- got ---\n%s", tc.deployed, tc.want, got)
		}
	}
	if !strings.HasPrefix(base, generatedMarker) {
		t.Error("the header must start with the generated marker, or the ownership check stops recognizing fab's file")
	}
}
