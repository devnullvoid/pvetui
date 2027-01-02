package extensions

import "testing"

func TestInventoryScriptResolvesProfileQualifiedTarget(t *testing.T) {
	inventory := &Inventory{
		Nodes: []Node{{Name: "pve", SourceProfile: "west", IP: "192.0.2.1", Online: true}, {Name: "pve", SourceProfile: "east", IP: "192.0.2.2", Online: true}},
		Guests: []Guest{
			{ID: 101, Node: "pve", SourceProfile: "west", Type: "lxc", Status: "running"},
			{ID: 101, Node: "pve", SourceProfile: "east", Type: "lxc", Status: "running"},
		},
	}
	target := InventoryTarget{Node: "pve", Profile: "east", ID: 101, Type: "lxc"}
	got, err := resolveInventoryTarget(inventory, target, false)
	if err != nil || got.node.IP != "192.0.2.2" || got.guest == nil || got.guest.SourceProfile != "east" {
		t.Fatalf("incorrect resolved target: %+v (%v)", got, err)
	}
	target.Profile = "unlisted"
	if _, err := resolveInventoryTarget(inventory, target, false); err == nil {
		t.Fatal("accepted target from a profile absent from the snapshot")
	}
}
