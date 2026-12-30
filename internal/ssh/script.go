package ssh

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
)

// ExecuteScript sends shell input over stdin and returns combined output.
func (c *SSHClientImpl) ExecuteScript(ctx context.Context, host, command, script string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	client, cleanup, err := c.dialHostContext(ctx, host)
	if err != nil {
		return "", err
	}
	defer func() { _ = client.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	if cleanup != nil {
		defer cleanup()
	}
	session, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("open SSH script session: %w", err)
	}
	defer func() { _ = session.Close() }()
	var output scriptOutput
	session.Stdin = strings.NewReader(script)
	session.Stdout, session.Stderr = &output, &output
	finished := make(chan error, 1)
	go func() { finished <- session.Run(command) }()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case err := <-finished:
		return output.String(), err
	}
}

type scriptOutput struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (o *scriptOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	const maxOutput = 16 << 10
	_, _ = o.data.Write(p[:min(len(p), maxOutput-o.data.Len())])
	return len(p), nil
}

func (o *scriptOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.data.String()
}
