package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
)

func TestSearchShowsExactFallbackReference(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"install","input":{"values":{"query":"alpine"}}}`)
	var out bytes.Buffer
	err := report(in, &out, func() ([]communityscripts.Script, error) {
		return []communityscripts.Script{
			{Name: "Alpine", Slug: "alpine", ScriptPath: "ct/alpine.sh", DiscoveryOnly: true},
			{Name: "Debian", Slug: "debian"},
		}, nil
	}, unchangedDetails)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&out)
	var progress map[string]string
	if err := decoder.Decode(&progress); err != nil || progress["type"] != "progress" {
		t.Fatalf("unexpected progress: %v, %v", progress, err)
	}
	var table extensions.Table
	if err := decoder.Decode(&table); err != nil || len(table.Rows) != 1 ||
		table.Rows[0][1] != "ct/alpine.sh" || table.Rows[0][4] != "GitHub (discovery only)" {
		t.Fatalf("unexpected catalog result: %+v, %v", table, err)
	}
}

func TestInteractiveSearchOpensOnlySelectedDetails(t *testing.T) {
	for _, tc := range []struct{ name, selection, want string }{
		{"exact match", "1. Alpine [ct/alpine.sh]", `"preview":"Alpine\nReference: ct/alpine.sh`},
		{"unrecognized selection", "ct/debian.sh", "script selection is outside the search results"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := strings.NewReader(`{"protocol_version":1,"action":"install","input":{}}
{"type":"host_response","id":"mode","result":"Search All Scripts"}
{"type":"host_response","id":"script","result":"` + tc.selection + `"}
{"type":"host_response","id":"install-choice","result":""}
{"type":"host_response","id":"script","result":""}
`)
			var out bytes.Buffer
			err := report(in, &out, func() ([]communityscripts.Script, error) {
				return []communityscripts.Script{{Name: "Alpine", Slug: "alpine", ScriptPath: "ct/alpine.sh", DiscoveryOnly: true}}, nil
			}, unchangedDetails)
			if err != nil || !strings.Contains(out.String(), tc.want) ||
				!strings.Contains(out.String(), `"choices":["1. Alpine [ct/alpine.sh]"]`) {
				t.Fatalf("unexpected interactive response: %s, %v", &out, err)
			}
		})
	}
}

func TestLXCRejectsContainerInstallerPath(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"install-guest","input":{"guest":{"type":"lxc"},"values":{"path":"ct/alpine.sh"}}}`)
	var out bytes.Buffer
	err := report(in, &out, func() ([]communityscripts.Script, error) {
		t.Fatal("explicit path unexpectedly used the catalog")
		return nil, nil
	}, unchangedDetails)
	if err != nil || !strings.Contains(out.String(), "only tools/addon scripts") {
		t.Fatalf("unexpected response: %s, %v", &out, err)
	}
}

func unchangedDetails(script communityscripts.Script) communityscripts.Script { return script }

func TestLXCBrowseOnlyOffersAddons(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"install-guest","input":{"guest":{"type":"lxc"}}}
{"type":"host_response","id":"mode","result":"Tools"}
{"type":"host_response","id":"script","result":"1. Addon [tools/addon/addon.sh]"}
`)
	var out bytes.Buffer
	err := report(in, &out, func() ([]communityscripts.Script, error) {
		return []communityscripts.Script{
			{Name: "Host Tool", ScriptPath: "tools/pve/host.sh", DiscoveryOnly: true},
			{Name: "Addon", ScriptPath: "tools/addon/addon.sh", DiscoveryOnly: true},
		}, nil
	}, unchangedDetails)
	if err != nil || strings.Contains(out.String(), "Host Tool") ||
		strings.Contains(out.String(), "Container Templates") ||
		!strings.Contains(out.String(), `"preview":"Addon\nReference: tools/addon/addon.sh`) {
		t.Fatalf("unexpected response: %s, %v", &out, err)
	}
}

func TestInteractiveInstallUsesExactFallbackReference(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"install","input":{}}
{"type":"host_response","id":"mode","result":"Search All Scripts"}
{"type":"host_response","id":"script","result":"1. Alpine [ct/alpine.sh]"}
{"type":"host_response","id":"install-choice","result":"Install"}
{"type":"host_response","id":"install","result":true}
`)
	var out bytes.Buffer
	err := report(in, &out, func() ([]communityscripts.Script, error) {
		return []communityscripts.Script{
			{Name: "Alpine", Slug: "alpine", ScriptPath: "ct/alpine.sh", DiscoveryOnly: true},
		}, nil
	}, unchangedDetails)
	if err != nil || !strings.Contains(out.String(), `"operation":"community-scripts.install","profile_defaults":false,"reference":"ct/alpine.sh"`) ||
		!strings.Contains(out.String(), "Installation completed successfully.") {
		t.Fatalf("unexpected installation response: %s, %v", &out, err)
	}
}

func TestDefaultsActionSelectsProfileAndSavesForm(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"defaults","input":{"profiles":["default","pve2"],"source_profile":"pve2"}}
{"type":"host_response","id":"profile","result":"pve2"}
{"type":"host_response","id":"defaults","result":{"VLAN":10}}
{"type":"host_response","id":"settings","result":"{\"vlan\":\"20\"}"}
{"type":"host_response","id":"defaults","result":{"VLAN":20}}
`)
	var out bytes.Buffer
	err := report(in, &out, nil, nil)
	for _, want := range []string{
		`"selected":"pve2"`, `"id":"vlan","label":"VLAN Tag","value":"10"`,
		`"save":true`, `["pve2","Defaults saved."]`,
	} {
		if err != nil || !strings.Contains(out.String(), want) {
			t.Fatalf("expected %s in %s, %v", want, &out, err)
		}
	}
}
