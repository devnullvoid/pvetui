package extensions

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRunPlugin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test fixtures use a POSIX shell executable")
	}
	t.Setenv("PVETUI_TEST_SECRET", "private")
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, "local.pub"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, script string
		wantError    bool
	}{
		{"result", `read -r request; [ -n "$HOME" ] && [ -f "$HOME/local.pub" ] && [ -z "$PVETUI_TEST_SECRET" ] && printf '{"rows":[0]}'`, false},
		{"invalid result", `printf '{"rows":[0]}{}'`, true},
		{"nonzero exit", `exit 6`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testPlugin(t, tc.script)
			result := struct{ Rows []int }{}
			err := Run(t.Context(), dir, Action{ID: "list", Scope: "node"}, struct{}{}, &result)
			if (err != nil) != tc.wantError {
				t.Fatalf("Run returned %v, want error %v", err, tc.wantError)
			}
			if !tc.wantError && (len(result.Rows) != 1 || result.Rows[0] != 0) {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}

func TestRunPluginCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test fixtures use a POSIX shell executable")
	}
	dir := testPlugin(t, "exec /bin/sleep 10")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err := Run(ctx, dir, Action{ID: "list", Scope: "node"}, struct{}{}, new(any))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run returned %v, want deadline exceeded", err)
	}
}

func testPlugin(t *testing.T, script string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "guest-insights")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const manifest = `{"protocol_version":1,"id":"guest-insights","name":"Guest Insights","actions":[{"id":"list","label":"List","scope":"node"}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	// #nosec G306 -- The test fixture is a private executable.
	if err := os.WriteFile(filepath.Join(dir, "plugin"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExchangeStreamsAndRestrictsHostRequests(t *testing.T) {
	fromPlugin := strings.NewReader(`{"type":"progress","message":"working"}
{"type":"host_request","id":"probe","operation":"unexpected"}
{"type":"host_request","id":"inventory","operation":"node.guests"}
{"type":"result","result":{"columns":["ID"],"rows":[["101"]]}}
`)
	toPlugin := &testInputPipe{}
	var messages []string
	var result Table
	err := exchange(toPlugin, fromPlugin, []byte(`{"action":"list"}`), &result, func(line string) {
		messages = append(messages, line)
	}, func(event pluginEvent) (any, error) {
		if event.Operation != "node.guests" {
			return nil, errors.New("host operation not granted")
		}
		return []Guest{{ID: 101, Type: "lxc"}}, nil
	})
	if err != nil || !toPlugin.closed || !slices.Equal(messages, []string{"working"}) || len(result.Rows) != 1 {
		t.Fatalf("unexpected exchange result: %+v, %v, %v", result, messages, err)
	}
	reply := toPlugin.String()
	if !strings.Contains(reply, `"id":"probe","error":"host operation not granted"`) ||
		!strings.Contains(reply, `"id":"inventory","result":[{"id":101`) {
		t.Fatalf("unexpected host replies: %s", reply)
	}
}

type testInputPipe struct {
	bytes.Buffer
	closed bool
}

func (p *testInputPipe) Close() error { p.closed = true; return nil }

func TestPluginExecutablePrefersNamedBinary(t *testing.T) {
	dir := t.TempDir()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	legacy := filepath.Join(dir, "plugin"+suffix)
	named := filepath.Join(dir, "pvetui-plugin-example"+suffix)
	for _, want := range []string{legacy, named} {
		if err := os.WriteFile(want, nil, 0o700); err != nil { // #nosec G306 -- Test executable.
			t.Fatal(err)
		}
		got, err := pluginExecutable(dir, "example")
		if err != nil || got != want {
			t.Fatalf("pluginExecutable = %q, %v; want %q", got, err, want)
		}
	}
}

func TestLocalToolsReceiveEOFBeforeForcedTermination(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test fixtures use a POSIX shell executable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PVETUI_TEST_SECRET", "private")
	dir := testPlugin(t, `
read -r request
printf '{"type":"progress","message":"running"}\n'
if ! read -r next && [ -n "$HOME" ] && [ -z "$PVETUI_TEST_SECRET" ]; then
  : > "$HOME/cleaned-up"
fi
`)
	const manifest = `{"protocol_version":1,"id":"guest-insights","name":"Example","actions":[{"id":"list","label":"List","scope":"node","local_tools":true}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := run(ctx, dir, Action{ID: "list", Scope: "node", LocalTools: true}, struct{}{}, new(any), func(string) { cancel() }, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("run returned %v, want cancellation", err)
	}
	if _, err := os.Stat(filepath.Join(home, "cleaned-up")); err != nil {
		t.Fatalf("plugin could not handle EOF with the restricted tool environment: %v", err)
	}
}
