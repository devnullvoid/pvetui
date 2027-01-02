package extensions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
	"gopkg.in/yaml.v3"
)

func TestLegacyProfileSettingsAreRetainedAndScoped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	writeConfig := func(contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeConfig(`profiles:
  selected:
    password: private
    example_defaults:
      count: 2
      enabled: false
    other_defaults:
      value: other
  unrelated:
    example_defaults:
      count: 9
`)
	cfg := config.NewConfig()
	if err := cfg.MergeWithFile(path); err != nil {
		t.Fatal(err)
	}
	writeConfig("profiles:\n  selected:\n    user: root\n")
	if err := cfg.MergeWithFile(path); err != nil {
		t.Fatal(err)
	}
	saved, err := yaml.Marshal(map[string]any{"profiles": cfg.Profiles})
	if err != nil {
		t.Fatal(err)
	}
	writeConfig(string(saved))
	reloaded := config.NewConfig()
	if err := reloaded.MergeWithFile(path); err != nil {
		t.Fatal(err)
	}
	input := Input{SourceProfile: "selected"}
	action := Action{LegacyProfileKey: "example_defaults"}
	if err := input.ReadLegacyProfiles(reloaded, action); err != nil {
		t.Fatal(err)
	}
	selected := input.LegacyProfiles["selected"]
	if len(input.LegacyProfiles) != 1 || !strings.Contains(selected, "count: 2") || !strings.Contains(selected, "enabled: false") || strings.Contains(selected, "private") || strings.Contains(selected, "other") {
		t.Fatalf("unexpected legacy migration data: %v", input.LegacyProfiles)
	}
	for _, key := range []string{"", "password", "missing"} {
		raw, err := (Action{LegacyProfileKey: key}).LegacyProfile(reloaded, "selected")
		if err != nil || raw != "" {
			t.Fatalf("unexpected mapping for %q: %q (%v)", key, raw, err)
		}
	}
}
