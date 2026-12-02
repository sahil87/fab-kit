// Package gig is fab's only client of the `gig` binary: the tool that answers
// "which agent CLI, model and effort plays this role here, and how do I start
// it". fab maps its stages to gig roles, asks `gig who <role> --json`, and
// composes launches from the answer. The gig CLI and its schema 1 JSON envelope
// are the whole contract — this package never links gig code and never reads
// gig's files.
//
// Every call runs `gig` from PATH with an explicit working directory (gig's
// `{dir}` and repo-file lookup follow it). When gig is not installed, every role
// resolves to a built-in Claude Code fallback after one notice per process.
package gig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Binary is the executable name looked up on PATH; SchemaVersion the only
// envelope schema fab understands.
const (
	Binary        = "gig"
	SchemaVersion = 1
)

// gig subcommand and flag names.
const (
	cmdWho    = "who"
	cmdClis   = "clis"
	cmdShow   = "show"
	flagJSON  = "--json"
	flagPre   = "--preset"
	flagCLI   = "--cli"
	flagModel = "--model"
	flagEff   = "--effort"
)

// Subcommands fab execs or delegates to.
const (
	SubStart = "start"
	SubRun   = "run"
)

// MissingNotice is printed once per process, on stderr, the first time a role
// resolves without gig installed.
const MissingNotice = "fab: gig is not installed; every agent role falls back to Claude Code with its default model (install gig to choose agents per role)"

// ErrNotInstalled is returned by calls that have no fallback (delegation).
var ErrNotInstalled = errors.New("gig is not installed; install gig to use this command")

// Command is gig's launch argv for a role: start (interactive), run (headless)
// and how run receives its prompt ("stdin", "argument" or "flag:<name>").
type Command struct {
	Start  []string `json:"start"`
	Run    []string `json:"run"`
	Prompt string   `json:"prompt"`
}

// Can is what a CLI supports.
type Can struct {
	Run    bool     `json:"run"`
	Effort []string `json:"effort"`
	Resume bool     `json:"resume"`
	Native bool     `json:"native"`
}

// Source is one precedence layer of an answer; Set names the fields it supplied.
type Source struct {
	Layer  string            `json:"layer"`
	Name   string            `json:"name,omitempty"`
	Detail string            `json:"detail,omitempty"`
	Path   string            `json:"path,omitempty"`
	Set    map[string]string `json:"set"`
}

// Answer is `result` of `gig who`, with the envelope's sources and warnings.
type Answer struct {
	Role        string            `json:"role"`
	Registered  bool              `json:"registered"`
	Preset      string            `json:"preset"`
	CLI         string            `json:"cli"`
	Model       string            `json:"model"`
	Effort      string            `json:"effort"`
	Command     Command           `json:"command"`
	Env         map[string]string `json:"env"`
	Can         Can               `json:"can"`
	SkillPrefix string            `json:"skill_prefix"`

	Sources  []Source `json:"-"`
	Warnings []string `json:"-"`
}

// CLIDef is `result` of `gig clis show`: the unsubstituted definition.
type CLIDef struct {
	Name        string            `json:"name"`
	Source      string            `json:"source,omitempty"`
	Description string            `json:"description,omitempty"`
	Start       []string          `json:"start"`
	Run         []string          `json:"run"`
	Prompt      string            `json:"prompt"`
	Can         Can               `json:"can"`
	Env         map[string]string `json:"env,omitempty"`
	SkillPrefix string            `json:"skill_prefix,omitempty"`
}

// Overrides are the invocation-time `gig who` flags. A flag is forwarded only
// when its Set companion is true, so an explicitly empty value (`--model=`) is
// distinguishable from an absent one.
type Overrides struct {
	Preset    string
	PresetSet bool
	CLI       string
	CLISet    bool
	Model     string
	ModelSet  bool
	Effort    string
	EffortSet bool
}

// flags renders the supplied overrides as gig flag arguments, in a fixed order.
func (o Overrides) flags() []string {
	var out []string
	add := func(flag, value string, set bool) {
		if !set {
			return
		}
		if value == "" {
			out = append(out, flag+"=")
			return
		}
		out = append(out, flag, value)
	}
	add(flagPre, o.Preset, o.PresetSet)
	add(flagCLI, o.CLI, o.CLISet)
	add(flagModel, o.Model, o.ModelSet)
	add(flagEff, o.Effort, o.EffortSet)
	return out
}

// supplied names the override flags that were given, for messages.
func (o Overrides) supplied() []string {
	var names []string
	for _, f := range []struct {
		flag string
		set  bool
	}{{flagPre, o.PresetSet}, {flagCLI, o.CLISet}, {flagModel, o.ModelSet}, {flagEff, o.EffortSet}} {
		if f.set {
			names = append(names, f.flag)
		}
	}
	return names
}

// Client runs gig. Stderr receives gig's warnings and fab's own notices.
type Client struct {
	Stderr io.Writer
}

// Installed reports the gig binary on PATH.
func Installed() (path string, ok bool) {
	p, err := exec.LookPath(Binary)
	return p, err == nil
}

var (
	noticeMu sync.Mutex
	noticed  = map[string]bool{}
)

// noticeOnce prints text to w the first time key is seen in this process.
func noticeOnce(w io.Writer, key, text string) {
	noticeMu.Lock()
	defer noticeMu.Unlock()
	if noticed[key] {
		return
	}
	noticed[key] = true
	if w != nil {
		fmt.Fprintln(w, text)
	}
}

// ResetNotices forgets which once-per-process notices were printed. It exists
// for tests, which count notices within one test binary.
func ResetNotices() {
	noticeMu.Lock()
	defer noticeMu.Unlock()
	noticed = map[string]bool{}
}

// envelope is the schema 1 `--json` wire shape.
type envelope struct {
	Schema   int             `json:"schema"`
	Result   json.RawMessage `json:"result"`
	Sources  []Source        `json:"sources"`
	Warnings []string        `json:"warnings"`
	Error    *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Who asks gig which agent plays role in dir. With gig missing it returns the
// Claude fallback (after the one notice); a gig failure is an error carrying
// gig's message.
func (c Client) Who(dir, role string, o Overrides) (Answer, error) {
	if _, ok := Installed(); !ok {
		noticeOnce(c.Stderr, "missing", MissingNotice)
		if names := o.supplied(); len(names) > 0 {
			noticeOnce(c.Stderr, "overrides-ignored", fmt.Sprintf(
				"fab: gig is not installed; ignoring %s (they only apply when gig resolves the role)", strings.Join(names, ", ")))
		}
		return Fallback(dir), nil
	}
	args := append([]string{cmdWho, role}, o.flags()...)
	args = append(args, flagJSON)
	var a Answer
	env, err := c.call(dir, args, &a)
	if err != nil {
		return Answer{}, err
	}
	if err := ValidateEnv(a.Env); err != nil {
		return Answer{}, err
	}
	a.Sources, a.Warnings = env.Sources, env.Warnings
	return a, nil
}

// CLIShow returns the unsubstituted definition of the named CLI. With gig
// missing it returns ErrNotInstalled.
func (c Client) CLIShow(dir, name string) (CLIDef, error) {
	if _, ok := Installed(); !ok {
		return CLIDef{}, ErrNotInstalled
	}
	var def CLIDef
	if _, err := c.call(dir, []string{cmdClis, cmdShow, name, flagJSON}, &def); err != nil {
		return CLIDef{}, err
	}
	return def, nil
}

// call runs gig with args in dir, decodes the envelope's result into out, and
// passes gig's stderr and the envelope's warnings through to c.Stderr.
func (c Client) call(dir string, args []string, out any) (envelope, error) {
	cmd := exec.Command(Binary, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()

	var env envelope
	parseErr := json.Unmarshal(stdout.Bytes(), &env)

	if runErr != nil {
		return env, fmt.Errorf("gig: %s", failureMessage(env, parseErr, stderr.String(), runErr))
	}
	if c.Stderr != nil && stderr.Len() > 0 {
		_, _ = c.Stderr.Write(stderr.Bytes())
	}
	if parseErr != nil {
		return env, fmt.Errorf("gig printed output fab cannot read (not a schema %d --json envelope: %v); update gig or fab", SchemaVersion, parseErr)
	}
	if env.Schema != SchemaVersion {
		return env, fmt.Errorf("gig answered with schema %d but fab understands schema %d; update gig or fab", env.Schema, SchemaVersion)
	}
	if err := json.Unmarshal(env.Result, out); err != nil {
		return env, fmt.Errorf("gig result does not match schema %d: %v; update gig or fab", SchemaVersion, err)
	}
	if c.Stderr != nil {
		for _, w := range env.Warnings {
			if !strings.Contains(stderr.String(), w) {
				fmt.Fprintf(c.Stderr, "warning: %s\n", w)
			}
		}
	}
	return env, nil
}

// failureMessage is gig's own error text: the envelope's error.message, else
// its stderr, else the exec error.
func failureMessage(env envelope, parseErr error, stderr string, runErr error) string {
	if parseErr == nil && env.Error != nil && env.Error.Message != "" {
		return env.Error.Message
	}
	if msg := strings.TrimSpace(stderr); msg != "" {
		return strings.TrimPrefix(msg, "gig: ")
	}
	return runErr.Error()
}

// Passthrough runs gig args in dir with the given streams and returns gig's exit
// code, for commands that delegate wholesale (`gig preset ls`, `gig models`). It
// returns ErrNotInstalled when gig is missing.
func (c Client) Passthrough(dir string, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if _, ok := Installed(); !ok {
		return 0, ErrNotInstalled
	}
	cmd := exec.Command(Binary, args...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 0, err
	}
	return 0, nil
}

// ExecArgv is the argument vector (without the program) for replacing fab's
// process with `gig <sub> <role> [flags] [-- passthrough...]`; sub is SubStart
// or SubRun.
func ExecArgv(sub, role string, o Overrides, passthrough []string) []string {
	args := append([]string{sub, role}, o.flags()...)
	if len(passthrough) > 0 {
		args = append(args, "--")
		args = append(args, passthrough...)
	}
	return args
}

// Fallback is the answer for every role when gig is not installed: Claude Code
// with no model and no effort — fab's former claude templates with those pairs
// dropped. dir (default: the working directory) names the session (`-n <basename>`).
func Fallback(dir string) Answer {
	if dir == "" {
		dir, _ = os.Getwd()
	}
	name := filepath.Base(dir)
	if name == "." || name == string(filepath.Separator) {
		name = "claude"
	}
	return Answer{
		CLI: "claude",
		Command: Command{
			Start:  []string{"claude", "--permission-mode", "bypassPermissions", "-n", name},
			Run:    []string{"claude", "-p", "--permission-mode", "bypassPermissions"},
			Prompt: "stdin",
		},
		Env:         map[string]string{},
		Can:         Can{Run: true, Native: true},
		SkillPrefix: "/",
	}
}

// SourceFor is the first layer of the answer whose `set` names field ("cli",
// "model" or "effort"): the winner, since gig lists layers by precedence. It is
// the layer's `layer` name, or "" when none sets the field.
func (a Answer) SourceFor(field string) string {
	for _, s := range a.Sources {
		if _, ok := s.Set[field]; ok {
			return s.Layer
		}
	}
	return ""
}
