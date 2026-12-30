package extensions

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLocalTerminalRejectsInvalidArgumentsAndNonTTY(t *testing.T) {
	request := LocalTerminalRequest{Executable: "example", TimeoutMS: time.Second.Milliseconds()}
	for _, invalid := range []LocalTerminalRequest{
		{Executable: "example", TimeoutMS: (31 * time.Minute).Milliseconds()},
		{Executable: "example", TimeoutMS: 1, Args: []string{"invalid\x00arg"}},
		{Executable: "example", TimeoutMS: 1, Env: map[string]string{"NAME=VALUE": "invalid"}},
	} {
		if err := invalid.validate(); err == nil {
			t.Fatal("invalid terminal request passed validation")
		}
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = reader.Close()
		_ = writer.Close()
	}()
	if _, err := RunLocalTerminal(t.Context(), request, reader, io.Discard); err == nil || !strings.Contains(err.Error(), "requires a terminal") {
		t.Fatalf("expected TTY requirement before starting a process, got %v", err)
	}
}
