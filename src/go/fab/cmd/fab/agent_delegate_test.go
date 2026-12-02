package main

import (
	"bytes"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// runAgentSub executes `fab agent <args>` (presets/models subcommands) and
// returns stdout, stderr and the error.
func runAgentSub(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	return runAgentCapture(t, args...)
}

func TestAgentPresets_DelegatesToGigPresetLs(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	const body = `{"schema":1,"result":[{"name":"claude","source":"shipped"}]}` + "\n"
	fake.Raw(t, "preset-ls", body, "gig: a note\n", 0)

	stdout, stderr, err := runAgentSub(t, "presets", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != body {
		t.Errorf("stdout = %q, want gig's output unchanged %q", stdout, body)
	}
	if !strings.Contains(stderr, "fab: agent presets now live in gig — use `gig preset ls`") {
		t.Errorf("stderr = %q, want the pointer notice", stderr)
	}
	if !strings.Contains(stderr, "gig: a note") {
		t.Errorf("stderr = %q, want gig's own stderr passed through", stderr)
	}
	var last []string
	for _, c := range fake.Calls(t) {
		last = c.Argv
	}
	if want := []string{"preset", "ls", "--json"}; !reflect.DeepEqual(last, want) {
		t.Errorf("gig argv = %q, want %q", last, want)
	}
}

func TestAgentPresets_TableFormIsNotJSON(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.Raw(t, "preset-ls", "NAME  SOURCE\nclaude  shipped\n", "", 0)
	stdout, _, err := runAgentSub(t, "presets")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "NAME  SOURCE\nclaude  shipped\n" {
		t.Errorf("stdout = %q", stdout)
	}
	for _, c := range fake.Calls(t) {
		if reflect.DeepEqual(c.Argv, []string{"preset", "ls"}) {
			return
		}
	}
	t.Errorf("gig was not asked for `preset ls` without --json: %+v", fake.Calls(t))
}

func TestAgentModels_DelegatesToGigModels(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	const body = `{"schema":1,"result":[]}` + "\n"
	fake.Raw(t, "models", body, "", 0)

	stdout, stderr, err := runAgentSub(t, "models", "codex", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != body {
		t.Errorf("stdout = %q, want %q", stdout, body)
	}
	if !strings.Contains(stderr, "fab: model discovery now lives in gig — use `gig models`") {
		t.Errorf("stderr = %q, want the pointer notice", stderr)
	}
	calls := fake.Calls(t)
	if want := []string{"models", "codex", "--json"}; !reflect.DeepEqual(calls[len(calls)-1].Argv, want) {
		t.Errorf("gig argv = %q, want %q", calls[len(calls)-1].Argv, want)
	}
}

func TestAgentPresetsAndModels_ExitCodeIsGigs(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.Raw(t, "models", "", "gig: boom\n", 7)
	fake.Raw(t, "preset-ls", "", "gig: nope\n", 2)

	for sub, want := range map[string]int{"models": 7, "presets": 2} {
		var out, errb bytes.Buffer
		code := run([]string{"agent", sub}, &out, &errb)
		if code != want {
			t.Errorf("fab agent %s exit code = %d, want gig's %d", sub, code, want)
		}
		if !strings.Contains(errb.String(), "gig: ") {
			t.Errorf("fab agent %s stderr = %q, want gig's stderr passed through", sub, errb.String())
		}
	}
}

func TestAgentPresetsAndModels_RepoSetsGigCwd(t *testing.T) {
	_, fake := agentGigRepo(t, "project:\n  name: test\n")
	fake.Raw(t, "preset-ls", `{"schema":1,"result":[]}`+"\n", "", 0)
	other := t.TempDir()
	if _, _, err := runAgentSub(t, "presets", "--json", "--repo", other); err != nil {
		t.Fatal(err)
	}
	calls := fake.Calls(t)
	want, _ := filepath.EvalSymlinks(other)
	if got, _ := filepath.EvalSymlinks(calls[len(calls)-1].Cwd); got != want {
		t.Errorf("gig cwd = %q, want --repo %q", calls[len(calls)-1].Cwd, want)
	}
}

func TestAgentPresetsAndModels_GigMissingIsAnError(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	gigtest.Missing(t)
	for _, sub := range []string{"presets", "models"} {
		stdout, _, err := runAgentSub(t, sub)
		if err == nil {
			t.Fatalf("fab agent %s with gig missing must exit non-zero", sub)
		}
		if !strings.Contains(err.Error(), "gig is not installed") {
			t.Errorf("fab agent %s: err = %v, want a gig-not-installed error", sub, err)
		}
		if stdout != "" {
			t.Errorf("fab agent %s printed %q", sub, stdout)
		}
	}
}

func TestAgentPresetsAndModels_NoticeIsPrintedEvenWithoutGig(t *testing.T) {
	agentGigRepo(t, "project:\n  name: test\n")
	gigtest.Missing(t)
	_, stderr, _ := runAgentSub(t, "models")
	if !strings.Contains(stderr, "fab: model discovery now lives in gig — use `gig models`") {
		t.Errorf("stderr = %q", stderr)
	}
}
