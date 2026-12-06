package pane

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func stubGateCommand(t *testing.T, command string, commandErr error) {
	t.Helper()
	oldCommand := gateCurrentCommand
	t.Cleanup(func() { gateCurrentCommand = oldCommand })
	gateCurrentCommand = func(string, string) (string, error) { return command, commandErr }
}

func TestSnippetSkipsThePanePadding(t *testing.T) {
	capture := "Trust this folder? [y/N]" + strings.Repeat("\n", 2*SnippetLines)
	if got := Snippet(capture); !strings.Contains(got, "Trust this folder?") {
		t.Errorf("Snippet = %q, want the dialog rather than the padding below it", got)
	}
}

func TestSnippetTerminatesItsLastLine(t *testing.T) {
	if got := Snippet("Trust this folder? [y/N]"); !strings.HasSuffix(got, "\n") {
		t.Errorf("Snippet = %q, want a trailing newline", got)
	}
	if got := Snippet("   \n\n"); got != "" {
		t.Errorf("Snippet = %q, want %q for an all-blank capture", got, "")
	}
}

func TestTail(t *testing.T) {
	tests := []struct {
		name string
		data string
		n    int
		want string
	}{
		{"n<=0 returns all", "a\nb\nc\n", 0, "a\nb\nc\n"},
		{"empty", "", 5, ""},
		{"fewer lines than n", "a\nb\n", 5, "a\nb\n"},
		{"last 1 with trailing newline", "a\nb\nc\n", 1, "c\n"},
		{"last 2 with trailing newline", "a\nb\nc\n", 2, "b\nc\n"},
		{"last 1 without trailing newline", "a\nb\nc", 1, "c"},
		{"exact match keeps all", "a\nb\nc\n", 3, "a\nb\nc\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(Tail([]byte(tt.data), tt.n))
			if got != tt.want {
				t.Errorf("Tail(%q, %d) = %q, want %q", tt.data, tt.n, got, tt.want)
			}
		})
	}
}

func TestProbe(t *testing.T) {
	exit := errors.New("exit status 1")
	for _, tt := range []struct {
		name, command, stdout string
		runErr                error
		want                  Readiness
		wantError             string
		captures              bool
	}{
		{name: "shell", command: "bash", want: ReadyBooting, captures: true},
		{name: "ready", stdout: `{"ok":true,"result":{"report":"ready","target":"%17","detail":"state"}}`, want: ReadyReady},
		{name: "parked", stdout: `{"ok":true,"result":{"report":"parked","target":"%17"}}`, want: ReadyParked, captures: true},
		{name: "settled", stdout: `{"ok":true,"result":{"report":"settled","target":"%17","elapsed_ms":656}}`, want: ReadyParked, captures: true},
		{name: "running", stdout: `{"ok":true,"result":{"report":"running"}}`, want: ReadyBooting, captures: true},
		{name: "draft", stdout: `{"ok":false,"error":{"message":"input holds a draft","reason":"draft_present"}}`, runErr: exit, want: ReadyParked, captures: true},
		{name: "gone", stdout: `{"ok":false,"error":{"message":"pane gone: %17","reason":"gone"}}`, runErr: exit, wantError: "pane %17"},
		{name: "narrow", stdout: `{"ok":true,"result":{"report":"narrow","target":"%17","detail":"62x40"}}`, wantError: "62x40, below hexokit's 80x20 readiness floor", captures: true},
		{name: "other failure", stdout: `{"ok":false,"error":{"message":"uncertain probe"}}`, runErr: exit, wantError: "uncertain probe", captures: true},
		{name: "await deadline", runErr: context.DeadlineExceeded, wantError: "context deadline exceeded", captures: true},
		{name: "unparsable", stdout: "unexpected response", wantError: "unexpected response", captures: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := tt.command
			if command == "" {
				command = "claude"
			}
			stubGateCommand(t, command, nil)
			var calls []string
			stubRK(t, func(args ...string) (string, []byte, error) {
				calls = append(calls, args[1])
				switch args[1] {
				case "await":
					if !slices.Equal(args, []string{"mux", "await", "--ready", "%17", "-L", "work", "--timeout", "20", "--json"}) {
						t.Errorf("await argv = %v", args)
					}
					return tt.stdout, nil, tt.runErr
				case "capture":
					if !slices.Equal(args, []string{"mux", "capture", "%17", "-L", "work", "--raw", "-l", "50"}) {
						t.Errorf("capture argv = %v", args)
					}
					return "Trust this folder?\n\n", nil, nil
				default:
					t.Fatalf("unexpected hexokit command: %v", args)
					return "", nil, nil
				}
			})
			state, snippet, err := NewGate("work").Probe("%17")
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("error = %v, want %q", err, tt.wantError)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if tt.name == "gone" {
				var missing *PaneNotFoundError
				if !errors.As(err, &missing) {
					t.Errorf("error = %v, want PaneNotFoundError", err)
				}
			}
			if tt.name == "narrow" && !strings.Contains(err.Error(), "dispatch.min_cols / dispatch.min_rows") {
				t.Errorf("narrow error lacks config remedy: %v", err)
			}
			if state != tt.want || (snippet == "Trust this folder?\n") != tt.captures {
				t.Errorf("state, snippet = %q, %q, want %q with capture %t", state, snippet, tt.want, tt.captures)
			}
			var wantCalls []string
			if tt.command == "" {
				wantCalls = append(wantCalls, "await")
			}
			if tt.captures {
				wantCalls = append(wantCalls, "capture")
			}
			if !slices.Equal(calls, wantCalls) {
				t.Errorf("hexokit calls = %v, want %v", calls, wantCalls)
			}
		})
	}
}

func TestProbePropagatesCommandReadFailure(t *testing.T) {
	errRead := errors.New("command read failed")
	stubGateCommand(t, "", errRead)
	stubRK(t, func(...string) (string, []byte, error) {
		t.Fatal("hexokit called after command read failed")
		return "", nil, nil
	})
	_, _, err := NewGate("work").Probe("%17")
	if !errors.Is(err, errRead) {
		t.Fatalf("err = %v, want %v", err, errRead)
	}
}

func TestDeliver(t *testing.T) {
	exit := errors.New("exit status 1")
	for _, tt := range []struct {
		name, stdout, stderr, reason string
		runErr                       error
		want                         DeliveryOutcome
		wantError                    string
	}{
		{name: "delivered", stdout: `{"ok":true,"result":{"report":"delivered","target":"%17","enter":true}}`, want: DeliveryDelivered},
		{name: "unverified", reason: "submit_unverified", want: DeliveryUnverified, wantError: "inspect the pane before any resend"},
		{name: "deadline without receipt", runErr: context.DeadlineExceeded, want: DeliveryUnverified, wantError: "inspect the pane before any resend"},
		{name: "deadline with partial receipt", stdout: `{"ok":false,"error":{"message":"probe failed","reason":"probe_failure"}}`, runErr: context.DeadlineExceeded, want: DeliveryUnverified, wantError: "context deadline exceeded"},
		{name: "stalled output pipes", runErr: exec.ErrWaitDelay, want: DeliveryUnverified, wantError: "inspect the pane before any resend"},
		{name: "draft", reason: "draft_present", want: DeliveryNotSubmitted},
		{name: "unrecognized", reason: "composer_unrecognized", want: DeliveryNotSubmitted},
		{name: "changed", reason: "composer_changed", want: DeliveryNotSubmitted, wantError: "the pointer may still be staged in the input"},
		{name: "probe failure", reason: "probe_failure", want: DeliveryNotSubmitted},
		{name: "staged send failure", reason: "staged_send_failure", want: DeliveryNotSubmitted, wantError: "the pointer may still be staged in the input"},
		{name: "process error", stderr: "executable unavailable", runErr: exit, want: DeliveryFailed, wantError: "executable unavailable"},
		{name: "unparsable", stdout: "unexpected text", want: DeliveryFailed, wantError: "unexpected text"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			stubRK(t, func(args ...string) (string, []byte, error) {
				calls = append(calls, args[1])
				if args[1] == "capture" {
					return "pane screen\n\n", nil, nil
				}
				if !slices.Equal(args, []string{"mux", "send", "%17", "-L", "work", "--force", "--json", "Read prompt.md and execute it."}) {
					t.Errorf("hexokit argv = %v", args)
				}
				if tt.reason != "" {
					return fmt.Sprintf(`{"ok":false,"error":{"message":"hexokit refused","reason":%q}}`, tt.reason), nil, exit
				}
				return tt.stdout, []byte(tt.stderr), tt.runErr
			})

			outcome, snippet, err := NewGate("work").Deliver("%17", PointerPrompt("prompt.md"))
			wantCalls := []string{"send"}
			if tt.want != DeliveryDelivered {
				wantCalls = append(wantCalls, "capture")
			}
			if outcome != tt.want || !slices.Equal(calls, wantCalls) {
				t.Errorf("outcome, calls = %q, %v, want %q, %v", outcome, calls, tt.want, wantCalls)
			}
			if tt.want == DeliveryDelivered {
				if snippet != "" || err != nil {
					t.Errorf("success produced snippet %q and error %v", snippet, err)
				}
				return
			}
			if snippet != "pane screen\n" || err == nil {
				t.Fatalf("failed delivery gave snippet %q and error %v", snippet, err)
			}
			if tt.reason != "" && (!strings.Contains(err.Error(), tt.reason) || !strings.Contains(err.Error(), "hexokit refused")) {
				t.Errorf("error = %v, want hexokit message and %q", err, tt.reason)
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Errorf("error = %v, want %q", err, tt.wantError)
			}
		})
	}
}
