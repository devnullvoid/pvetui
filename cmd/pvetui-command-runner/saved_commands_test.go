package main

import (
	"path/filepath"
	"testing"
)

func TestSavedCommandsPersistAndKeepTargetScope(t *testing.T) {
	packageDir := filepath.Join(t.TempDir(), "plugin-data", "command-runner")
	dir := savedCommandDir(packageDir, "lxc")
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
	if saved[savedCommandID(command)] != command {
		t.Fatalf("saved command missing: %v", saved)
	}
	saved, err = loadSavedCommands(savedCommandDir(packageDir, "node"))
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
