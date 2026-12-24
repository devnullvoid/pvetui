package extensions

import (
	"path/filepath"
	"testing"
)

func TestSavedCommandsPersistAndKeepTargetScope(t *testing.T) {
	packageDir := filepath.Join(t.TempDir(), "plugins", "command-runner")
	input := Input{Node: "pve", Guest: &Guest{ID: 101, Type: "lxc"}}
	dir := savedCommandDir(packageDir, input, "guest")
	command := "printf '%s' '{literal}'"
	if err := saveCommand(dir, command); err != nil {
		t.Fatal(err)
	}
	if err := saveCommand(dir, command); err != nil {
		t.Fatal(err)
	}
	saved, err := loadSavedCommands(dir)
	if err != nil || len(saved) != 1 {
		t.Fatalf("loaded %v, %v", saved, err)
	}
	input.savedCommands = saved
	input.Values = map[string]string{"command": savedCommandID(command)}
	got, custom, err := selectedCommand(input, "guest")
	if err != nil || !custom || got != command {
		t.Fatalf("selected command = %q, %v, %v", got, custom, err)
	}
	saved, err = loadSavedCommands(savedCommandDir(packageDir, Input{Node: "pve"}, "node"))
	if err != nil || len(saved) != 0 {
		t.Fatalf("node scope inherited guest command: %v, %v", saved, err)
	}
}

func TestDeleteSavedCommandRemovesOnlySelectedEntry(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "node")
	for _, command := range []string{"uptime", "uname -s"} {
		if err := saveCommand(dir, command); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := deleteSavedCommand(dir, "uptime"); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := loadSavedCommands(dir)
	if err != nil || len(saved) != 1 || saved[savedCommandID("uname -s")] != "uname -s" {
		t.Fatalf("remaining commands = %v, %v", saved, err)
	}
}
