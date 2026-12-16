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
	"sync"
	"time"

	"github.com/spf13/cobra"
)

const (
	serveProtocolVersion = 1
	serveToolName        = "fab"
	serveReadBufSize     = 64 * 1024
	serveMaxLineBytes    = 16 * 1024 * 1024
	serveMaxCaptureBytes = 16 * 1024 * 1024
)

type serveBanner struct {
	Protocol int    `json:"protocol"`
	Tool     string `json:"tool"`
	Version  string `json:"version"`
}

type serveRequest struct {
	ID        uint64   `json:"id"`
	Args      []string `json:"args"`
	Dir       string   `json:"dir,omitempty"`
	Stdin     []byte   `json:"stdin_b64,omitempty"`
	EnvUnset  []string `json:"env_unset,omitempty"`
	TimeoutMS int      `json:"timeout_ms,omitempty"`
}

type serveResponse struct {
	ID       uint64 `json:"id"`
	ExitCode int    `json:"exit_code"`
	Stdout   []byte `json:"stdout_b64,omitempty"`
	Stderr   []byte `json:"stderr_b64,omitempty"`
}

type serveExecutor func(ctx context.Context, args []string, inR io.Reader, outW, errW io.Writer) int

type savedEnv struct {
	name    string
	value   string
	existed bool
}

// serveCmd registers the hidden `fab serve --stdio` NDJSON v1 IPC worker.
// Excluded from `--help` and `help-dump` via Hidden: true.
func serveCmd() *cobra.Command {
	var stdio bool
	cmd := &cobra.Command{
		Use:           "serve",
		Short:         "Run persistent NDJSON v1 worker over stdio (internal IPC)",
		Hidden:        true,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !stdio {
				return &exitCodeError{code: 2, msg: "--stdio flag is required"}
			}
			return serveStdio()
		},
	}
	cmd.Flags().BoolVar(&stdio, "stdio", false, "Serve NDJSON v1 requests over stdin/stdout")
	return cmd
}

// serveStdio isolates the NDJSON protocol streams from os.Stdout so stray writes
// outside a request can never corrupt wire framing, then runs the request loop.
func serveStdio() error {
	protoIn := os.Stdin
	protoOut := os.Stdout
	os.Stdout = os.Stderr
	defer func() { os.Stdout = protoOut }()

	return runServeStdio(protoIn, protoOut, runWithContext)
}

// runServeStdio implements the frozen NDJSON v1 request/response loop over
// protoIn and protoOut using execFn for per-request command execution.
func runServeStdio(protoIn io.Reader, protoOut io.Writer, execFn serveExecutor) error {
	reader := bufio.NewReaderSize(protoIn, serveReadBufSize)
	writer := bufio.NewWriter(protoOut)

	banner := serveBanner{
		Protocol: serveProtocolVersion,
		Tool:     serveToolName,
		Version:  version,
	}
	if err := writeServeJSON(writer, banner); err != nil {
		return err
	}

	for {
		line, tooLong, readErr := readBoundedLine(reader, serveMaxLineBytes)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return readErr
		}

		if tooLong {
			resp := serveResponse{
				ID:       0,
				ExitCode: 2,
				Stderr:   []byte("request line exceeds 16 MiB limit"),
			}
			if err := writeServeJSON(writer, resp); err != nil {
				return err
			}
		} else if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			resp, panicked := handleServeLine(trimmed, execFn)
			if err := writeServeJSON(writer, resp); err != nil {
				return err
			}
			if panicked {
				return &exitCodeError{code: 1}
			}
		}

		if errors.Is(readErr, io.EOF) {
			return nil
		}
	}
}

func handleServeLine(line []byte, execFn serveExecutor) (serveResponse, bool) {
	var req serveRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return serveResponse{
			ID:       0,
			ExitCode: 2,
			Stderr:   []byte(fmt.Sprintf("invalid request JSON: %s", err)),
		}, false
	}
	return executeServeRequest(req, execFn)
}

func executeServeRequest(req serveRequest, execFn serveExecutor) (serveResponse, bool) {
	if len(req.Args) > 0 && req.Args[0] == "serve" {
		return serveResponse{
			ID:       req.ID,
			ExitCode: 2,
			Stderr:   []byte("serve cannot be invoked recursively"),
		}, false
	}

	restoreDir, err := applyRequestDir(req.Dir)
	if err != nil {
		return serveResponse{
			ID:       req.ID,
			ExitCode: 1,
			Stderr:   []byte(err.Error()),
		}, false
	}
	defer restoreDir()

	restoreEnv := applyEnvUnset(req.EnvUnset)
	defer restoreEnv()

	ctx := context.Background()
	if req.TimeoutMS > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutMS)*time.Millisecond)
		defer cancel()
	}

	exitCode, stdout, stderr, panicVal, panicked := runWithCapturedStdio(ctx, req.Args, req.Stdin, execFn)
	if panicked {
		exitCode = 1
		panicLine := fmt.Sprintf("panic: %v\n", panicVal)
		stderr = append(stderr, panicLine...)
	}

	return serveResponse{
		ID:       req.ID,
		ExitCode: exitCode,
		Stdout:   stdout,
		Stderr:   stderr,
	}, panicked
}

type stdioPipes struct {
	inR, inW   *os.File
	outR, outW *os.File
	errR, errW *os.File
}

func openStdioPipes() (*stdioPipes, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		_ = outR.Close()
		_ = outW.Close()
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}
	return &stdioPipes{inR: inR, inW: inW, outR: outR, outW: outW, errR: errR, errW: errW}, nil
}

// runWithCapturedStdio swaps os.Stdin/os.Stdout/os.Stderr with os.Pipe pairs
// and concurrent 16 MiB-capped drain goroutines so both Cobra writers and raw
// os.Stdout/os.Stderr or inherited child output are captured without deadlock.
func runWithCapturedStdio(
	ctx context.Context,
	args []string,
	stdinData []byte,
	execFn serveExecutor,
) (exitCode int, stdout, stderr []byte, panicVal any, panicked bool) {
	pipes, err := openStdioPipes()
	if err != nil {
		return 1, nil, []byte(err.Error()), nil, false
	}

	var ioWG sync.WaitGroup
	ioWG.Add(3)
	go func() {
		defer ioWG.Done()
		if len(stdinData) > 0 {
			_, _ = pipes.inW.Write(stdinData)
		}
		_ = pipes.inW.Close()
	}()
	go func() {
		defer ioWG.Done()
		stdout = drainPipeCapped(pipes.outR, serveMaxCaptureBytes)
	}()
	go func() {
		defer ioWG.Done()
		stderr = drainPipeCapped(pipes.errR, serveMaxCaptureBytes)
	}()

	origIn, origOut, origErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = pipes.inR, pipes.outW, pipes.errW

	func() {
		defer func() {
			if r := recover(); r != nil {
				panicked = true
				panicVal = r
			}
		}()
		exitCode = execFn(ctx, args, pipes.inR, pipes.outW, pipes.errW)
	}()

	os.Stdin, os.Stdout, os.Stderr = origIn, origOut, origErr
	_ = pipes.outW.Close()
	_ = pipes.errW.Close()
	_ = pipes.inR.Close()
	ioWG.Wait()
	_ = pipes.outR.Close()
	_ = pipes.errR.Close()

	return exitCode, stdout, stderr, panicVal, panicked
}

func drainPipeCapped(r io.Reader, maxBytes int) []byte {
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, io.LimitReader(r, int64(maxBytes)))
	_, _ = io.Copy(io.Discard, r)
	return buf.Bytes()
}

func applyRequestDir(dir string) (func(), error) {
	if dir == "" {
		return func() {}, nil
	}
	origWD, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	if err := os.Chdir(dir); err != nil {
		return nil, err
	}
	return func() { _ = os.Chdir(origWD) }, nil
}

func applyEnvUnset(names []string) func() {
	if len(names) == 0 {
		return func() {}
	}
	saved := make([]savedEnv, 0, len(names))
	for _, name := range names {
		val, existed := os.LookupEnv(name)
		saved = append(saved, savedEnv{name: name, value: val, existed: existed})
		_ = os.Unsetenv(name)
	}
	return func() {
		for i := len(saved) - 1; i >= 0; i-- {
			if saved[i].existed {
				_ = os.Setenv(saved[i].name, saved[i].value)
			} else {
				_ = os.Unsetenv(saved[i].name)
			}
		}
	}
}

// readBoundedLine reads one newline-delimited line from r up to maxBytes.
// When a line exceeds maxBytes, it drains and discards the rest of that line
// through the next newline (or EOF) and reports tooLong=true so framing stays
// aligned for subsequent requests.
func readBoundedLine(r *bufio.Reader, maxBytes int) (line []byte, tooLong bool, err error) {
	var buf bytes.Buffer
	for {
		chunk, sliceErr := r.ReadSlice('\n')
		if !tooLong {
			if buf.Len()+len(chunk) > maxBytes {
				tooLong = true
				buf.Reset()
			} else {
				buf.Write(chunk)
			}
		}
		if errors.Is(sliceErr, bufio.ErrBufferFull) {
			continue
		}
		if tooLong {
			return nil, true, sliceErr
		}
		return buf.Bytes(), false, sliceErr
	}
}

func writeServeJSON(w *bufio.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if err := w.WriteByte('\n'); err != nil {
		return err
	}
	return w.Flush()
}
