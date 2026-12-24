package commandrunner

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestExecutor_ExecuteHostCommand(t *testing.T) {
	config := DefaultConfig()

	tests := []struct {
		name         string
		command      string
		mockOutput   string
		mockError    error
		wantErr      bool
		wantTruncate bool
	}{
		{
			name:       "successful execution",
			command:    "uptime",
			mockOutput: "12:00:00 up 1 day",
			mockError:  nil,
			wantErr:    false,
		},
		{
			name:       "invalid command",
			command:    "rm -rf /",
			mockOutput: "",
			mockError:  nil,
			wantErr:    true,
		},
		{
			name:         "output too large - truncation",
			command:      "uptime",
			mockOutput:   strings.Repeat("x", config.MaxOutputSize+1000),
			mockError:    nil,
			wantErr:      false,
			wantTruncate: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &MockSSHClient{
				ExecuteFunc: func(ctx context.Context, host, command string) (string, error) {
					return tt.mockOutput, tt.mockError
				},
			}

			executor := NewExecutor(config, mockClient, nil) // nil API client for SSH-only tests
			result := executor.ExecuteHostCommand(context.Background(), "test-host", tt.command)

			if (result.Error != nil) != tt.wantErr {
				t.Errorf("ExecuteHostCommand() error = %v, wantErr %v", result.Error, tt.wantErr)
			}

			if result.Truncated != tt.wantTruncate {
				t.Errorf("ExecuteHostCommand() truncated = %v, want %v", result.Truncated, tt.wantTruncate)
			}

			if !tt.wantErr && result.Output != tt.mockOutput && !tt.wantTruncate {
				t.Errorf("ExecuteHostCommand() output = %v, want %v", result.Output, tt.mockOutput)
			}

			if tt.wantTruncate && len(result.Output) != config.MaxOutputSize {
				t.Errorf("ExecuteHostCommand() truncated output length = %d, want %d", len(result.Output), config.MaxOutputSize)
			}
		})
	}
}

func TestExecutor_ContextTimeout(t *testing.T) {
	config := DefaultConfig()
	config.Timeout = 1 * time.Millisecond // Very short timeout

	mockClient := &MockSSHClient{
		ExecuteFunc: func(ctx context.Context, host, command string) (string, error) {
			// Simulate slow command
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(100 * time.Millisecond):
				return "slow output", nil
			}
		},
	}

	executor := NewExecutor(config, mockClient, nil) // nil API client for SSH-only tests
	result := executor.ExecuteHostCommand(context.Background(), "test-host", "uptime")

	if result.Error == nil {
		t.Error("Expected timeout error, got nil")
	}
}

func TestCustomContainerCommandKeepsShellInsideContainer(t *testing.T) {
	const command = "printf '%s' hello && uname -s"
	sshClient := &MockSSHClient{ExecuteContainerFunc: func(_ context.Context, host string, id int, argv string) (string, error) {
		if host != "pve" || id != 101 || argv != `/bin/sh -c 'printf '\''%s'\'' hello && uname -s'` {
			t.Fatalf("unexpected container route or shell argument: %s %d %q", host, id, argv)
		}
		return "helloLinux", nil
	}}
	executor := NewExecutor(DefaultConfig(), sshClient, nil)
	result := executor.ExecuteCustomContainerCommand(t.Context(), "pve", 101, command)
	if result.Error != nil || result.Output != "helloLinux" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestExecutorPreservesBoundedOutputOnFailure(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxOutputSize = 7
	sshClient := &MockSSHClient{ExecuteFunc: func(context.Context, string, string) (string, error) {
		return "partial output", fmt.Errorf("failure")
	}}
	executor := NewExecutor(cfg, sshClient, nil)
	result := executor.ExecuteCustomHostCommand(t.Context(), "pve", "printf partial")
	if result.Error == nil || result.Output != "partial" || !result.Truncated || result.ExitCode != -1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}
