package extensions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func TestApprovedCommandValidatesTemplateBeforeExpansion(t *testing.T) {
	for _, tc := range []struct{ command, parameter, want string }{
		{"uptime", "", "uptime"},
		{"uptime", "extra", ""},
		{"uptime extra", "", ""},
		{"systemctl status {service}", "sshd.service", "systemctl status sshd.service"},
		{"systemctl status {service}", "--help", ""},
		{"systemctl status {service}", "two words", ""},
		{"systemctl status {service}", "a;b", ""},
	} {
		input := Input{Node: "pve", Values: map[string]string{"command": tc.command, "parameter": tc.parameter}}
		got, err := approvedCommand(input, "node")
		if tc.want == "" {
			if err == nil {
				t.Errorf("accepted invalid command %q with parameter %q", tc.command, tc.parameter)
			}
		} else if err != nil || got != tc.want {
			t.Errorf("got %q, %v; want %q", got, err, tc.want)
		}
	}
}

func TestApprovedCommandRunsAgainstResolvedQEMU(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch r.URL.Path {
		case "/api2/json/access/ticket":
			body = `{"data":{"ticket":"ticket","CSRFPreventionToken":"token","username":"user@pam"}}`
		case "/api2/json/nodes/pve/qemu/101/config":
			body = `{"data":{"agent":1}}`
		case "/api2/json/nodes/pve/qemu/101/agent/network-get-interfaces":
			body = `{"data":{"result":[]}}`
		case "/api2/json/nodes/pve/qemu/101/agent/exec":
			var request struct {
				Command []string `json:"command"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
				r.Method != http.MethodPost || !slices.Equal(request.Command, []string{"/bin/sh", "-c", "uptime"}) &&
				!slices.Equal(request.Command, []string{"/bin/sh", "-c", "printf qemu-ok"}) {
				t.Errorf("unexpected mock command request: %s %v, %v", r.Method, request.Command, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body = `{"data":{"pid":42}}`
			if request.Command[2] == "printf qemu-ok" {
				body = `{"data":{"pid":43}}`
			}
		case "/api2/json/nodes/pve/qemu/101/agent/exec-status":
			pid := r.URL.Query().Get("pid")
			if pid != "42" && pid != "43" {
				t.Error("did not resolve mock process")
			}
			body = `{"data":{"exited":1,"exitcode":0,"out-data":"up 2 days"}}`
			if pid == "43" {
				body = `{"data":{"exited":1,"exitcode":0,"out-data":"qemu-ok"}}`
			}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	cfg := &config.Config{Addr: server.URL, User: "user", Password: "password", Realm: "pam"}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	input := Input{
		Node: "pve", Guest: &Guest{ID: 101, Type: api.VMTypeQemu, Status: api.VMStatusRunning, OSType: "l26"},
		Values: map[string]string{"command": "uptime"},
	}
	rows, err := runSelectedCommand(t.Context(), input, "guest", CommandHost{Client: client, Config: cfg})
	if err != nil || len(rows) != 4 || rows[3][1] != "up 2 days" {
		t.Fatalf("unexpected command result: %v, %v", rows, err)
	}
	input.Values = map[string]string{"command": "custom", "custom-command": "printf qemu-ok"}
	rows, err = runSelectedCommand(t.Context(), input, "guest", CommandHost{Client: client, Config: cfg})
	if err != nil || len(rows) != 4 || rows[3][1] != "qemu-ok" {
		t.Fatalf("unexpected custom command result: %v, %v", rows, err)
	}
}

func TestPromptCannotAuthorizeCommandOutsideHostCatalog(t *testing.T) {
	action := Action{Scope: "node", HostOperations: []string{commandRunOperation, promptOperation}, Fields: []Field{{ID: "command", Required: true}}}
	input := Input{Node: "pve", Values: make(map[string]string)}
	event := pluginEvent{Field: "command", Choices: []string{"outside catalog"}}
	_, err := promptValue(t.Context(), action, &input, event, func(_ context.Context, _ Field, choices []PromptChoice, _ bool) (string, error) {
		if !slices.ContainsFunc(choices, func(choice PromptChoice) bool { return choice.Value == "uptime" && choice.Description != "" }) || slices.ContainsFunc(choices, func(choice PromptChoice) bool { return choice.Value == "outside catalog" }) {
			t.Fatalf("host did not supply catalog choices: %v", choices)
		}
		return "outside catalog", nil
	}, "")
	if err == nil || input.Values["command"] != "" {
		t.Fatal("out-of-catalog selection authorized a command")
	}
}

func TestCustomCommandRequiresExplicitSelection(t *testing.T) {
	input := Input{Node: "pve", Values: map[string]string{
		"command": "uptime", "custom-command": "printf '%s' test",
	}}
	if _, _, err := selectedCommand(input, "node"); err == nil {
		t.Fatal("accepted custom text without custom selection")
	}
	input.Values["command"] = "custom"
	if got, custom, err := selectedCommand(input, "node"); err != nil || !custom || got != input.Values["custom-command"] {
		t.Fatalf("custom selection = %q, %v, %v", got, custom, err)
	}
	input.Values["custom-command"] = " "
	if _, _, err := selectedCommand(input, "node"); err == nil {
		t.Fatal("accepted a blank custom command")
	}
}

func TestTargetExecutionRequiresScopedTarget(t *testing.T) {
	action := Action{HostOperations: []string{targetExecOperation}}
	if !action.NeedsTargetExecution() || action.RunsCommand() {
		t.Fatal("target.exec should resolve a host without enabling the command catalog")
	}
	_, err := runTargetCommand(t.Context(), Input{Node: "node"}, "guest", CommandHost{}, "uptime", true)
	if err == nil || !strings.Contains(err.Error(), "non-template guest") {
		t.Fatalf("expected rejection of unresolved guest, got %v", err)
	}
	_, err = runTargetCommand(t.Context(), Input{Node: "node"}, "node", CommandHost{}, "uptime\nwhoami", true)
	if err == nil || !strings.Contains(err.Error(), "single nonempty command line") {
		t.Fatalf("expected rejection of multiline command, got %v", err)
	}
}
