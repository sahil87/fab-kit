package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
	"github.com/sahil87/fab-kit/src/go/fab/internal/gig/gigtest"
)

// A headless-capable answer whose run command is `sh -c <script> sh [extra...]`,
// so the launched worker is a real process whose observable behavior (what it
// wrote to a file) proves how the prompt reached it.
func shRunAnswer(role, script string, extra ...string) gig.Answer {
	a := gigtest.CodexAnswer(role)
	a.Command.Start = []string{"sh", "-c", "exit 0"}
	a.Command.Run = append([]string{"sh", "-c", script, "sh"}, extra...)
	return a
}

func TestDispatchStart_AsksGigForTheStagesMappedRole(t *testing.T) {
	cases := []struct{ stage, role string }{
		{"apply", "worker"}, {"review", "review"}, {"hydrate", "worker"}, {"ship", "fast"}, {"review-pr", "worker"},
	}
	for _, c := range cases {
		t.Run(c.stage, func(t *testing.T) {
			repoRoot, id, fake := setupDispatchRepoGig(t, "", "")
			fake.Who(t, c.role, shRunAnswer(c.role, "exit 0"))

			if _, err := runStart(t, "prompt\n", "abcd", c.stage); err != nil {
				t.Fatalf("start %s: %v", c.stage, err)
			}
			dir := dispatch.DirFor(repoRoot, id)
			t.Cleanup(func() { waitDispatchDone(t, dir, c.stage) })

			calls := fake.WhoCalls(t)
			if len(calls) != 1 {
				t.Fatalf("one gig answer per launch: got %d who calls", len(calls))
			}
			if want := []string{"who", c.role, "--json"}; !reflect.DeepEqual(calls[0].Argv, want) {
				t.Errorf("argv = %q, want %q", calls[0].Argv, want)
			}
			want, _ := filepath.EvalSymlinks(repoRoot)
			if got, _ := filepath.EvalSymlinks(calls[0].Cwd); got != want {
				t.Errorf("gig cwd = %q, want repo root %q", calls[0].Cwd, want)
			}
			rec, err := dispatch.Load(dir, c.stage)
			if err != nil {
				t.Fatal(err)
			}
			if rec.SpawnCmd != "sh -c 'exit 0' sh" {
				t.Errorf("spawn_cmd = %q, want gig's quoted run argv", rec.SpawnCmd)
			}
		})
	}
}

// Headless prompt delivery per gig's `prompt` mode (plan R7): stdin is the
// wrapper's redirect; `argument` and `flag:<n>` hand the prompt to "$(cat)".
func TestDispatchStart_HeadlessPromptModes(t *testing.T) {
	cases := []struct {
		mode      string
		script    func(out string) string
		suffix    string
		wantInOut string
	}{
		{"stdin", func(out string) string { return "cat > " + out }, "", "the stage prompt"},
		{"argument", func(out string) string { return `printf '%s' "$1" > ` + out }, ` "$(cat)"`, "the stage prompt"},
		{"flag:-p", func(out string) string { return `printf '%s|%s' "$1" "$2" > ` + out }, ` -p "$(cat)"`, "-p|the stage prompt"},
	}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			repoRoot, id, fake := setupDispatchRepoGig(t, "", "")
			out := filepath.Join(t.TempDir(), "worker-out")
			a := shRunAnswer("worker", c.script(out))
			a.Command.Prompt = c.mode
			fake.Who(t, "worker", a)

			if _, err := runStart(t, "the stage prompt\n", "abcd", "apply"); err != nil {
				t.Fatalf("start: %v", err)
			}
			dir := dispatch.DirFor(repoRoot, id)
			waitDispatchDone(t, dir, "apply")

			rec, err := dispatch.Load(dir, "apply")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(rec.SpawnCmd, c.suffix) {
				t.Errorf("spawn_cmd = %q, want suffix %q", rec.SpawnCmd, c.suffix)
			}
			got, _ := os.ReadFile(out)
			want := c.wantInOut
			if c.mode == "stdin" {
				want += "\n"
			}
			if string(got) != want {
				t.Errorf("worker saw %q, want %q", got, want)
			}
		})
	}
}

func TestDispatchStart_GigEnvPrefixesTheCommand(t *testing.T) {
	repoRoot, id, fake := setupDispatchRepoGig(t, "", "")
	a := shRunAnswer("worker", `printf '%s|%s' "$TOKEN" "$PI_CLIPBOARD_OSC52" > "$OUT"`)
	a.Env = map[string]string{"TOKEN": "$OUT_SRC", "PI_CLIPBOARD_OSC52": "1"}
	out := filepath.Join(t.TempDir(), "env-out")
	t.Setenv("OUT", out)
	t.Setenv("OUT_SRC", "secret")
	fake.Who(t, "worker", a)

	if _, err := runStart(t, "p\n", "abcd", "apply"); err != nil {
		t.Fatal(err)
	}
	dir := dispatch.DirFor(repoRoot, id)
	waitDispatchDone(t, dir, "apply")
	rec, _ := dispatch.Load(dir, "apply")
	if !strings.HasPrefix(rec.SpawnCmd, `PI_CLIPBOARD_OSC52='1' TOKEN="$OUT_SRC" sh -c `) {
		t.Errorf("spawn_cmd = %q, want toggle and ref env prefixes", rec.SpawnCmd)
	}
	if got, _ := os.ReadFile(out); string(got) != "secret|1" {
		t.Errorf("env values did not resolve cleanly inside the wrap: %q", got)
	}
}

func TestModeCommand_ComposesFromGigAnswer(t *testing.T) {
	a := gigtest.CodexAnswer("worker")
	a.Env = map[string]string{"K": "$K"}

	pane, err := modeCommand(dispatch.ModePane, a, "apply")
	if err != nil {
		t.Fatal(err)
	}
	if want := gig.StartLine(a, nil); pane != want || !strings.HasPrefix(pane, `K="$K" codex `) {
		t.Errorf("pane command = %q, want the quoted start argv with env: %q", pane, want)
	}
	headless, err := modeCommand(dispatch.ModeHeadless, a, "apply")
	if err != nil {
		t.Fatal(err)
	}
	if want := gig.RunLine(a, nil); headless != want || !strings.Contains(headless, "codex exec") {
		t.Errorf("headless command = %q, want %q", headless, want)
	}
}

func TestModeCommand_MissingCommandsNameTheGigDefinition(t *testing.T) {
	a := gigtest.CodexAnswer("worker")
	a.Command.Run, a.Can.Run = nil, false
	_, err := modeCommand(dispatch.ModeHeadless, a, "apply")
	if err == nil {
		t.Fatal("a CLI without a run command cannot dispatch headless")
	}
	for _, want := range []string{"apply", `"worker"`, "codex", "gig clis show codex"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q must name %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "clis.codex") || strings.Contains(err.Error(), "headless_command") {
		t.Errorf("error %q still points at retired config keys", err)
	}

	a = gigtest.CodexAnswer("worker")
	a.Command.Start = nil
	if _, err := modeCommand(dispatch.ModePane, a, "apply"); err == nil || !strings.Contains(err.Error(), "gig clis show codex") {
		t.Errorf("pane error = %v, want the gig definition hint", err)
	}
}

func TestDispatchStart_NoCapabilityNamesGigNotConfigKeys(t *testing.T) {
	_, _, fake := setupDispatchRepoGig(t, "", "")
	a := gigtest.CodexAnswer("worker")
	a.Command.Start, a.Command.Run = nil, nil
	a.Can = gig.Can{}
	fake.Who(t, "worker", a)

	_, err := runStart(t, "prompt", "abcd", "apply")
	if err == nil {
		t.Fatal("expected a no-capability error")
	}
	for _, want := range []string{`"codex"`, "gig clis show codex"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q must name %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "clis.codex") {
		t.Errorf("error %q still points at the retired clis config key", err)
	}
}

func TestDispatchStart_LadderReadsGigCapabilities(t *testing.T) {
	t.Run("can.native=false takes the headless rung", func(t *testing.T) {
		repoRoot, id, fake := setupDispatchRepoGig(t, "", "")
		fake.Who(t, "worker", shRunAnswer("worker", "exit 0"))
		out, err := runStart(t, "p\n", "abcd", "apply")
		if err != nil {
			t.Fatal(err)
		}
		waitDispatchDone(t, dispatch.DirFor(repoRoot, id), "apply")
		if !strings.Contains(out, "dispatched abcd/apply") || !strings.Contains(out, "native unavailable") {
			t.Errorf("out = %q, want a headless launch that explains the descent", out)
		}
	})
	t.Run("can.native=true with an aliasable model stays native", func(t *testing.T) {
		setupDispatchRepoGig(t, "", "")
		_, err := runStart(t, "p\n", "abcd", "apply")
		if err == nil || !strings.Contains(err.Error(), "fab dispatch resolve apply -o yaml") {
			t.Errorf("err = %v, want the native refusal", err)
		}
	})
}

// A dispatch under `dispatch.mode: headless` with a codex worker launches the
// quoted codex run argv (plan R7 scenario).
func TestDispatchStart_CodexWorkerUnderHeadlessMode(t *testing.T) {
	repoRoot, id, fake := setupDispatchRepoGig(t, "", "")
	appendProjectConfig(t, repoRoot, "dispatch:\n  mode: headless\n")
	a := gigtest.CodexAnswer("worker")
	a.Command.Run = []string{"sh", "-c", "cat > /dev/null; echo codex-ran"}
	fake.Who(t, "worker", a)

	if _, err := runStart(t, "prompt\n", "abcd", "apply"); err != nil {
		t.Fatal(err)
	}
	dir := dispatch.DirFor(repoRoot, id)
	waitDispatchDone(t, dir, "apply")
	rec, _ := dispatch.Load(dir, "apply")
	if rec.SpawnCmd != "sh -c 'cat > /dev/null; echo codex-ran'" {
		t.Errorf("spawn_cmd = %q, want gig's quoted run argv", rec.SpawnCmd)
	}
}

func TestDispatchStart_OldAgentKeysDoNotChooseTheWorker(t *testing.T) {
	repoRoot, id, fake := setupDispatchRepoGig(t, "", "")
	appendProjectConfig(t, repoRoot, "agent:\n  workers: kimi\n  preset: codex-workers\n")
	fake.Who(t, "worker", shRunAnswer("worker", "exit 0"))
	_, stderr, err := runStartCapturingStderr(t, "p\n", "abcd", "apply")
	if err != nil {
		t.Fatal(err)
	}
	waitDispatchDone(t, dispatch.DirFor(repoRoot, id), "apply")
	if !strings.Contains(stderr, "are ignored") {
		t.Errorf("stderr = %q, want the legacy-key notice", stderr)
	}
	rec, _ := dispatch.Load(dispatch.DirFor(repoRoot, id), "apply")
	if rec.SpawnCmd != "sh -c 'exit 0' sh" {
		t.Errorf("spawn_cmd = %q: gig's answer must be launched", rec.SpawnCmd)
	}
}

func TestDispatchStart_GigMissingDescendsToClaudeFallback(t *testing.T) {
	repoRoot, id, _ := setupDispatchRepoGig(t, "", "")
	gigtest.Missing(t)
	// The fallback run argv is `claude -p …`: shadow claude with a stub so the
	// test never starts a real agent.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\ncat > /dev/null\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	appendProjectConfig(t, repoRoot, "dispatch:\n  mode: headless\n")
	_, stderr, err := runStartCapturingStderr(t, "p\n", "abcd", "apply")
	if err != nil {
		t.Fatalf("start with the claude fallback: %v", err)
	}
	if n := strings.Count(stderr, missingNotice); n != 1 {
		t.Errorf("notice printed %d times, want once: %q", n, stderr)
	}
	dir := dispatch.DirFor(repoRoot, id)
	waitDispatchDone(t, dir, "apply")
	rec, err := dispatch.Load(dir, "apply")
	if err != nil {
		t.Fatal(err)
	}
	if rec.SpawnCmd != "claude -p --permission-mode bypassPermissions" {
		t.Errorf("spawn_cmd = %q, want the fallback run argv", rec.SpawnCmd)
	}
}
