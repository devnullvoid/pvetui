package ssh

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	gossh "golang.org/x/crypto/ssh"
)

func TestExecuteScriptSendsInputWithoutExecutingItLocally(t *testing.T) {
	identity, _ := generateTestKey(t)
	keyFile := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(keyFile, identity, 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := gossh.ParsePrivateKey(identity)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &gossh.ServerConfig{PublicKeyCallback: func(gossh.ConnMetadata, gossh.PublicKey) (*gossh.Permissions, error) {
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const expected = "fixture shell input\n"
	done := make(chan error, 1)
	go func() { done <- readMockScript(listener, cfg, expected) }()
	host, rawPort, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatal(err)
	}
	client := NewCommandClient(SSHClientConfig{Username: "fixture", KeyPath: keyFile, Port: port, Timeout: time.Second})
	output, err := client.ExecuteScript(ctx, host, "sh -s", expected)
	if err != nil || output != "mock-script-ok" {
		t.Fatalf("script returned %q (%v)", output, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func readMockScript(listener net.Listener, cfg *gossh.ServerConfig, expected string) error {
	conn, err := listener.Accept()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	server, channels, requests, err := gossh.NewServerConn(conn, cfg)
	if err != nil {
		return err
	}
	defer func() { _ = server.Close() }()
	go gossh.DiscardRequests(requests)
	requested := <-channels
	if requested == nil {
		return fmt.Errorf("missing SSH channel")
	}
	channel, commands, err := requested.Accept()
	if err != nil {
		return err
	}
	defer func() { _ = channel.Close() }()
	command := <-commands
	if command == nil || command.Type != "exec" {
		return fmt.Errorf("missing SSH exec")
	}
	if err := command.Reply(true, nil); err != nil {
		return err
	}
	input, err := io.ReadAll(channel)
	if err != nil || string(input) != expected {
		return fmt.Errorf("unexpected SSH stdin: %q (%v)", input, err)
	}
	if _, err := io.WriteString(channel, "mock-script-ok"); err != nil {
		return err
	}
	_, err = channel.SendRequest("exit-status", false, gossh.Marshal(struct{ Status uint32 }{}))
	return err
}

func TestSSHHandshakeHonorsContext(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	// Accept TCP without sending an SSH banner to simulate a stalled server.
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err == nil {
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			_, _ = io.Copy(io.Discard, conn)
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, key := generateTestKey(t)
	config := &gossh.ClientConfig{User: "fixture", HostKeyCallback: gossh.FixedHostKey(key)}
	if _, err := dialSSHContext(ctx, listener.Addr().String(), config); err != context.DeadlineExceeded {
		t.Fatalf("stalled SSH handshake returned %v", err)
	}
	<-done
}
