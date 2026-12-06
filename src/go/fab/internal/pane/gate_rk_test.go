package pane

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func stubRK(t *testing.T, runner func(...string) (string, []byte, error)) {
	t.Helper()
	old := runRKCommand
	runRKCommand = func(ctx context.Context, name string, args ...string) (string, []byte, error) {
		if _, ok := ctx.Deadline(); !ok || name != "hexokit" {
			t.Errorf("hexokit call lacks deadline or has wrong executable %q", name)
		}
		return runner(args...)
	}
	t.Cleanup(func() { runRKCommand = old })
}

func TestRKCapability(t *testing.T) {
	for _, tt := range []struct {
		name, help string
		want       RKAvailability
		calls      int
	}{
		{"missing", "", RKNotFound, 0},
		{"old", "Send input to a pane", RKTooOld, 1},
		{"token prefix", "not_draft_present", RKTooOld, 1},
		{"available", "Drafts are refused with draft_present.", RKAvailable, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			if tt.calls > 0 {
				if err := os.WriteFile(filepath.Join(dir, "hexokit"), []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			stubRK(t, func(args ...string) (string, []byte, error) {
				calls++
				if !slices.Equal(args, []string{"mux", "send", "--help"}) {
					t.Errorf("probe args = %v", args)
				}
				return tt.help, nil, nil
			})
			oldCapability := rkCapability
			rkCapability = sync.OnceValue(probeRKCapability)
			t.Cleanup(func() { rkCapability = oldCapability })
			for range 2 {
				if got := RKCapability(); got != tt.want {
					t.Errorf("capability = %q, want %q", got, tt.want)
				}
			}
			if calls != tt.calls {
				t.Errorf("help calls = %d, want %d", calls, tt.calls)
			}
		})
	}
}

// An install that predates the canonical name has only the rk alias on PATH.
// Fab runs hexokit alone, so the probe reports it missing without calling rk.
func TestRKCapabilityIgnoresRKAlias(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	alias := "#!/bin/sh\necho 'Drafts are refused with draft_present.'\n"
	if err := os.WriteFile(filepath.Join(dir, "rk"), []byte(alias), 0o755); err != nil {
		t.Fatal(err)
	}
	stubRK(t, func(args ...string) (string, []byte, error) {
		t.Errorf("probe ran %v with only the rk alias on PATH", args)
		return "", nil, nil
	})
	oldCapability := rkCapability
	rkCapability = sync.OnceValue(probeRKCapability)
	t.Cleanup(func() { rkCapability = oldCapability })
	if got := RKCapability(); got != RKNotFound {
		t.Errorf("capability = %q, want %q", got, RKNotFound)
	}
	if got := "pane unavailable: " + string(RKNotFound); got != "pane unavailable: hexokit not found" {
		t.Errorf("descent reason = %q", got)
	}
}

func TestRunRKDeadline(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hexokit"), []byte("#!/bin/sh\nexec /bin/sleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, _, err := runRK(100*time.Millisecond, "mux", "send")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("hexokit send error = %v, want context deadline exceeded", err)
	}
}

func TestRKAvailabilityErrorsNameValidHeadlessCommands(t *testing.T) {
	for _, capability := range []RKAvailability{RKNotFound, RKTooOld} {
		err := capability.Err()
		for _, want := range []string{string(capability), "fab dispatch start <change> <stage> --headless", "fab dispatch restart <change> <stage> --headless"} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s error = %v, want %q", capability, err, want)
			}
		}
	}
}

func TestRKMuxArgs(t *testing.T) {
	for _, tt := range []struct {
		command     []string
		server      string
		flags, want []string
	}{
		{[]string{"await", "--ready"}, "", []string{"--timeout", "20", "--json"}, []string{"mux", "await", "--ready", "%5", "--timeout", "20", "--json"}},
		{[]string{"await", "--ready"}, "work", []string{"--timeout", "20", "--json"}, []string{"mux", "await", "--ready", "%5", "-L", "work", "--timeout", "20", "--json"}},
		{[]string{"send"}, "work", []string{"--force", "--json", "Read it."}, []string{"mux", "send", "%5", "-L", "work", "--force", "--json", "Read it."}},
		{[]string{"capture"}, "work", []string{"--raw", "-l", "50"}, []string{"mux", "capture", "%5", "-L", "work", "--raw", "-l", "50"}},
		{[]string{"kill"}, "work", []string{"--force", "--json"}, []string{"mux", "kill", "%5", "-L", "work", "--force", "--json"}},
	} {
		got := rkMuxArgs(tt.command, "%5", tt.server, tt.flags...)
		if !slices.Equal(got, tt.want) {
			t.Errorf("args = %v, want %v", got, tt.want)
		}
	}
}

func TestRKMuxJSON(t *testing.T) {
	exit := errors.New("exit status 1")
	for _, tt := range []struct {
		name, out, stderr string
		runErr            error
		want              rkResult
		wantError, reason string
	}{
		{name: "settled", out: `{"ok":true,"result":{"report":"settled","target":"%1","elapsed_ms":656}}`, want: rkResult{Report: "settled"}},
		{name: "ready", out: `{"ok":true,"result":{"report":"ready","target":"%5","elapsed_ms":40,"detail":"state"}}`, want: rkResult{Report: "ready", Detail: "state"}},
		{name: "gone", out: `{"ok":false,"error":{"code":"operational","message":"pane gone: %5","reason":"gone"}}`, runErr: exit, wantError: "pane gone: %5", reason: "gone"},
		{name: "delivered", out: `{"ok":true,"result":{"report":"delivered","target":"%5","server":"work","enter":true}}`, want: rkResult{Report: "delivered"}},
		{name: "unverified", out: `{"ok":false,"error":{"code":"operational","message":"could not verify","hint":"inspect","reason":"submit_unverified"}}`, runErr: exit, wantError: "could not verify", reason: "submit_unverified"},
		{name: "killed", out: `{"ok":true,"result":{"report":"killed","target":"%1"}}`, want: rkResult{Report: "killed"}},
		{name: "process error", stderr: "hexokit unavailable", runErr: exit, wantError: "hexokit unavailable"},
		{name: "unreadable output", out: "unexpected text", wantError: "unexpected text"},
		{name: "empty report", out: `{"ok":true,"result":{}}`, wantError: "unreadable JSON response"},
		{name: "missing ok", out: `{"error":{"message":"could not verify","reason":"submit_unverified"}}`, wantError: "unreadable JSON response"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stubRK(t, func(...string) (string, []byte, error) {
				return tt.out, []byte(tt.stderr), tt.runErr
			})
			got, err := runRKMuxJSON(rkSendDeadline, []string{"mux", "test", "%5", "--json"})
			if got != tt.want {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
			if tt.wantError == "" {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("error = %v, want %q", err, tt.wantError)
			}
			var failure *rkFailure
			if tt.reason != "" && (!errors.As(err, &failure) || failure.Reason != tt.reason) {
				t.Errorf("error = %v, want reason %q", err, tt.reason)
			}
		})
	}
}

func TestCapture(t *testing.T) {
	const capture = "line with trailing spaces  \n\n"
	stubRK(t, func(args ...string) (string, []byte, error) {
		if !slices.Equal(args, []string{"mux", "capture", "%5", "-L", "work", "--raw", "-l", "20"}) {
			t.Errorf("capture argv = %v", args)
		}
		return capture, nil, nil
	})
	if got, err := Capture("work", "%5", 20); err != nil || got != capture {
		t.Errorf("capture = %q, %v, want raw bytes %q", got, err, capture)
	}
}

func TestKillPane(t *testing.T) {
	for _, tt := range []struct {
		name, response, wantError string
		runErr                    error
	}{
		{name: "killed", response: `{"ok":true,"result":{"report":"killed","target":"%5"}}`},
		{name: "gone", response: `{"ok":false,"error":{"code":"operational","message":"can't find pane: %5"}}`, runErr: errors.New("exit status 1")},
		{name: "failure", response: `{"ok":false,"error":{"code":"operational","message":"cannot connect to server"}}`, runErr: errors.New("exit status 1"), wantError: "cannot connect to server"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stubRK(t, func(args ...string) (string, []byte, error) {
				if !slices.Equal(args, []string{"mux", "kill", "%5", "-L", "work", "--force", "--json"}) {
					t.Errorf("kill argv = %v", args)
				}
				return tt.response, nil, tt.runErr
			})
			err := KillPane("%5", "work")
			if tt.wantError == "" && err != nil || tt.wantError != "" && (err == nil || !strings.Contains(err.Error(), tt.wantError)) {
				t.Errorf("kill = %v, want error containing %q", err, tt.wantError)
			}
		})
	}
}
