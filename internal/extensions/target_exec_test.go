package extensions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/pkg/api"
)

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
	rows, err := runTargetCommand(t.Context(), input, "guest", CommandHost{Client: client, Config: cfg}, "uptime")
	if err != nil || len(rows) != 4 || rows[3][1] != "up 2 days" {
		t.Fatalf("unexpected command result: %v, %v", rows, err)
	}
	input.Values = map[string]string{"command": "custom", "custom-command": "printf qemu-ok"}
	rows, err = runTargetCommand(t.Context(), input, "guest", CommandHost{Client: client, Config: cfg}, "printf qemu-ok")
	if err != nil || len(rows) != 4 || rows[3][1] != "qemu-ok" {
		t.Fatalf("unexpected custom command result: %v, %v", rows, err)
	}
}

func TestTargetExecutionRequiresScopedTarget(t *testing.T) {
	action := Action{HostOperations: []string{targetExecOperation}}
	if !action.NeedsTargetExecution() || action.CommandLibrary {
		t.Fatal("target.exec should resolve a host without enabling the command catalog")
	}
	_, err := runTargetCommand(t.Context(), Input{Node: "node"}, "guest", CommandHost{}, "uptime")
	if err == nil || !strings.Contains(err.Error(), "non-template guest") {
		t.Fatalf("expected rejection of unresolved guest, got %v", err)
	}
	_, err = runTargetCommand(t.Context(), Input{Node: "node"}, "node", CommandHost{}, "uptime\nwhoami")
	if err == nil || !strings.Contains(err.Error(), "single nonempty command line") {
		t.Fatalf("expected rejection of multiline command, got %v", err)
	}
}
