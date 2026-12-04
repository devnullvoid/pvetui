package stacks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

type promotionTestBackend struct {
	replacementTestBackend
	failCandidate bool
}

func (b *promotionTestBackend) SetIdentity(ctx context.Context, id int, digest, hostname, tags string) error {
	if id == 2109 && b.failCandidate {
		return errors.New("candidate update failed")
	}
	if err := b.SetTags(ctx, id, digest, tags); err != nil {
		return err
	}
	cfg := b.configs[id]
	cfg.Hostname = hostname
	b.configs[id] = cfg
	for _, guest := range b.guests {
		if guest.ID == id {
			guest.Name = hostname
		}
	}
	return nil
}

func TestPromotionResumesInterruptedOwnershipTransfer(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	service := m.Services["redis"]
	service.VMID = 2107
	m.Services["redis"] = service
	owner, image := serviceTags(m.Name, "redis", service.Image)
	trial := replacementTag(m.Name, "redis", 2107, 2109)
	source := &api.VM{ID: 2107, Name: "demo-redis", Type: api.VMTypeLXC, Status: api.VMStatusStopped, Tags: strings.Join([]string{owner, parkedTag, trial}, ";")}
	target := &api.VM{ID: 2109, Name: "pvetui-replacement-2109", Type: api.VMTypeLXC, Status: api.VMStatusStopped, Tags: trial + ";" + image}
	b := &promotionTestBackend{replacementTestBackend: replacementTestBackend{
		testBackend: testBackend{guests: []*api.VM{source, target}},
		configs: map[int]api.LXCVolumeConfig{
			2107: {Digest: "source-digest", Hostname: source.Name, Tags: source.Tags, Unprivileged: true},
			2109: {Digest: "candidate-digest", Hostname: target.Name, Tags: target.Tags, Unprivileged: true,
				Mounts: map[string]string{"mp0": "local-lvm:vm-2109-disk-1,mp=/data"}},
		},
	}}
	result, err := PromoteReplacement(t.Context(), b, m, b.guests, "redis", 2109, false)
	require.NoError(t, err)
	require.Equal(t, "promotion-planned", result.State)
	require.Equal(t, "demo-redis", source.Name)
	b.failCandidate = true
	_, err = PromoteReplacement(t.Context(), b, m, b.guests, "redis", 2109, true)
	require.ErrorContains(t, err, "candidate update failed")
	require.Equal(t, "pvetui-retired-2107", source.Name)
	require.Equal(t, "blocked", Status(m, b.guests)[1].Action)
	b.failCandidate = false
	result, err = PromoteReplacement(t.Context(), b, m, b.guests, "redis", 2109, true)
	require.NoError(t, err)
	require.Equal(t, "promoted", result.State)
	require.Equal(t, "demo-redis", target.Name)
	require.Empty(t, b.configs[2107].Mounts)
	require.Equal(t, api.VMStatusStopped, target.Status)
	result, err = PromoteReplacement(t.Context(), b, m, b.guests, "redis", 2109, true)
	require.NoError(t, err)
	require.Equal(t, "promoted", result.State)
	service.VMID = 2109
	m.Services["redis"] = service
	require.Equal(t, "stopped", Status(m, b.guests)[1].Action)
}
