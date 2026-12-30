package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func TestInteractiveCommandAsksForTemplateParameter(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"run-node","input":{"node":"pve"}}
{"type":"host_response","id":"select-command","result":"systemctl status {service}"}
{"type":"host_response","id":"enter-parameter","result":"ssh"}
{"type":"host_response","id":"command","result":[["Exit code","0"]]}
`)
	var out bytes.Buffer
	if err := report(in, &out); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&out)
	for _, want := range []string{"command", "parameter", "running", "execute", "repeat"} {
		var frame struct {
			Choices   []string `json:"choices"`
			Command   string   `json:"command"`
			Operation string   `json:"operation"`
			Field     string   `json:"field"`
			Type      string   `json:"type"`
			Repeat    bool     `json:"repeat_on_close"`
		}
		if err := decoder.Decode(&frame); err != nil {
			t.Fatal(err)
		}
		switch want {
		case "command":
			if !slices.Contains(frame.Choices, "systemctl status {service}") {
				t.Fatalf("expected plugin catalog choices, got %v", frame.Choices)
			}
		case "running":
			if frame.Type != "progress" {
				t.Fatalf("expected progress frame, got %+v", frame)
			}
		case "execute":
			if frame.Operation != "target.exec" || frame.Command != "systemctl status ssh" {
				t.Fatalf("expected host execution request, got %+v", frame)
			}
		case "repeat":
			if !frame.Repeat {
				t.Fatal("result must reopen picker on close")
			}
		default:
			if frame.Field != want {
				t.Fatalf("expected prompt for %q, got %+v", want, frame)
			}
		}
	}
}

func TestInteractiveCustomCommandRequestsHostInput(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"run-node","input":{"node":"pve"}}
{"type":"host_response","id":"select-command","result":"Custom Command…"}
{"type":"host_response","id":"enter-custom","result":"printf test"}
{"type":"host_response","id":"command","result":[["Exit code","0"]]}
`)
	var out bytes.Buffer
	if err := report(in, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"field":"custom-command"`) || !strings.Contains(out.String(), `"command":"printf test"`) {
		t.Fatalf("expected a custom field request and execution: %s", out.String())
	}
}

func TestSavedCommandActionsRoundTrip(t *testing.T) {
	const command = "printf 'saved-command'"
	dataDir := t.TempDir()
	invoke := func(action string, input extensions.Input, responses string) string {
		t.Helper()
		payload, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		var in, out bytes.Buffer
		if err := json.NewEncoder(&in).Encode(extensions.Request{
			ProtocolVersion: 1, Action: action, DataDir: dataDir, Input: payload,
		}); err != nil {
			t.Fatal(err)
		}
		in.WriteString(responses)
		if err := report(&in, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	node := extensions.Input{Node: "pve"}
	const success = `{"type":"host_response","id":"command","result":[["Exit code","0"]]}`
	out := invoke("run-node", node, `{"type":"host_response","id":"select-command","result":"Custom Command…"}
{"type":"host_response","id":"enter-custom","result":"printf 'saved-command'"}
`+success)
	var table extensions.Table
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &table); err != nil || table.Save == nil || table.Save.Values["command"] != command {
		t.Fatalf("expected save action for custom command: %s (%v)", out, err)
	}
	if out := invoke(table.Save.Action, extensions.Input{Values: table.Save.Values}, ""); !strings.Contains(out, `"result":true`) {
		t.Fatalf("save action failed: %s", out)
	}
	id := savedCommandID(command)
	reply, err := json.Marshal(map[string]string{"type": "host_response", "id": "select-command", "result": id})
	if err != nil {
		t.Fatal(err)
	}
	out = invoke("run-node", node, string(reply)+"\n"+success)
	var picker struct {
		Labels map[string]string                `json:"labels"`
		Delete map[string]extensions.ActionCall `json:"delete_actions"`
	}
	if err := json.NewDecoder(strings.NewReader(out)).Decode(&picker); err != nil || picker.Labels[id] != command {
		t.Fatalf("saved command missing from fresh picker: %s (%v)", out, err)
	}
	deleteCall := picker.Delete[id]
	if out := invoke(deleteCall.Action, extensions.Input{Values: deleteCall.Values}, ""); !strings.Contains(out, `"result":true`) {
		t.Fatalf("delete action failed: %s", out)
	}
	out = invoke("run-node", node, `{"type":"host_response","id":"select-command","result":"uptime"}`+"\n"+success)
	if strings.Contains(out, id) {
		t.Fatalf("deleted command still appears in fresh picker: %s", out)
	}
}
