package extensions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"time"

	"golang.org/x/term"
)

// LocalTerminalOperation attaches the caller's terminal to a local program.
const LocalTerminalOperation = "local.terminal"

// LocalTerminalRequest describes an argv invocation in the caller's directory.
type LocalTerminalRequest struct {
	Executable string            `json:"executable"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	TimeoutMS  int64             `json:"timeout_ms"`
}

// LocalTerminalResult carries process status without capturing terminal output.
type LocalTerminalResult struct {
	ExitCode int    `json:"exit_code"`
	Failure  string `json:"failure,omitempty"`
}

// OpensLocalTerminal reports whether an action declares interactive local execution.
func (a Action) OpensLocalTerminal() bool {
	return slices.Contains(a.HostOperations, LocalTerminalOperation)
}

func (r LocalTerminalRequest) validate() error {
	if strings.TrimSpace(r.Executable) == "" || len(r.Executable) > 4096 || strings.ContainsAny(r.Executable, "\x00\r\n") {
		return fmt.Errorf("invalid terminal executable")
	}
	if r.TimeoutMS <= 0 || r.TimeoutMS > (30*time.Minute).Milliseconds() {
		return fmt.Errorf("terminal timeout must be greater than zero and at most 30 minutes")
	}
	if len(r.Args) > 128 || len(r.Env) > 128 {
		return fmt.Errorf("too many terminal arguments or environment variables")
	}
	for _, arg := range r.Args {
		if len(arg) > 16384 || strings.ContainsRune(arg, 0) {
			return fmt.Errorf("invalid terminal argument")
		}
	}
	for key, value := range r.Env {
		if key == "" || len(key) > 128 || strings.ContainsAny(key, "=\x00\r\n") ||
			len(value) > 16384 || strings.ContainsRune(value, 0) {
			return fmt.Errorf("invalid terminal environment entry")
		}
	}
	return nil
}

// RunLocalTerminal runs the requested executable without a shell and attaches
// terminal input and output. A child exit status is returned in the result.
func RunLocalTerminal(ctx context.Context, request LocalTerminalRequest, stdin *os.File, output io.Writer) (_ LocalTerminalResult, err error) {
	if err := request.validate(); err != nil {
		return LocalTerminalResult{}, err
	}
	if stdin == nil {
		return LocalTerminalResult{}, fmt.Errorf("interactive local execution requires a terminal on stdin")
	}
	fd := int(stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return LocalTerminalResult{}, fmt.Errorf("interactive local execution requires a terminal on stdin: %w", err)
	}
	defer func() {
		if restoreErr := term.Restore(fd, state); restoreErr != nil && err == nil {
			err = fmt.Errorf("restore terminal settings: %w", restoreErr)
		}
	}()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(request.TimeoutMS)*time.Millisecond)
	defer cancel()

	// #nosec G204 -- Enabled native plugins provide argv explicitly, without a shell.
	cmd := exec.CommandContext(ctx, request.Executable, request.Args...)
	cmd.Env = localToolEnv()
	for key, value := range request.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, output, output
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	if err == nil {
		return LocalTerminalResult{}, nil
	}
	var exit *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return LocalTerminalResult{ExitCode: 130, Failure: "Terminal command canceled."}, nil
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return LocalTerminalResult{ExitCode: 124, Failure: "Terminal command timed out."}, nil
	case errors.As(err, &exit):
		return LocalTerminalResult{ExitCode: exit.ExitCode()}, nil
	default:
		return LocalTerminalResult{}, fmt.Errorf("run terminal executable: %w", err)
	}
}
