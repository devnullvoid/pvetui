package components

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

func TestGuestConfigRename(t *testing.T) {
	for _, tc := range []struct {
		name, kind, want string
		cfg              api.VMConfig
		changed          bool
	}{
		{name: "QEMU rename", kind: api.VMTypeQemu, cfg: api.VMConfig{Name: "new"}, want: "new", changed: true},
		{name: "LXC rename", kind: api.VMTypeLXC, cfg: api.VMConfig{Hostname: "new"}, want: "new", changed: true},
		{name: "unchanged", kind: api.VMTypeQemu, cfg: api.VMConfig{Name: "old"}, want: "old"},
		{name: "omitted", kind: api.VMTypeLXC},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vm := &api.VM{Type: tc.kind, Name: "old"}
			name, changed := guestConfigRename(vm, &tc.cfg)
			require.Equal(t, tc.want, name)
			require.Equal(t, tc.changed, changed)
			require.Equal(t, "old", vm.Name)
		})
	}
}
