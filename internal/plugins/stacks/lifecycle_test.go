package stacks

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

type stopTestBackend struct {
	guests []*api.VM
	calls  []int
}

func (b *stopTestBackend) ListGuests(context.Context) ([]*api.VM, error) {
	return b.guests, nil
}

func (b *stopTestBackend) Shutdown(_ context.Context, id int) error {
	b.calls = append(b.calls, id)
	return nil
}

func TestStackLifecycleOwnership(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	for name, id := range map[string]int{"nginx": 2106, "redis": 2107} {
		service := m.Services[name]
		service.VMID = id
		m.Services[name] = service
	}
	// A changed image reference does not remove ownership of a running guest.
	owner, image := serviceTags(m.Name, "nginx", "nginx:old")
	nginx := &api.VM{ID: 2106, Type: api.VMTypeLXC, Name: "demo-nginx", Tags: owner + ";" + image, Status: api.VMStatusRunning}
	collision := &api.VM{ID: 2107, Type: api.VMTypeLXC, Name: "unrelated", Status: api.VMStatusRunning}
	initial := []*api.VM{nginx}
	status := Status(m, initial)
	require.Equal(t, "running", status[0].Action)
	require.Equal(t, "missing", status[1].Action)

	backend := &stopTestBackend{guests: initial}
	_, err = Stop(t.Context(), backend, m, []*api.VM{nginx, collision})
	require.ErrorContains(t, err, "collision")
	require.Empty(t, backend.calls)

	backend.guests = []*api.VM{{ID: 2106, Name: "demo-nginx", Type: api.VMTypeLXC, Status: api.VMStatusRunning}}
	_, err = Stop(t.Context(), backend, m, initial)
	require.ErrorContains(t, err, "changed before shutdown")
	require.Empty(t, backend.calls)

	backend.guests = initial
	results, err := Stop(t.Context(), backend, m, initial)
	require.NoError(t, err)
	require.Equal(t, []int{2106}, backend.calls)
	require.Equal(t, "stopped", results[0].Action)
	require.Equal(t, "missing", results[1].Action)

	nginx.Status = api.VMStatusStopped
	_, err = Stop(t.Context(), backend, m, initial)
	require.NoError(t, err)
	require.Equal(t, []int{2106}, backend.calls)
}
