// Package gigtest is the shared test support for code that talks to `gig`: a
// fake gig executable that records every call and prints canned `schema: 1`
// envelopes, and the PATH isolation that keeps tests away from the real gig.
//
// Two rules it enforces for every package that imports it (plan Rules 2 and 6):
//
//   - No test ever runs the real gig. A package's TestMain calls Main, which
//     rewrites PATH so no directory on it still holds a `gig` binary (the other
//     entries of such a directory stay reachable through symlinks).
//   - No test reads or writes the real ~/.config/gig or ~/.fab-kit: Install and
//     Missing point HOME at a temp dir.
//
// A test that wants a gig answer calls Install; one that wants gig to be absent
// calls Missing. Both also reset gig's once-per-process notices so a test can
// count them.
package gigtest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/gig"
)

// Main isolates PATH from the real gig for a whole test package and runs it.
// Use it as `func TestMain(m *testing.M) { os.Exit(gigtest.Main(m)) }`, or call
// it from an existing TestMain after the package's own setup.
func Main(m *testing.M) int {
	shadowRoot, err := os.MkdirTemp("", "fab-gigtest-shadow-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "gigtest: creating shadow dir:", err)
		return 1
	}
	defer os.RemoveAll(shadowRoot)
	os.Setenv("PATH", scrub(os.Getenv("PATH"), shadowRoot))
	return m.Run()
}

// scrub returns path with each directory that contains a `gig` entry replaced
// by a shadow directory holding symlinks to everything else in it.
func scrub(path, shadowRoot string) string {
	var out []string
	for i, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, "gig")); err != nil {
			out = append(out, dir)
			continue
		}
		shadow := filepath.Join(shadowRoot, strconv.Itoa(i))
		if err := os.MkdirAll(shadow, 0o755); err != nil {
			continue
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.Name() == "gig" {
				continue
			}
			_ = os.Symlink(filepath.Join(dir, e.Name()), filepath.Join(shadow, e.Name()))
		}
		out = append(out, shadow)
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// withoutGig drops every PATH entry that holds a `gig` executable (a previously
// installed fake), keeping the rest — tests stub other tools on PATH too.
func withoutGig(path string) string {
	var out []string
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, "gig")); err == nil {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// Missing makes gig absent from PATH for this test and points HOME at a temp dir.
func Missing(t testing.TB) {
	t.Helper()
	t.Setenv("PATH", withoutGig(os.Getenv("PATH")))
	t.Setenv("HOME", t.TempDir())
	gig.ResetNotices()
}

// Call is one recorded invocation of the fake gig.
type Call struct {
	Argv  []string // arguments after the program name
	Cwd   string
	Stdin string
}

// Fake is an installed fake gig.
type Fake struct {
	Dir  string // state directory: canned responses and the call log
	Path string // the executable's full path
}

// script is the fake gig. It logs argv and cwd per call, then prints a canned
// response chosen from the state dir by subcommand:
//
//	who <role> [--cli C]  who.<role>.<C>.json, who.<role>.json, who.json
//	clis show <name>      clis.<name>.json, clis.json
//	preset <sub>          preset-<sub>.json
//	models                models.json
//
// A sibling <name>.exit holds the exit code and <name>.stderr the stderr text.
const script = `#!/bin/sh
PATH="$PATH:/usr/bin:/bin" # tests may run the fake under a minimal PATH
d="${FAKEGIG_DIR:?FAKEGIG_DIR unset}"
n=$(( $(cat "$d/count" 2>/dev/null || echo 0) + 1 ))
echo "$n" > "$d/count"
{
  printf 'argv'
  for a in "$@"; do printf '\t%s' "$a"; done
  printf '\n'
  printf 'cwd\t%s\n' "$(pwd)"
} > "$d/call.$n"
case "$1" in run|start) cat > "$d/stdin.$n" ;; esac
cli=""
prev=""
for a in "$@"; do
  [ "$prev" = "--cli" ] && cli="$a"
  case "$a" in --cli=*) cli="${a#--cli=}" ;; esac
  prev="$a"
done
case "$1" in
  who)
    role="$2"
    case "$role" in ""|-*) role=session ;; esac
    cands="who.$role.$cli who.$role who"
    ;;
  clis) cands="clis.$3 clis" ;;
  preset) cands="preset-$2" ;;
  models) cands="models" ;;
  *) cands="$1" ;;
esac
for c in $cands; do
  if [ -f "$d/$c.json" ]; then
    [ -f "$d/$c.stderr" ] && cat "$d/$c.stderr" >&2
    cat "$d/$c.json"
    exit "$(cat "$d/$c.exit" 2>/dev/null || echo 0)"
  fi
done
echo "fakegig: no canned response for: $*" >&2
exit 97
`

// Install puts a fake gig first on PATH and points HOME at a temp dir. The fake
// shadows any real gig, which Main has already removed from PATH.
func Install(t testing.TB) *Fake {
	t.Helper()
	bin := t.TempDir()
	state := t.TempDir()
	path := filepath.Join(bin, "gig")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("gigtest: writing fake gig: %v", err)
	}
	t.Setenv("PATH", bin+string(filepath.ListSeparator)+withoutGig(os.Getenv("PATH")))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FAKEGIG_DIR", state)
	gig.ResetNotices()
	return &Fake{Dir: state, Path: path}
}

// Raw sets the canned response for a state-dir key (for example "preset-ls" or
// "models"): stdout text, stderr text and exit code.
func (f *Fake) Raw(t testing.TB, key, stdout, stderr string, exit int) {
	t.Helper()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(f.Dir, key+name), []byte(body), 0o644); err != nil {
			t.Fatalf("gigtest: %v", err)
		}
	}
	write(".json", stdout)
	write(".exit", strconv.Itoa(exit))
	if stderr != "" {
		write(".stderr", stderr)
	}
}

// Who answers `gig who <role>` with a (any --cli).
func (f *Fake) Who(t testing.TB, role string, a gig.Answer) { f.whoKey(t, "who."+role, a) }

// WhoCLI answers `gig who <role> --cli <cli>` with a.
func (f *Fake) WhoCLI(t testing.TB, role, cli string, a gig.Answer) {
	f.whoKey(t, "who."+role+"."+cli, a)
}

// WhoAny answers every `gig who` that has no more specific canned response.
func (f *Fake) WhoAny(t testing.TB, a gig.Answer) { f.whoKey(t, "who", a) }

func (f *Fake) whoKey(t testing.TB, key string, a gig.Answer) {
	t.Helper()
	f.Raw(t, key, Envelope(a), "", 0)
}

// WhoStderr makes `gig who <role>` print text on stderr in addition to its answer.
func (f *Fake) WhoStderr(t testing.TB, role, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.Dir, "who."+role+".stderr"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// WhoError makes `gig who <role>` fail with gig's --json error envelope.
func (f *Fake) WhoError(t testing.TB, role string, exit int, code, message string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"schema": 1, "error": map[string]string{"code": code, "message": message}})
	f.Raw(t, "who."+role, string(body)+"\n", "gig: "+message+"\n", exit)
}

// CLIShow answers `gig clis show <name> --json`.
func (f *Fake) CLIShow(t testing.TB, name string, def gig.CLIDef) {
	t.Helper()
	body, _ := json.MarshalIndent(map[string]any{"schema": 1, "result": def, "warnings": []string{}}, "", "  ")
	f.Raw(t, "clis."+name, string(body)+"\n", "", 0)
}

// Calls returns every recorded invocation in order.
func (f *Fake) Calls(t testing.TB) []Call {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.Dir, "count"))
	if err != nil {
		return nil
	}
	count, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	var calls []Call
	for i := 1; i <= count; i++ {
		raw, err := os.ReadFile(filepath.Join(f.Dir, fmt.Sprintf("call.%d", i)))
		if err != nil {
			t.Fatalf("gigtest: reading call %d: %v", i, err)
		}
		var c Call
		for _, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
			key, rest, _ := strings.Cut(line, "\t")
			switch key {
			case "argv":
				if rest != "" {
					c.Argv = strings.Split(rest, "\t")
				}
			case "cwd":
				c.Cwd = rest
			}
		}
		if in, err := os.ReadFile(filepath.Join(f.Dir, fmt.Sprintf("stdin.%d", i))); err == nil {
			c.Stdin = string(in)
		}
		calls = append(calls, c)
	}
	return calls
}

// WhoCalls returns only the `who` invocations.
func (f *Fake) WhoCalls(t testing.TB) []Call {
	t.Helper()
	var out []Call
	for _, c := range f.Calls(t) {
		if len(c.Argv) > 0 && c.Argv[0] == "who" {
			out = append(out, c)
		}
	}
	return out
}

// Envelope renders a gig `--json` success envelope for a.
func Envelope(a gig.Answer) string {
	sources := a.Sources
	if sources == nil {
		sources = []gig.Source{}
	}
	warnings := a.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	body, _ := json.MarshalIndent(map[string]any{
		"schema": 1, "result": a, "sources": sources, "warnings": warnings,
	}, "", "  ")
	return string(body) + "\n"
}

// ClaudeAnswer is a canned Claude Code answer for role: opus/high, native.
func ClaudeAnswer(role string) gig.Answer {
	return gig.Answer{
		Role: role, Registered: true, Preset: "claude", CLI: "claude", Model: "opus", Effort: "high",
		Command: gig.Command{
			Start:  []string{"claude", "--permission-mode", "bypassPermissions", "-n", "proj", "--model", "opus", "--effort", "high"},
			Run:    []string{"claude", "-p", "--permission-mode", "bypassPermissions", "--model", "opus", "--effort", "high"},
			Prompt: "stdin",
		},
		Env:         map[string]string{},
		Can:         gig.Can{Run: true, Effort: []string{"low", "medium", "high", "xhigh", "max"}, Native: true},
		SkillPrefix: "/",
		Sources: []gig.Source{
			{Layer: "flag", Set: map[string]string{}},
			{Layer: "preset", Name: "claude", Set: map[string]string{"cli": "claude"}},
			{Layer: "cli", Name: "claude", Set: map[string]string{"model": "opus", "effort": "high"}},
		},
	}
}

// CodexAnswer is a canned Codex answer for role: not native-capable, prompt on stdin.
func CodexAnswer(role string) gig.Answer {
	return gig.Answer{
		Role: role, Registered: true, Preset: "claude-codex", CLI: "codex", Model: "gpt-6-astra", Effort: "high",
		Command: gig.Command{
			Start:  []string{"codex", "--dangerously-bypass-approvals-and-sandbox", "-m", "gpt-6-astra", "-c", "model_reasoning_effort=high"},
			Run:    []string{"codex", "exec", "--dangerously-bypass-approvals-and-sandbox", "-m", "gpt-6-astra", "-c", "model_reasoning_effort=high"},
			Prompt: "stdin",
		},
		Env:         map[string]string{},
		Can:         gig.Can{Run: true, Effort: []string{"low", "medium", "high", "xhigh"}},
		SkillPrefix: "$",
		Sources: []gig.Source{
			{Layer: "flag", Set: map[string]string{"cli": "codex"}},
			{Layer: "preset", Name: "claude-codex", Set: map[string]string{"cli": "codex"}},
			{Layer: "cli", Name: "codex", Set: map[string]string{"model": "gpt-6-astra", "effort": "high"}},
		},
	}
}
