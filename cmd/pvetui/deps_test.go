package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestHostExcludesPluginImplementations(t *testing.T) {
	output, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("list host dependencies: %v\n%s", err, output)
	}

	const module = "github.com/devnullvoid/pvetui/"
	for dependency := range strings.Lines(string(output)) {
		dependency = strings.TrimSpace(dependency)
		if strings.HasPrefix(dependency, module+"internal/plugins/") || strings.HasPrefix(dependency, module+"cmd/pvetui-") {
			t.Errorf("host depends on plugin implementation %s", dependency)
		}
	}
}
