package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	demoFixtureVersion = "1.0.0"
	demoBeforeError    = "Could not resolve the Before commit. Check the base branch or pass a valid --before ref."
	demoUsageLine      = "Usage: just demo <name> [--before [<ref>]]"
)

const demoFixtureShim = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func main() {
	versionFile, err := os.ReadFile("fab/.fab-version")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin := filepath.Join(os.Getenv("HOME"), ".fab-kit", "local-versions",
		strings.TrimSpace(string(versionFile)), "fab-go")
	if err := syscall.Exec(bin, append([]string{bin}, os.Args[1:]...), os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
`

const demoFixtureEngine = `package main
import (
	"fmt"
	"os"
	"strings"
)
var version string
func main() { fmt.Println("fixture fab-go", version, strings.Join(os.Args[1:], " ")) }
`

const demoFixtureKit = `package main
import "fmt"
var version string
func main() { fmt.Println("fixture fab-kit", version) }
`

// Each fixture has its own history and two small Go modules. The test runs
// the real recipe script from outside the checkout.
func demoFixture(t *testing.T, commands string) string {
	t.Helper()
	root := t.TempDir()
	writeDemoFile(t, filepath.Join(root, "scripts", "demo.sh"), readDemoFile(t, findRepoFile(t, "scripts/demo.sh")), 0o755)
	for path, body := range map[string]string{
		"docs/demos/x.demo":                  commands,
		"src/kit/VERSION":                    demoFixtureVersion + "\n",
		"src/go/fab/go.mod":                  "module demo.example/fab\n\ngo 1.21\n",
		"src/go/fab/cmd/fab/main.go":         demoFixtureEngine,
		"src/go/fab-kit/go.mod":              "module demo.example/fab-kit\n\ngo 1.21\n",
		"src/go/fab-kit/cmd/fab/main.go":     demoFixtureShim,
		"src/go/fab-kit/cmd/fab-kit/main.go": demoFixtureKit,
	} {
		writeDemoFile(t, filepath.Join(root, path), body, 0o644)
	}
	demoGit(t, root, "init", "-q", "-b", "main", "--template=")
	return root
}

func readDemoFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func writeDemoFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func demoGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	cmd.Env = []string{"HOME=" + root, "PATH=" + os.Getenv("PATH"),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commitDemo(t *testing.T, root, message string) string {
	t.Helper()
	demoGit(t, root, "add", "src")
	demoGit(t, root, "-c", "user.name=Demo Test", "-c", "user.email=demo@example.com", "commit", "-qm", message)
	return demoGit(t, root, "rev-parse", "--short", "HEAD")
}

// Keep fab and gig off the caller PATH and allow tests to omit both timers.
func demoPath(t *testing.T, withTimers bool) string {
	t.Helper()
	dir := t.TempDir()
	names := []string{"awk", "bash", "cat", "chmod", "cp", "dirname", "env", "git", "go",
		"mkdir", "mktemp", "mv", "rm", "sh", "tail", "tr", "wc"}
	if withTimers {
		for _, timer := range []string{"timeout", "gtimeout"} {
			if _, err := exec.LookPath(timer); err == nil {
				names = append(names, timer)
			}
		}
	}
	for _, name := range names {
		binary, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(binary, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

type demoOptions struct {
	home, path string
	env        []string
	stdin      io.Reader
}

type demoResult struct {
	stdout, stderr string
	exit           int
}

func runDemo(t *testing.T, root string, o demoOptions, args ...string) demoResult {
	t.Helper()
	return startDemo(t, root, o, args...)()
}

func startDemo(t *testing.T, root string, o demoOptions, args ...string) func() demoResult {
	t.Helper()
	if o.home == "" {
		o.home = t.TempDir()
	}
	if o.path == "" {
		o.path = demoPath(t, true)
	}
	goEnv := exec.Command("go", "env", "GOCACHE", "GOMODCACHE")
	goEnv.Env = append(os.Environ(), "GOENV=off", "GOWORK=off", "TEST_TELEMETRY_DIR="+t.TempDir())
	cacheLines, err := goEnv.Output()
	if err != nil {
		t.Fatal(err)
	}
	cache, modCache, ok := strings.Cut(strings.TrimSuffix(string(cacheLines), "\n"), "\n")
	if !ok {
		t.Fatalf("unexpected go env output: %q", cacheLines)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(root, "scripts", "demo.sh")}, args...)...)
	cmd.Dir = t.TempDir()
	cmd.WaitDelay = time.Second
	cmd.Env = append([]string{
		"HOME=" + o.home, "PATH=" + o.path, "GOCACHE=" + cache, "GOMODCACHE=" + modCache,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
	}, o.env...)
	cmd.Stdin = o.stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("starting demo.sh %v: %v", args, err)
	}
	waited := false
	t.Cleanup(func() {
		cancel()
		if !waited {
			_ = cmd.Wait()
		}
	})
	return func() demoResult {
		t.Helper()
		defer cancel()
		err := cmd.Wait()
		waited = true
		if ctx.Err() != nil {
			t.Fatalf("demo.sh %v: %v\n%s", args, ctx.Err(), stderr.String())
		}
		result := demoResult{stdout: stdout.String(), stderr: stderr.String()}
		var exitErr *exec.ExitError
		switch {
		case errors.As(err, &exitErr):
			result.exit = exitErr.ExitCode()
		case err != nil:
			t.Fatalf("demo.sh %v: %v", args, err)
		}
		return result
	}
}

func requireDemoExit(t *testing.T, result demoResult, want int) {
	t.Helper()
	if result.exit != want {
		t.Fatalf("exit = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.exit, want, result.stdout, result.stderr)
	}
}

func requireDemoText(t *testing.T, actual string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(actual, fragment) {
			t.Errorf("missing %q in:\n%s", fragment, actual)
		}
	}
}

func checkDemoScratchEmpty(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("leftover scratch entries in %s: %v", path, entries)
	}
}

func checkDemoWorktrees(t *testing.T, root string) {
	t.Helper()
	if list := demoGit(t, root, "worktree", "list"); strings.Contains(list, "\n") {
		t.Errorf("leftover demo worktree:\n%s", list)
	}
}

func TestDemoUsage(t *testing.T) {
	root := demoFixture(t, "gig\n")
	for _, tc := range []struct {
		name    string
		args    []string
		message string
	}{
		{name: "missing name", message: "Expected one demo name."},
		{name: "invalid name", args: []string{"../x"}, message: "Invalid demo name: ../x"},
		{name: "extra positional", args: []string{"x", "second"}, message: "Expected --before [<ref>]."},
		{name: "unknown flag", args: []string{"x", "--unknown"}, message: "Expected --before [<ref>]."},
		{name: "unknown demo", args: []string{"unknown"}, message: "Available demos:\n  x\nUnknown demo: unknown"},
		{name: "extra ref", args: []string{"x", "--before", "HEAD", "main"}, message: "Expected --before [<ref>]."},
		{name: "option as ref", args: []string{"x", "--before", "-HEAD"}, message: "ref must not start with"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := runDemo(t, root, demoOptions{}, tc.args...)
			requireDemoExit(t, result, 2)
			if result.stdout != "" {
				t.Errorf("unexpected stdout: %q", result.stdout)
			}
			requireDemoText(t, result.stderr, demoUsageLine, tc.message)
		})
	}
}

func TestDemoJustArguments(t *testing.T) {
	just, err := exec.LookPath("just")
	if err != nil {
		t.Skip("just is not installed")
	}
	root := demoFixture(t, "gig\n")
	writeDemoFile(t, filepath.Join(root, "justfile"), readDemoFile(t, findRepoFile(t, "justfile")), 0o644)
	for _, name := range []string{" x ", "x; printf expanded > argv-marker #"} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(just, "demo", name)
			cmd.Dir = root
			cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + demoPath(t, true)}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			var exitErr *exec.ExitError
			err := cmd.Run()
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 || stdout.Len() != 0 {
				t.Fatalf("just demo %q = %v; stdout = %q, stderr = %q", name, err, &stdout, &stderr)
			}
			requireDemoText(t, stderr.String(), "Invalid demo name: "+name, demoUsageLine)
			if _, err := os.Stat(filepath.Join(root, "argv-marker")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("shell metacharacters reached the recipe shell: %v", err)
			}
		})
	}
}

func TestDemoTranscript(t *testing.T) {
	const commands = "# skipped comment\n\n  # also skipped\n  \n" +
		"printf out; printf err >&2; exit 7\nread -r line || echo EOF\nfab resolve --id"
	root := demoFixture(t, commands)
	result := runDemo(t, root, demoOptions{stdin: strings.NewReader("caller stdin\n")}, "x")
	requireDemoExit(t, result, 0)
	const want = "$ printf out; printf err >&2; exit 7\nout\n[stderr]\nerr\n[exit 7]\n" +
		"$ read -r line || echo EOF\nEOF\n[exit 0]\n" +
		"$ fab resolve --id\nfixture fab-go " + demoFixtureVersion + " resolve --id\n[exit 0]\n"
	transcript := readDemoFile(t, filepath.Join(root, ".demo", "x-after.md"))
	if transcript != want {
		t.Errorf("transcript = %q, want %q", transcript, want)
	}
	requireDemoText(t, result.stdout, fmt.Sprintf("./.demo/x-after.md (%d bytes)\n", len(want)),
		"Before was not produced. Use --before to compare with the base.",
		"### After (working tree)\n\n```console\n"+want+"```\n")
	requireDemoText(t, result.stderr, "Building fab from the working tree")
}

func TestDemoLongName(t *testing.T) {
	const commands = "echo long-name\n"
	const want = "$ echo long-name\nlong-name\n[exit 0]\n"
	root := demoFixture(t, commands)
	// This name yields a 255-byte Before filename and a 254-byte After filename.
	name := strings.Repeat("x", 245)
	writeDemoFile(t, filepath.Join(root, "docs", "demos", name+".demo"), commands, 0o644)
	commitDemo(t, root, "baseline")

	result := runDemo(t, root, demoOptions{}, name, "--before", "HEAD")
	requireDemoExit(t, result, 0)
	for _, pass := range []string{"before", "after"} {
		path := filepath.Join(".demo", name+"-"+pass+".md")
		if actual := readDemoFile(t, filepath.Join(root, path)); actual != want {
			t.Errorf("%s transcript = %q, want %q", pass, actual, want)
		}
		requireDemoText(t, result.stdout, fmt.Sprintf("./%s (%d bytes)\n", path, len(want)))
	}
}

func TestDemoTranscriptWithoutTimeout(t *testing.T) {
	root := demoFixture(t, "gig --version\n")
	result := runDemo(t, root, demoOptions{path: demoPath(t, false)}, "x")
	requireDemoExit(t, result, 0)
	requireDemoText(t, result.stdout, "$ gig --version\nfake gig: --version\n[exit 0]\n")
}

func TestDemoHardTimeout(t *testing.T) {
	if _, err := exec.LookPath("timeout"); err != nil {
		if _, err := exec.LookPath("gtimeout"); err != nil {
			t.Skip("timeout and gtimeout are unavailable")
		}
	}
	const command = "trap '' TERM; sleep 15; echo survived"
	root := demoFixture(t, command+"\necho next command\n")
	result := runDemo(t, root, demoOptions{}, "x")
	requireDemoExit(t, result, 0)
	if strings.Contains(result.stdout, "\nsurvived\n") {
		t.Errorf("the TERM-ignoring command finished:\n%s", result.stdout)
	}
	requireDemoText(t, result.stdout, "[exit 137]\n$ echo next command\nnext command\n[exit 0]\n")
}

func TestDemoReportFence(t *testing.T) {
	ticks := strings.Repeat("`", 7)
	command := "printf '%s\\n' '```' '" + ticks + "'"
	root := demoFixture(t, command+"\n")
	result := runDemo(t, root, demoOptions{}, "x")
	requireDemoExit(t, result, 0)
	fence := ticks + "`"
	requireDemoText(t, result.stdout, fence+"console\n$ "+command+"\n```\n"+ticks+"\n[exit 0]\n"+fence+"\n")
}

func TestDemoShadowsExternalCLIs(t *testing.T) {
	var commands strings.Builder
	var want []string
	for _, cli := range []string{"claude", "codex", "hexokit", "rk", "wt", "gh", "tmux"} {
		// Check the lookup before executing it so the test never starts a host CLI.
		line := fmt.Sprintf(`[[ "$(command -v %s)" == "${HOME%%/home}/bin/%s" ]] && %s --version`, cli, cli, cli)
		fmt.Fprintln(&commands, line)
		want = append(want, "$ "+line+"\n[stderr]\n"+cli+": not available in the demo rig\n[exit 127]\n")
	}
	root := demoFixture(t, commands.String())
	result := runDemo(t, root, demoOptions{}, "x")
	requireDemoExit(t, result, 0)
	requireDemoText(t, result.stdout, want...)
}

func TestDemoRigIsolation(t *testing.T) {
	const configSentinel = "caller-config-sentinel"
	const envSentinel = "caller-env-sentinel"
	const commands = `if [[ -f "$HOME/.config/fab-kit/config.yaml" ]]; then cat "$HOME/.config/fab-kit/config.yaml"; fi
env
git branch --show-current
git log -1 --format=%an/%at
cat "$HOME/.fab-kit/local-versions/$(cat fab/.fab-version)/kit/VERSION"
fab-kit version
`
	root := demoFixture(t, commands)
	home := t.TempDir()
	config := filepath.Join(home, ".config", "fab-kit", "config.yaml")
	writeDemoFile(t, config, configSentinel, 0o644)
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	result := runDemo(t, root, demoOptions{home: home, env: []string{
		"TMPDIR=" + tmp, "FAKE_API_KEY=" + envSentinel, "XDG_CONFIG_HOME=" + filepath.Dir(config),
		"GIT_DIR=" + filepath.Join(home, "invalid-git-dir"),
	}}, "x")
	requireDemoExit(t, result, 0)
	for _, sentinel := range []string{configSentinel, envSentinel, home, "XDG_CONFIG_HOME=", "GIT_DIR="} {
		if strings.Contains(result.stdout, sentinel) {
			t.Errorf("caller data %q reached the transcript", sentinel)
		}
	}
	if readDemoFile(t, config) != configSentinel {
		t.Error("caller config changed")
	}
	requireDemoText(t, result.stdout, "$ git branch --show-current\nmain\n[exit 0]\n",
		"$ git log -1 --format=%an/%at\nFab Demo/946684800\n[exit 0]\n",
		"/kit/VERSION\"\n"+demoFixtureVersion+"\n[exit 0]\n",
		"$ fab-kit version\nfixture fab-kit "+demoFixtureVersion+"\n[exit 0]\n")
	checkDemoEnvironment(t, result.stdout, tmp)
	checkDemoScratchEmpty(t, tmp)
}

func checkDemoEnvironment(t *testing.T, report, tmp string) {
	t.Helper()
	_, output, found := strings.Cut(report, "$ env\n")
	dump, _, exited := strings.Cut(output, "\n[exit 0]\n")
	if !found || !exited {
		t.Fatalf("missing successful env command in:\n%s", report)
	}
	env := make(map[string]string)
	for _, line := range strings.Split(dump, "\n") {
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("invalid env line %q", line)
		}
		env[name] = value
	}
	home := env["HOME"]
	if !strings.HasPrefix(home, tmp+string(os.PathSeparator)) || filepath.Base(home) != "home" {
		t.Fatalf("HOME = %q, want a rig home under %s", home, tmp)
	}
	rig := filepath.Dir(home)
	if pwd := env["PWD"]; pwd != "" && pwd != filepath.Join(rig, "work") {
		t.Errorf("PWD = %q, want the fixture directory", pwd)
	}
	// Bash supplies these variables when it starts.
	for _, name := range []string{"PWD", "SHLVL", "_"} {
		delete(env, name)
	}
	want := map[string]string{
		"HOME": home, "PATH": filepath.Join(rig, "bin") + ":/usr/bin:/bin",
		"TERM": "xterm-256color", "LANG": "C.UTF-8", "NO_COLOR": "1",
		// The rig's builds carry a release stamp; they never report usage.
		"DO_NOT_TRACK": "1",
	}
	if !maps.Equal(env, want) {
		t.Errorf("demo environment = %q, want %q", env, want)
	}
}

func TestDemoBefore(t *testing.T) {
	root := demoFixture(t, "fab resolve --id\n")
	version := filepath.Join(root, "src", "kit", "VERSION")
	mainSHA := commitDemo(t, root, "main")
	demoGit(t, root, "switch", "-qc", "feature")
	writeDemoFile(t, version, "2.0.0\n", 0o644)
	featureSHA := commitDemo(t, root, "feature")
	writeDemoFile(t, version, "3.0.0\n", 0o644)

	for _, tc := range []struct {
		name, sha, version, fabBranch string
		ref                           []string
		origin                        bool
	}{
		{name: "bare with local main", sha: mainSHA, version: demoFixtureVersion},
		{name: "explicit", sha: featureSHA, version: "2.0.0", ref: []string{"HEAD"}},
		{name: "bare with origin main", sha: featureSHA, version: "2.0.0", origin: true},
		{name: "bare with only local fab branch", sha: mainSHA, version: demoFixtureVersion, fabBranch: "main"},
		{name: "bare with stale local fab branch", sha: featureSHA, version: "2.0.0", origin: true, fabBranch: "main"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.origin {
				demoGit(t, root, "update-ref", "refs/remotes/origin/main", featureSHA)
				t.Cleanup(func() { demoGit(t, root, "update-ref", "-d", "refs/remotes/origin/main") })
			}
			path := demoPath(t, true)
			if tc.fabBranch != "" {
				writeDemoFile(t, filepath.Join(path, "fab"), "#!/bin/sh\nprintf '%s\\n' "+tc.fabBranch+"\n", 0o755)
			}
			tmp := t.TempDir()
			args := append([]string{"x", "--before"}, tc.ref...)
			result := runDemo(t, root, demoOptions{path: path, env: []string{"TMPDIR=" + tmp}}, args...)
			requireDemoExit(t, result, 0)
			before := "$ fab resolve --id\nfixture fab-go " + tc.version + " resolve --id\n[exit 0]\n"
			requireDemoText(t, result.stdout,
				"### Before ("+tc.sha+")\n\n```console\n"+before,
				"### After (working tree)\n\n```console\n$ fab resolve --id\nfixture fab-go 3.0.0 resolve --id\n[exit 0]\n")
			if actual := readDemoFile(t, filepath.Join(root, ".demo", "x-before.md")); actual != before {
				t.Errorf("Before transcript = %q, want %q", actual, before)
			}
			checkDemoWorktrees(t, root)
			checkDemoScratchEmpty(t, tmp)
		})
	}
}

func TestDemoBeforeUnresolved(t *testing.T) {
	root := demoFixture(t, "fab resolve --id\n")
	commitDemo(t, root, "main")
	for _, ref := range []string{"unknown", ""} {
		result := runDemo(t, root, demoOptions{}, "x", "--before", ref)
		requireDemoExit(t, result, 1)
		requireDemoText(t, result.stderr, demoBeforeError)
		if result.stdout != "" {
			t.Errorf("unexpected stdout: %q", result.stdout)
		}
	}
}

func TestDemoConcurrentReports(t *testing.T) {
	// Pause the first run in After so the second run replaces its shared Before
	// file before the first report renders.
	const gate = `case "$HOME" in */first/fab-demo.*/after/home) gate="${HOME%/first/*}"; : > "$gate/ready"; for attempt in {1..600}; do [[ -f "$gate/release" ]] && exit 0; sleep 0.1; done; exit 1;; esac`
	root := demoFixture(t, "fab resolve --id\n"+gate+"\n")
	firstSHA := commitDemo(t, root, "first baseline")
	writeDemoFile(t, filepath.Join(root, "src", "kit", "VERSION"), "22.0.0\n", 0o644)
	secondSHA := commitDemo(t, root, "second baseline")
	gates := t.TempDir()
	firstTmp := filepath.Join(gates, "first")
	if err := os.Mkdir(firstTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	secondTmp := t.TempDir()
	firstOptions := demoOptions{path: demoPath(t, false), env: []string{"TMPDIR=" + firstTmp}}
	waitFirst := startDemo(t, root, firstOptions, "x", "--before", firstSHA)
	waitForDemoGate(t, filepath.Join(gates, "ready"))
	writeDemoFile(t, filepath.Join(root, "src", "kit", "VERSION"), "333.0.0\n", 0o644)
	secondResult := runDemo(t, root, demoOptions{env: []string{"TMPDIR=" + secondTmp}}, "x", "--before", secondSHA)
	writeDemoFile(t, filepath.Join(gates, "release"), "", 0o644)
	firstResult := waitFirst()

	for _, run := range []struct {
		result                           demoResult
		sha, beforeVersion, afterVersion string
	}{
		{firstResult, firstSHA, demoFixtureVersion, "22.0.0"},
		{secondResult, secondSHA, "22.0.0", "333.0.0"},
	} {
		requireDemoExit(t, run.result, 0)
		before := "$ fab resolve --id\nfixture fab-go " + run.beforeVersion + " resolve --id\n[exit 0]\n$ " + gate + "\n[exit 0]\n"
		after := "$ fab resolve --id\nfixture fab-go " + run.afterVersion + " resolve --id\n[exit 0]\n$ " + gate + "\n[exit 0]\n"
		requireDemoText(t, run.result.stdout,
			fmt.Sprintf("./.demo/x-before.md (%d bytes)\n./.demo/x-after.md (%d bytes)\n", len(before), len(after)),
			"### Before ("+run.sha+")\n\n```console\n"+before+"```\n",
			"### After (working tree)\n\n```console\n"+after+"```\n")
	}
	checkDemoScratchEmpty(t, firstTmp)
	checkDemoScratchEmpty(t, secondTmp)
	checkDemoWorktrees(t, root)
}

func waitForDemoGate(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("first demo did not reach its After command")
}

func TestDemoBeforeBuildFailure(t *testing.T) {
	root := demoFixture(t, "gig --version\n")
	main := filepath.Join(root, "src", "go", "fab", "cmd", "fab", "main.go")
	writeDemoFile(t, main, "package main\nfunc incomplete(", 0o644)
	commitDemo(t, root, "broken base")
	writeDemoFile(t, main, demoFixtureEngine, 0o644)

	tmp := t.TempDir()
	result := runDemo(t, root, demoOptions{env: []string{"TMPDIR=" + tmp}}, "x", "--before", "HEAD")
	requireDemoExit(t, result, 0)
	requireDemoText(t, result.stdout, "Before was not produced: the base build failed.",
		"### After (working tree)", "$ gig --version\nfake gig: --version\n[exit 0]\n")
	if strings.Contains(result.stdout, "### Before") {
		t.Errorf("unexpected Before section:\n%s", result.stdout)
	}
	checkDemoWorktrees(t, root)
	checkDemoScratchEmpty(t, tmp)
}

func TestDemoAfterBuildFailure(t *testing.T) {
	root := demoFixture(t, "gig\n")
	main := filepath.Join(root, "src", "go", "fab", "cmd", "fab", "main.go")
	writeDemoFile(t, main, "package main\nfunc incomplete(", 0o644)

	tmp := t.TempDir()
	result := runDemo(t, root, demoOptions{env: []string{"TMPDIR=" + tmp}}, "x")
	requireDemoExit(t, result, 1)
	requireDemoText(t, result.stderr, "Could not build the working tree.")
	if result.stdout != "" {
		t.Errorf("unexpected stdout: %q", result.stdout)
	}
	checkDemoScratchEmpty(t, tmp)
}

func TestDemoSeedStatus(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the real Fab binaries")
	}
	script := findRepoFile(t, "scripts/demo.sh")
	source := filepath.Dir(filepath.Dir(script))
	root := t.TempDir()
	for _, relative := range []string{"scripts", "docs/demos", "src/kit", "src/go"} {
		dest := filepath.Join(root, relative)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("cp", "-a", filepath.Join(source, relative), dest)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("copying demo source %s: %v\n%s", relative, err, output)
		}
	}
	result := runDemo(t, root, demoOptions{}, "status")
	requireDemoExit(t, result, 0)
	requireDemoText(t, result.stdout, "### After (working tree)",
		"$ fab resolve --id\ndm01\n[exit 0]\n",
		"$ fab status current-stage dm01\nintake\n[exit 0]\n",
		"$ fab dispatch resolve review -o yaml\nselector: review\n",
		"  cli: claude\n  model: opus\n", "model_alias: opus\n[exit 0]\n",
		"$ fab status current-stage\n[stderr]\nERROR: accepts 1 arg(s), received 0\n[exit 2]\n")
}
