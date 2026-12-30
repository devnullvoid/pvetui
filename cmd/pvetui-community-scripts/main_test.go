package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
)

func TestSearchShowsExactFallbackReference(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"install","input":{"values":{"query":"alpine"}}}`)
	var out bytes.Buffer
	err := report(in, &out, func() ([]communityscripts.Script, error) {
		return []communityscripts.Script{
			{Name: "Alpine", Slug: "alpine", Type: "ct", ScriptPath: "ct/alpine.sh", DiscoveryOnly: true},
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
				return []communityscripts.Script{{Name: "Alpine", Slug: "alpine", Type: "ct", ScriptPath: "ct/alpine.sh", DiscoveryOnly: true}}, nil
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

func TestPrepareTUIInstallVerifiesExactDevelopmentPath(t *testing.T) {
	command, err := prepareTUIInstall(extensions.Input{SSHUser: "root"}, "dev:ct/alpine.sh", nil, "", func(script communityscripts.Script) error {
		if script.ScriptPath != "ct/alpine.sh" || !script.IsDev {
			t.Fatalf("unexpected script: %+v", script)
		}
		return nil
	})
	if err != nil || !strings.Contains(command, "DevScripts/main/ct/alpine.sh") {
		t.Fatalf("unexpected install command: %q, %v", command, err)
	}
}

func TestDefaultsActionSelectsProfileAndSavesForm(t *testing.T) {
	dir := t.TempDir()
	in := strings.NewReader(fmt.Sprintf(`{"protocol_version":1,"action":"defaults","input":{"profiles":["default","pve2"],"source_profile":"pve2","config_dir":%q,"legacy_profiles":{"pve2":{"VLAN":10}}}}
{"type":"host_response","id":"profile","result":"pve2"}
{"type":"host_response","id":"settings","result":"{\"vlan\":\"20\"}"}
`, dir))
	var out bytes.Buffer
	err := report(in, &out, nil, nil)
	for _, want := range []string{
		`"selected":"pve2"`, `"id":"vlan","label":"VLAN Tag","value":"10"`,
		`["pve2","Defaults saved."]`,
	} {
		if err != nil || !strings.Contains(out.String(), want) {
			t.Fatalf("expected %s in %s, %v", want, &out, err)
		}
	}
	settings, err := communityscripts.LoadProfileDefaultsAt(dir, "pve2", config.CommunityScriptDefaults{})
	if err != nil || settings.VLAN != 20 {
		t.Fatalf("expected saved VLAN 20, got %+v, %v", settings, err)
	}
}

func TestUpdateConfirmsTaggedLXCWithoutFetchingCatalog(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"install-guest","input":{"node":"pve2","guest":{"id":123,"name":"demo","type":"lxc","status":"running","tags":"test;community-script"}}}
{"type":"host_response","id":"mode","result":"Update"}
{"type":"host_response","id":"update-choice","result":"Run update"}
{"type":"host_response","id":"update","result":true}
`)
	var out bytes.Buffer
	err := report(in, &out, nil, nil)
	if err != nil || !strings.Contains(out.String(), "Target LXC: demo (ID 123)") ||
		!strings.Contains(out.String(), `"operation":"target.terminal"`) ||
		!strings.Contains(out.String(), "Update command finished") {
		t.Fatalf("unexpected update flow: %s, %v", &out, err)
	}
}

func TestCLIUpdateRequestsTerminalWithoutTUIPrompt(t *testing.T) {
	in := strings.NewReader(`{"protocol_version":1,"action":"install-guest","input":{"values":{"update":"yes"},"node":"pve2","guest":{"id":123,"type":"lxc","status":"running","tags":"community-script"}}}
{"type":"host_response","id":"update","result":true}
`)
	var out bytes.Buffer
	err := report(in, &out, nil, nil)
	if err != nil || strings.Contains(out.String(), `"operation":"ui.prompt"`) ||
		!strings.Contains(out.String(), `"operation":"target.terminal"`) || !strings.Contains(out.String(), "Update command finished") {
		t.Fatalf("unexpected CLI update flow: %s, %v", &out, err)
	}
}
