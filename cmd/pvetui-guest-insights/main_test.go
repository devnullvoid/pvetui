package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/cmd/pvetui-guest-insights/internal/wire"
)

func TestReportExcludesTemplates(t *testing.T) {
	input := strings.NewReader(`{"protocol_version":1,"action":"list","input":{"node":"pve","values":{"search":"web"}}}
{"type":"host_response","id":"inventory","result":[{"id":100,"name":"web-template","type":"qemu","template":true},{"id":101,"name":"web","type":"lxc"},{"id":102,"name":"db","type":"lxc"}]}`)
	var output bytes.Buffer
	if err := report(input, &output); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	for _, want := range []string{"progress", "host_request", "result"} {
		var frame struct {
			Type   string
			Result wire.Table
		}
		if err := decoder.Decode(&frame); err != nil || frame.Type != want {
			t.Fatalf("wanted %s frame, got %+v, %v", want, frame, err)
		}
		if want == "result" && (len(frame.Result.Rows) != 1 || frame.Result.Rows[0][0] != "101" || frame.Result.Rows[0][9] != "N/A" ||
			len(frame.Result.RowGuests) != 1 || frame.Result.RowGuests[0].ID != 101) {
			t.Fatalf("unexpected report: %+v", frame.Result)
		}
	}
}
