package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const serveHelperEnv = "FAB_SERVE_STDIO_TEST_HELPER"

// TestServeStdioHelper is invoked as a subprocess by the integration tests and
// benchmark below to exercise real process stdin/stdout/stderr isolation.
func TestServeStdioHelper(t *testing.T) {
	if os.Getenv(serveHelperEnv) != "1" {
		return
	}
	os.Exit(run([]string{"serve", "--stdio"}, os.Stdout, os.Stderr))
}

type serveClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	stderr *bytes.Buffer
	banner serveBanner
}

func startServeWorker(tb testing.TB) *serveClient {
	tb.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestServeStdioHelper$")
	cmd.Env = append(os.Environ(), serveHelperEnv+"=1", "HOME="+tb.TempDir(), "DO_NOT_TRACK=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		tb.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		tb.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		tb.Fatalf("Start worker: %v", err)
	}

	reader := bufio.NewReaderSize(stdout, serveReadBufSize)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		_ = stdin.Close()
		_ = cmd.Wait()
		tb.Fatalf("read banner: %v (stderr: %s)", err, stderr.String())
	}
	var banner serveBanner
	if err := json.Unmarshal(bytes.TrimSpace(line), &banner); err != nil {
		_ = stdin.Close()
		_ = cmd.Wait()
		tb.Fatalf("unmarshal banner %q: %v", string(line), err)
	}
	return &serveClient{
		cmd:    cmd,
		stdin:  stdin,
		reader: reader,
		stderr: &stderr,
		banner: banner,
	}
}

func (c *serveClient) call(tb testing.TB, req serveRequest) serveResponse {
	tb.Helper()
	data, err := json.Marshal(req)
	if err != nil {
		tb.Fatalf("marshal request: %v", err)
	}
	if _, err := c.stdin.Write(append(data, '\n')); err != nil {
		tb.Fatalf("write request: %v", err)
	}
	line, err := c.reader.ReadBytes('\n')
	if err != nil {
		tb.Fatalf("read response: %v (stderr: %s)", err, c.stderr.String())
	}
	var resp serveResponse
	if err := json.Unmarshal(bytes.TrimSpace(line), &resp); err != nil {
		tb.Fatalf("unmarshal response %q: %v", string(line), err)
	}
	return resp
}

func (c *serveClient) closeAndWait(tb testing.TB) error {
	tb.Helper()
	_ = c.stdin.Close()
	return c.cmd.Wait()
}

func setupTempResolveRepo(t *testing.T, folder string) string {
	t.Helper()
	repo := t.TempDir()
	mustWrite(t, filepath.Join(repo, "fab", "project", "config.yaml"), "project:\n  name: demo\n")
	changeDir := filepath.Join(repo, "fab", "changes", folder)
	mustWrite(t, filepath.Join(changeDir, ".status.yaml"), "id: abcd\nname: "+folder+"\n")
	if err := os.Symlink(filepath.Join("fab", "changes", folder, ".status.yaml"), filepath.Join(repo, ".fab-status.yaml")); err != nil {
		t.Fatalf("symlink .fab-status.yaml: %v", err)
	}
	return repo
}

func TestServeStdio_MissingFlagExitsTwo(t *testing.T) {
	var outBuf, errBuf bytes.Buffer
	if code := run([]string{"serve"}, &outBuf, &errBuf); code != 2 {
		t.Fatalf("run([serve]) = %d, want 2 (stderr: %q)", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "--stdio") {
		t.Errorf("stderr = %q, want mention of --stdio", errBuf.String())
	}
	if code := run([]string{"serve", "extra"}, &outBuf, &errBuf); code != 2 {
		t.Errorf("run([serve extra]) = %d, want 2", code)
	}
}

func TestServeStdio_HiddenFromHelpAndHelpDump(t *testing.T) {
	var helpOut, helpErr bytes.Buffer
	if code := run([]string{"--help"}, &helpOut, &helpErr); code != 0 {
		t.Fatalf("run(--help) = %d, want 0 (stderr: %s)", code, helpErr.String())
	}
	if strings.Contains(helpOut.String(), "\n  serve ") {
		t.Errorf("--help output leaked hidden serve command:\n%s", helpOut.String())
	}

	doc := dumpDoc(newRootCmd(), version)
	for _, node := range doc.Root.Commands {
		if node.Name == "serve" {
			t.Errorf("help-dump leaked hidden serve command: %+v", node)
		}
	}
}

func TestServeStdio_SubprocessRoundTrip(t *testing.T) {
	const folder = "261216-abcd-demo-change"
	resolveRepo := setupTempResolveRepo(t, folder)

	// Separate repo with docs_index configured to exercise docs-index exit 1 & 2
	// through exitCodeError without terminating the persistent worker.
	docsRepo := setupFabRepo(t)
	configureDocs(t, docsRepo)
	mustWrite(t, filepath.Join(docsRepo, "docs/specs/topic.md"), "---\ndescription: Spec topic\n---\n# Spec topic\n")
	if err, _, _ := runDocs(t); err != nil {
		t.Fatalf("initial docs-index: %v", err)
	}

	worker := startServeWorker(t)
	defer func() {
		if worker.cmd.ProcessState == nil {
			_ = worker.stdin.Close()
			_ = worker.cmd.Wait()
		}
	}()

	// 1. Startup banner contract.
	if worker.banner.Protocol != 1 || worker.banner.Tool != "fab" || worker.banner.Version != version {
		t.Fatalf("unexpected banner: %+v (want protocol=1, tool=fab, version=%q)", worker.banner, version)
	}

	// 2. --version round-trip.
	resp := worker.call(t, serveRequest{ID: 1, Args: []string{"--version"}})
	if resp.ID != 1 || resp.ExitCode != 0 || !strings.Contains(string(resp.Stdout), version) {
		t.Errorf("--version response = %+v (stdout=%q, stderr=%q)", resp, string(resp.Stdout), string(resp.Stderr))
	}

	// 3. config show --origin --json.
	resp = worker.call(t, serveRequest{ID: 2, Args: []string{"config", "show", "--origin", "--json"}, Dir: resolveRepo})
	if resp.ID != 2 || resp.ExitCode != 0 || !json.Valid(resp.Stdout) {
		t.Errorf("config show --origin --json: exit=%d stdout=%q stderr=%q", resp.ExitCode, string(resp.Stdout), string(resp.Stderr))
	}

	// 4. config explain --json.
	resp = worker.call(t, serveRequest{ID: 3, Args: []string{"config", "explain", "--json"}, Dir: resolveRepo})
	if resp.ID != 3 || resp.ExitCode != 0 || !json.Valid(resp.Stdout) {
		t.Errorf("config explain --json: exit=%d stdout=%q stderr=%q", resp.ExitCode, string(resp.Stdout), string(resp.Stderr))
	}

	// 5. resolve --folder with dir pointing to temp fab repo.
	resp = worker.call(t, serveRequest{ID: 4, Args: []string{"resolve", "--folder"}, Dir: resolveRepo})
	if resp.ID != 4 || resp.ExitCode != 0 || strings.TrimSpace(string(resp.Stdout)) != folder {
		t.Errorf("resolve --folder: exit=%d stdout=%q stderr=%q, want %q", resp.ExitCode, string(resp.Stdout), string(resp.Stderr), folder)
	}

	// 6. Operational error (exit 1) and usage error (exit 2).
	resp = worker.call(t, serveRequest{ID: 5, Args: []string{"resolve", "definitely-not-a-real-change-xyz"}, Dir: resolveRepo})
	if resp.ID != 5 || resp.ExitCode != 1 || len(resp.Stderr) == 0 {
		t.Errorf("operational error: exit=%d stderr=%q, want exit 1", resp.ExitCode, string(resp.Stderr))
	}
	resp = worker.call(t, serveRequest{ID: 6, Args: []string{"score", "--nope"}})
	if resp.ID != 6 || resp.ExitCode != 2 || len(resp.Stderr) == 0 {
		t.Errorf("usage error: exit=%d stderr=%q, want exit 2", resp.ExitCode, string(resp.Stderr))
	}

	// 7. Domain exit codes via exitCodeError (docs-index --check --json tier 1 & tier 2)
	// MUST NOT kill the worker and MUST keep stderr empty (no "ERROR:" prefix).
	mustWrite(t, filepath.Join(docsRepo, "docs/specs/new.md"), "---\ndescription: New topic\n---\n# New\n")
	resp = worker.call(t, serveRequest{ID: 7, Args: []string{"docs-index", "docs/specs", "--check", "--json"}, Dir: docsRepo})
	if resp.ID != 7 || resp.ExitCode != 1 || !json.Valid(resp.Stdout) || len(resp.Stderr) != 0 {
		t.Errorf("docs-index tier 1: exit=%d stdout=%q stderr=%q", resp.ExitCode, string(resp.Stdout), string(resp.Stderr))
	}
	// Regenerate then delete file to trip tier 2 (destructive loss → exit 2).
	resp = worker.call(t, serveRequest{ID: 8, Args: []string{"docs-index", "docs/specs"}, Dir: docsRepo})
	if resp.ExitCode != 0 {
		t.Fatalf("docs-index regen failed: exit=%d stderr=%q", resp.ExitCode, string(resp.Stderr))
	}
	if err := os.Remove(filepath.Join(docsRepo, "docs/specs/new.md")); err != nil {
		t.Fatal(err)
	}
	resp = worker.call(t, serveRequest{ID: 9, Args: []string{"docs-index", "docs/specs", "--check", "--json"}, Dir: docsRepo})
	if resp.ID != 9 || resp.ExitCode != 2 || !json.Valid(resp.Stdout) || len(resp.Stderr) != 0 {
		t.Errorf("docs-index tier 2: exit=%d stdout=%q stderr=%q", resp.ExitCode, string(resp.Stdout), string(resp.Stderr))
	}

	// 8. Recursive serve guard (exit 2, exact stderr, worker stays alive).
	resp = worker.call(t, serveRequest{ID: 10, Args: []string{"serve", "--stdio"}})
	if resp.ID != 10 || resp.ExitCode != 2 || string(resp.Stderr) != "serve cannot be invoked recursively" {
		t.Errorf("recursive serve: exit=%d stderr=%q", resp.ExitCode, string(resp.Stderr))
	}

	// 9. Nonexistent dir returns exit 1 and leaves worker alive.
	resp = worker.call(t, serveRequest{ID: 11, Args: []string{"--version"}, Dir: filepath.Join(t.TempDir(), "does-not-exist")})
	if resp.ID != 11 || resp.ExitCode != 1 || len(resp.Stderr) == 0 {
		t.Errorf("bad dir: exit=%d stderr=%q", resp.ExitCode, string(resp.Stderr))
	}

	// 10. Empty/omitted args MUST NOT fall back to os.Args[1:] (`serve --stdio`).
	resp = worker.call(t, serveRequest{ID: 12, Args: nil})
	if resp.ID != 12 || resp.ExitCode != 0 {
		t.Errorf("nil args: exit=%d stderr=%q", resp.ExitCode, string(resp.Stderr))
	}

	// 11. Blank line ignored + malformed JSON returns id=0, exit=2 without killing worker.
	if _, err := worker.stdin.Write([]byte("\n   \n{not-valid-json\n")); err != nil {
		t.Fatalf("write malformed line: %v", err)
	}
	badLine, err := worker.reader.ReadBytes('\n')
	if err != nil {
		t.Fatalf("read malformed response: %v", err)
	}
	var badResp serveResponse
	if err := json.Unmarshal(bytes.TrimSpace(badLine), &badResp); err != nil {
		t.Fatalf("unmarshal malformed response: %v", err)
	}
	if badResp.ID != 0 || badResp.ExitCode != 2 || len(badResp.Stderr) == 0 {
		t.Errorf("malformed JSON response = %+v", badResp)
	}

	// 12. Worker still alive after every error path.
	resp = worker.call(t, serveRequest{ID: 13, Args: []string{"--version"}})
	if resp.ID != 13 || resp.ExitCode != 0 {
		t.Errorf("post-error --version: exit=%d stderr=%q", resp.ExitCode, string(resp.Stderr))
	}

	// 13. Clean EOF shutdown → exit 0.
	if err := worker.closeAndWait(t); err != nil {
		t.Fatalf("EOF shutdown exited non-zero: %v (stderr: %s)", err, worker.stderr.String())
	}
}

func runInProcessServe(t *testing.T, input string, execFn serveExecutor) (serveBanner, []serveResponse, error) {
	t.Helper()
	var out bytes.Buffer
	err := runServeStdio(strings.NewReader(input), &out, execFn)

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) == 0 || lines[0] == "" {
		t.Fatalf("no output written (err=%v)", err)
	}
	var banner serveBanner
	if uerr := json.Unmarshal([]byte(lines[0]), &banner); uerr != nil {
		t.Fatalf("unmarshal banner %q: %v", lines[0], uerr)
	}
	resps := make([]serveResponse, 0, len(lines)-1)
	for _, l := range lines[1:] {
		if l == "" {
			continue
		}
		var r serveResponse
		if uerr := json.Unmarshal([]byte(l), &r); uerr != nil {
			t.Fatalf("unmarshal response %q: %v", l, uerr)
		}
		resps = append(resps, r)
	}
	return banner, resps, err
}

func mustMarshalLine(t *testing.T, req serveRequest) string {
	t.Helper()
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b) + "\n"
}

func TestServeStdio_EnvUnsetAndRestore(t *testing.T) {
	t.Setenv("FAB_TEST_KEEP", "keep-val")
	t.Setenv("FAB_TEST_DROP", "drop-val")
	_ = os.Unsetenv("FAB_TEST_ABSENT")

	var seenKeep, seenDrop string
	var dropExisted, absentExisted bool

	execFn := func(_ context.Context, _ []string, _ io.Reader, _, _ io.Writer) int {
		seenKeep = os.Getenv("FAB_TEST_KEEP")
		seenDrop, dropExisted = os.LookupEnv("FAB_TEST_DROP")
		_, absentExisted = os.LookupEnv("FAB_TEST_ABSENT")
		return 0
	}

	input := mustMarshalLine(t, serveRequest{
		ID:       1,
		Args:     []string{"noop"},
		EnvUnset: []string{"FAB_TEST_DROP", "FAB_TEST_ABSENT", "FAB_TEST_DROP"},
	})
	_, resps, err := runInProcessServe(t, input, execFn)
	if err != nil || len(resps) != 1 || resps[0].ExitCode != 0 {
		t.Fatalf("err=%v resps=%+v", err, resps)
	}
	if seenKeep != "keep-val" {
		t.Errorf("FAB_TEST_KEEP inside request = %q, want keep-val", seenKeep)
	}
	if dropExisted || seenDrop != "" {
		t.Errorf("FAB_TEST_DROP should be unset inside request, got (%q, %v)", seenDrop, dropExisted)
	}
	if absentExisted {
		t.Errorf("FAB_TEST_ABSENT should remain unset inside request")
	}
	if got := os.Getenv("FAB_TEST_DROP"); got != "drop-val" {
		t.Errorf("FAB_TEST_DROP not restored after request: got %q, want drop-val", got)
	}
	if _, ok := os.LookupEnv("FAB_TEST_ABSENT"); ok {
		t.Errorf("FAB_TEST_ABSENT should remain absent after request")
	}
}

func TestServeStdio_StdinAndRawStdioCapture(t *testing.T) {
	payload := []byte{0x00, 0x01, 0xff, 'h', 'e', 'l', 'l', 'o', '\n'}
	execFn := func(_ context.Context, _ []string, _ io.Reader, outW, errW io.Writer) int {
		gotIn, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(errW, "read stdin: %v", err)
			return 1
		}
		_, _ = os.Stdout.Write(gotIn)
		_, _ = outW.Write([]byte("-via-outW"))
		_, _ = fmt.Fprint(os.Stderr, "raw-err-")
		_, _ = fmt.Fprint(errW, "via-errW")
		return 0
	}

	input := mustMarshalLine(t, serveRequest{ID: 7, Args: []string{"echo"}, Stdin: payload})
	_, resps, err := runInProcessServe(t, input, execFn)
	if err != nil || len(resps) != 1 {
		t.Fatalf("err=%v resps=%+v", err, resps)
	}
	wantOut := append(append([]byte{}, payload...), []byte("-via-outW")...)
	if !bytes.Equal(resps[0].Stdout, wantOut) {
		t.Errorf("stdout = %x, want %x", resps[0].Stdout, wantOut)
	}
	if string(resps[0].Stderr) != "raw-err-via-errW" {
		t.Errorf("stderr = %q, want raw-err-via-errW", string(resps[0].Stderr))
	}
}

func TestServeStdio_LargePayload(t *testing.T) {
	largeIn := bytes.Repeat([]byte("A"), 160*1024)
	largeOut := bytes.Repeat([]byte("B"), 256*1024)

	execFn := func(_ context.Context, _ []string, inR io.Reader, outW, _ io.Writer) int {
		got, err := io.ReadAll(inR)
		if err != nil || !bytes.Equal(got, largeIn) {
			return 1
		}
		_, _ = outW.Write(largeOut)
		return 0
	}

	input := mustMarshalLine(t, serveRequest{ID: 42, Args: []string{"large"}, Stdin: largeIn})
	_, resps, err := runInProcessServe(t, input, execFn)
	if err != nil || len(resps) != 1 || resps[0].ExitCode != 0 {
		t.Fatalf("err=%v resps=%+v", err, resps)
	}
	if !bytes.Equal(resps[0].Stdout, largeOut) {
		t.Errorf("large stdout len=%d, want %d", len(resps[0].Stdout), len(largeOut))
	}
}

func TestServeStdio_PipeDrainCapNoDeadlock(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	const capBytes = 1024
	const writeBytes = 256 * 1024 // well above OS pipe buffer and capBytes

	done := make(chan []byte, 1)
	go func() {
		done <- drainPipeCapped(r, capBytes)
	}()

	chunk := bytes.Repeat([]byte("x"), writeBytes)
	if _, err := w.Write(chunk); err != nil {
		t.Fatalf("write to pipe failed: %v", err)
	}
	_ = w.Close()

	select {
	case got := <-done:
		if len(got) != capBytes {
			t.Errorf("captured %d bytes, want %d", len(got), capBytes)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("drainPipeCapped deadlocked on output exceeding cap")
	}
	_ = r.Close()
}

func TestServeStdio_OversizedLineBounded(t *testing.T) {
	const limit = 64
	oversized := strings.Repeat("z", limit+32) + "\n"
	valid := `{"id":2,"args":["ok"]}` + "\n"
	reader := bufio.NewReaderSize(strings.NewReader(oversized+valid), 32)

	line, tooLong, err := readBoundedLine(reader, limit)
	if err != nil || !tooLong || line != nil {
		t.Fatalf("first read = (%q, %v, %v), want (nil, true, nil)", string(line), tooLong, err)
	}

	line, tooLong, err = readBoundedLine(reader, limit)
	if err != nil || tooLong || string(line) != valid {
		t.Fatalf("second read = (%q, %v, %v), want (%q, false, nil)", string(line), tooLong, err, valid)
	}
}

func TestServeStdio_TimeoutContext(t *testing.T) {
	execFn := func(ctx context.Context, _ []string, _ io.Reader, _, errW io.Writer) int {
		select {
		case <-ctx.Done():
			fmt.Fprint(errW, ctx.Err().Error())
			return 1
		case <-time.After(5 * time.Second):
			return 0
		}
	}

	input := mustMarshalLine(t, serveRequest{ID: 9, Args: []string{"slow"}, TimeoutMS: 30})
	_, resps, err := runInProcessServe(t, input, execFn)
	if err != nil || len(resps) != 1 {
		t.Fatalf("err=%v resps=%+v", err, resps)
	}
	if resps[0].ExitCode != 1 || !strings.Contains(string(resps[0].Stderr), context.DeadlineExceeded.Error()) {
		t.Errorf("timeout response = %+v (stderr=%q)", resps[0], string(resps[0].Stderr))
	}
}

func TestServeStdio_PanicContainment(t *testing.T) {
	calls := 0
	execFn := func(_ context.Context, _ []string, _ io.Reader, _, _ io.Writer) int {
		calls++
		panic("boom-in-worker")
	}

	// Queue two requests; after request 1 panics, the worker must respond,
	// flush, and exit 1 without executing request 2.
	input := mustMarshalLine(t, serveRequest{ID: 55, Args: []string{"crash"}}) +
		mustMarshalLine(t, serveRequest{ID: 56, Args: []string{"never-run"}})

	_, resps, err := runInProcessServe(t, input, execFn)
	var ec *exitCodeError
	if !errors.As(err, &ec) || ec.code != 1 {
		t.Fatalf("panic exit err = %v, want *exitCodeError{code: 1}", err)
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1 (worker must stop after panic)", calls)
	}
	if len(resps) != 1 || resps[0].ID != 55 || resps[0].ExitCode != 1 || !strings.Contains(string(resps[0].Stderr), "boom-in-worker") {
		t.Errorf("panic response = %+v (stderr=%q)", resps, string(resps[0].Stderr))
	}
}

func TestServeStdio_UnterminatedFinalLine(t *testing.T) {
	execFn := func(_ context.Context, _ []string, _ io.Reader, outW, _ io.Writer) int {
		_, _ = outW.Write([]byte("final-ok"))
		return 0
	}

	// No trailing newline before EOF.
	raw, _ := json.Marshal(serveRequest{ID: 99, Args: []string{"last"}})
	_, resps, err := runInProcessServe(t, string(raw), execFn)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(resps) != 1 || resps[0].ID != 99 || resps[0].ExitCode != 0 || string(resps[0].Stdout) != "final-ok" {
		t.Errorf("final line response = %+v", resps)
	}
}

func BenchmarkServeStdioRoundTrip(b *testing.B) {
	worker := startServeWorker(b)
	defer func() {
		if err := worker.closeAndWait(b); err != nil {
			b.Fatalf("close worker: %v", err)
		}
	}()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp := worker.call(b, serveRequest{ID: uint64(i + 1), Args: []string{"--version"}})
		if resp.ExitCode != 0 {
			b.Fatalf("iter %d: exit=%d stderr=%q", i, resp.ExitCode, string(resp.Stderr))
		}
	}
}
