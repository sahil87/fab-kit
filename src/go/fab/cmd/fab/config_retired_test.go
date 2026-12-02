package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// After F2 the agent registry rows are gone: the keys are unknown to every
// config verb and no `fab config explain` output mentions them.

func TestRetiredKeysAreUnknownToConfigVerbs(t *testing.T) {
	setupConfigRepo(t, "project:\n  name: test\n")
	for _, key := range []string{
		"agent.workers", "agent.session", "agent.preset", "agent.profiles",
		"agent.profiles.review.cli", "agent_presets", "clis", "clis.codex.interactive_command",
	} {
		t.Run("set "+key, func(t *testing.T) {
			_, stderr, code := runFabCLI(t, "config", "set", key, "codex")
			if code == 0 {
				t.Fatalf("`fab config set %s codex` must fail as an unknown key", key)
			}
			if !strings.Contains(stderr, "unknown config key") {
				t.Errorf("stderr = %q, want the unknown-key error", stderr)
			}
		})
		t.Run("set --system "+key, func(t *testing.T) {
			_, stderr, code := runFabCLI(t, "config", "set", "--system", key, "codex")
			if code == 0 || !strings.Contains(stderr, "unknown config key") {
				t.Errorf("`fab config set --system %s` = %d / %q, want the unknown-key failure", key, code, stderr)
			}
		})
	}
	for _, key := range []string{"agent_presets", "agent.workers", "clis"} {
		t.Run("explain "+key, func(t *testing.T) {
			_, stderr, code := runFabCLI(t, "config", "explain", key)
			if code == 0 || !strings.Contains(stderr, "unknown config key") {
				t.Errorf("`fab config explain %s` = %d / %q, want the unknown-key failure", key, code, stderr)
			}
		})
	}
}

func TestRetiredKeysAreAbsentFromTheReferenceAndTheFence(t *testing.T) {
	setupConfigRepo(t, "project:\n  name: test\n")
	for _, args := range [][]string{{"config", "explain"}, {"config", "explain", "--json"}} {
		out, _, code := runFabCLI(t, args...)
		if code != 0 {
			t.Fatalf("fab %v exit = %d", args, code)
		}
		for _, retired := range []string{"agent.session", "agent.workers", "agent.profiles", "agent_presets", "clis:", "FAB_AGENT_"} {
			if strings.Contains(out, retired) {
				t.Errorf("fab %v still documents retired key %q", args, retired)
			}
		}
		if !strings.Contains(out, "dispatch.mode") || !strings.Contains(out, "stage_hooks") {
			t.Errorf("fab %v lost the surviving keys", args)
		}
	}

	// A fresh upgrade writes a fence without the agent block.
	repo, _ := setupConfigRepo(t, "project:\n  name: test\n")
	if _, stderr, code := runFabCLI(t, "config", "upgrade"); code != 0 {
		t.Fatalf("upgrade exit = %d: %s", code, stderr)
	}
	b, err := os.ReadFile(filepath.Join(repo, "fab", "project", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, retired := range []string{"agent.session", "agent.workers", "agent_presets", "clis"} {
		if strings.Contains(string(b), retired) {
			t.Errorf("the regenerated fence still carries %q:\n%s", retired, b)
		}
	}
}

// TestNoKitSkillMentionsFabAgent is the acceptance guard for the
// `fab dispatch resolve` migration: `grep -rn "fab agent" src/kit/skills/`
// returns nothing, so no deployed skill can point an agent at the removed
// command.
func TestNoKitSkillMentionsFabAgent(t *testing.T) {
	skillsDir := findRepoFile(t, filepath.Join("src", "kit", "skills"))
	var hits []string
	err := filepath.Walk(skillsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "fab agent") {
				rel, _ := filepath.Rel(skillsDir, path)
				hits = append(hits, rel+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 0 {
		t.Errorf("src/kit/skills still mentions the removed `fab agent` (use `fab dispatch resolve`, or gig):\n  %s", strings.Join(hits, "\n  "))
	}
}
