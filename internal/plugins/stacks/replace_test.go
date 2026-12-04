package stacks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

type replacementTestBackend struct {
	testBackend
	configs  map[int]api.LXCVolumeConfig
	failMove bool
}

func (b *replacementTestBackend) ListGuests(context.Context) ([]*api.VM, error) {
	return b.guests, nil
}

func (b *replacementTestBackend) Create(ctx context.Context, options api.LXCCreateOptions) error {
	b.configs[options.VMID] = api.LXCVolumeConfig{
		Digest: "candidate-digest", Hostname: options.Hostname, Tags: strings.Join(options.Tags, ";"),
		Unprivileged: options.Unprivileged, Mounts: map[string]string{},
	}
	return b.testBackend.Create(ctx, options)
}

func (b *replacementTestBackend) ReadVolumeConfig(_ context.Context, id int) (api.LXCVolumeConfig, error) {
	config, ok := b.configs[id]
	if !ok {
		return config, errors.New("config missing")
	}
	return config, nil
}

func (b *replacementTestBackend) SetTags(_ context.Context, id int, digest, tags string) error {
	cfg := b.configs[id]
	if cfg.Digest != digest {
		return errors.New("stale digest")
	}
	cfg.Tags, cfg.Digest = tags, "parked-digest"
	b.configs[id] = cfg
	for _, guest := range b.guests {
		if guest.ID == id {
			guest.Tags = tags
		}
	}
	return nil
}

func (b *replacementTestBackend) MoveDataMount(_ context.Context, source, target int, slot, sourceDigest, targetDigest string) error {
	if b.failMove {
		return errors.New("move failed")
	}
	if sourceDigest != "parked-digest" || targetDigest != "candidate-digest" {
		return errors.New("missing expected digests")
	}
	b.configs[target].Mounts[slot] = strings.Replace(b.configs[source].Mounts[slot], "vm-2107-", "vm-2109-", 1)
	delete(b.configs[source].Mounts, slot)
	return nil
}

func TestReplacementTrial(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	redis := m.Services["redis"]
	redis.VMID = 2107
	m.Services["redis"] = redis
	storages := []*api.Storage{{Name: "local", Content: "vztmpl"}, {Name: "local-lvm", Content: "rootdir", Plugintype: "lvmthin"}}
	owner, image := serviceTags(m.Name, "redis", redis.Image)
	tags := owner + ";" + image
	for _, failMove := range []bool{false, true} {
		source := &api.VM{ID: 2107, Name: "demo-redis", Type: api.VMTypeLXC, Status: api.VMStatusStopped, Tags: tags}
		b := &replacementTestBackend{
			testBackend: testBackend{guests: []*api.VM{source}},
			configs: map[int]api.LXCVolumeConfig{2107: {
				Digest: "original-digest", Hostname: source.Name, Tags: tags, Unprivileged: true,
				Mounts: map[string]string{"mp0": "local-lvm:vm-2107-disk-1,mp=/data,size=1G"},
			}},
			failMove: failMove,
		}
		result, err := TrialReplacement(t.Context(), b, m, storages, b.guests, "redis", 2109, false)
		require.NoError(t, err)
		require.Equal(t, "planned", result.State)
		require.Zero(t, b.creates)
		require.Equal(t, tags, source.Tags)
		result, err = TrialReplacement(t.Context(), b, m, storages, b.guests, "redis", 2109, true)
		require.Len(t, b.guests, 2)
		require.Equal(t, api.VMStatusStopped, source.Status)
		require.Contains(t, source.Tags, parkedTag)
		if failMove {
			require.ErrorContains(t, err, "move failed")
			require.Equal(t, api.VMStatusStopped, b.guests[1].Status)
		} else {
			require.NoError(t, err)
			require.Equal(t, "candidate-running", result.State)
			require.Equal(t, "local-lvm:vm-2109-disk-1", result.Volume)
		}
		plan, err := BuildPlan(m, storages, b.guests)
		require.NoError(t, err)
		require.Equal(t, "blocked", plan[1].Action)
	}
}
