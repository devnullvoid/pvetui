package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestValidateDownMode(t *testing.T) {
	for _, tc := range []struct {
		name                                 string
		retain, remove, apply, deleteVolumes bool
		carrier                              int
		journal                              string
		wantError                            bool
	}{
		{"preview", false, false, false, false, 0, "", false},
		{"root only", false, false, true, false, 0, "", false},
		{"delete volumes", false, false, true, true, 0, "", false},
		{"retain", true, false, false, false, 2114, "journal", false},
		{"delete", false, true, false, false, 2114, "journal", false},
		{"combined", false, false, true, false, 2114, "journal", false},
		{"combined with automatic journal", false, false, true, false, 2114, "", false},
		{"retain with automatic journal", true, false, false, false, 2114, "", false},
		{"delete without journal", false, true, false, false, 2114, "", true},
		{"combined with retain", true, false, true, false, 2114, "journal", true},
		{"combined with delete", false, true, true, false, 2114, "journal", true},
		{"two staged flags", true, true, false, false, 2114, "journal", true},
		{"journal on preview", false, false, false, false, 0, "journal", true},
		{"delete volumes with carrier", false, false, true, true, 2114, "journal", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateDownMode(tc.retain, tc.remove, tc.apply, tc.deleteVolumes, tc.carrier, tc.journal); (err != nil) != tc.wantError {
				t.Fatalf("validateDownMode returned %v; want error: %v", err, tc.wantError)
			}
		})
	}
}

func TestCreateRetentionJournal(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	first, err := createRetentionJournal("", "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	second, err := createRetentionJournal("", "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	dir := filepath.Join(state, "pvetui", "retention")
	if first.Name() == second.Name() || filepath.Dir(first.Name()) != dir || filepath.Ext(first.Name()) != ".jsonl" {
		t.Fatalf("unexpected automatic paths: %q and %q", first.Name(), second.Name())
	}
	if runtime.GOOS != "windows" {
		for path, mode := range map[string]os.FileMode{dir: 0o700, first.Name(): 0o600} {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != mode {
				t.Fatalf("%q mode is %v, want %v", path, info.Mode().Perm(), mode)
			}
		}
	}
	if f, err := createRetentionJournal(first.Name(), "demo"); err == nil {
		_ = f.Close()
		t.Fatal("existing explicit journal was overwritten")
	}
}
