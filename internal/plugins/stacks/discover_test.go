package stacks

import (
	"slices"
	"testing"

	"github.com/devnullvoid/pvetui/pkg/api"
)

func TestDiscover(t *testing.T) {
	owner, image := serviceTags("wp-test", "web-app", "wordpress:latest")
	newWeb := func() *api.VM {
		return &api.VM{ID: 2123, Name: "wp-test-web-app", Node: "pve2", Type: api.VMTypeLXC,
			Status: api.VMStatusRunning, Tags: owner + ";" + image}
	}
	dbOwner, _ := serviceTags("wp-test", "db", "mariadb:11.4")
	db := api.VM{ID: 2122, Name: "wp-test-db", Node: "pve2", Type: api.VMTypeLXC,
		Status: api.VMStatusStopped, Tags: dbOwner}
	twin, untagged, wrongName, trial, retired, template, ambiguous := newWeb(), newWeb(), newWeb(), newWeb(), newWeb(), newWeb(), newWeb()
	twin.Node, twin.Status = "pve1", ""
	untagged.Tags = ""
	wrongName.Name = "wp-test-old-web"
	trial.Tags += ";pvetui-trial-example"
	retired.Tags += ";" + retiredTag
	template.Template = true
	ambiguous.Tags += ";" + dbOwner
	guests := []*api.VM{nil, &db, newWeb(), twin, untagged, wrongName, trial, retired, template, ambiguous}
	got := Discover(guests)
	want := []ObservedStack{{Name: "wp-test", Node: "pve1", Other: 1}, {Name: "wp-test", Node: "pve2", Running: 1, Stopped: 1}}
	if !slices.Equal(got, want) {
		t.Fatalf("Discover returned %+v, want %+v", got, want)
	}
	containers := DiscoverContainers(guests, "wp-test")
	wantContainers := []ObservedContainer{
		{Service: "web-app", Hostname: "wp-test-web-app", Node: "pve1", VMID: 2123},
		{Service: "db", Hostname: "wp-test-db", Node: "pve2", VMID: 2122, Status: api.VMStatusStopped},
		{Service: "web-app", Hostname: "wp-test-web-app", Node: "pve2", VMID: 2123, Status: api.VMStatusRunning},
	}
	if !slices.Equal(containers, wantContainers) || len(DiscoverContainers(guests, "wp")) != 0 {
		t.Fatalf("unexpected observed containers: %+v", containers)
	}
}
