package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestInteractiveCommandAsksForTemplateParameter(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"run-node","input":{}}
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
			Operation string `json:"operation"`
			Field     string `json:"field"`
			Type      string `json:"type"`
			Repeat    bool   `json:"repeat_on_close"`
		}
		if err := decoder.Decode(&frame); err != nil {
			t.Fatal(err)
		}
		switch want {
		case "running":
			if frame.Type != "progress" {
				t.Fatalf("expected progress frame, got %+v", frame)
			}
		case "execute":
			if frame.Operation != "commands.run" {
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
	in := strings.NewReader(`{"protocol_version":1,"action":"run-node","input":{}}
{"type":"host_response","id":"select-command","result":"Custom Command…"}
{"type":"host_response","id":"enter-custom","result":"printf test"}
{"type":"host_response","id":"command","result":[["Exit code","0"]]}
`)
	var out bytes.Buffer
	if err := report(in, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"field":"custom-command"`) || strings.Contains(out.String(), "printf test") {
		t.Fatalf("expected a custom field request without echoing its value: %s", out.String())
	}
}
