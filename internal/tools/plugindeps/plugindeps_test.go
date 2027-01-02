package plugindeps

import (
	"os/exec"
	"strings"
	"testing"
)

func TestPluginsDoNotImportPvetuiHostPackages(t *testing.T) {
	t.Parallel()
	for _, plugin := range []string{"pvetui-guest-insights", "pvetui-command-runner", "pvetui-community-scripts", "pvetui-ansible"} {
		plugin := plugin
		t.Run(plugin, func(t *testing.T) {
			t.Parallel()
			// #nosec G204 -- Executes go with a fixed plugin package name from this test.
			out, err := exec.Command("go", "list", "-deps", "github.com/devnullvoid/pvetui/cmd/"+plugin).CombinedOutput()
			if err != nil {
				t.Fatalf("go list -deps failed: %v\n%s", err, out)
			}
			allowedPrefix := "github.com/devnullvoid/pvetui/cmd/" + plugin
			for _, pkg := range strings.Fields(string(out)) {
				if !strings.HasPrefix(pkg, "github.com/devnullvoid/pvetui/") {
					continue
				}
				if pkg == allowedPrefix || strings.HasPrefix(pkg, allowedPrefix+"/") {
					continue
				}
				t.Errorf("%s depends on pvetui host package %s", plugin, pkg)
			}
		})
	}
}
