package stacks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

type retentionTestBackend struct {
	replacementTestBackend
	hiddenDisk   bool
	moveCount    int
	hasSnapshots bool
	deleted      []int
}

func (b *retentionTestBackend) CheckNoSnapshots(context.Context, int) error {
	if b.hasSnapshots {
		return errors.New("snapshot exists")
	}
	return nil
}

func (b *retentionTestBackend) DeleteStoppedLXC(_ context.Context, id int) error {
	b.deleted = append(b.deleted, id)
	return nil
}

func (b *retentionTestBackend) ListOwnedVolumes(_ context.Context, _ string, id int) ([]string, error) {
	config := b.configs[id]
	volumes := []string{config.RootFS}
	for _, mount := range config.Mounts {
		vol, _, _ := strings.Cut(mount, ",")
		volumes = append(volumes, vol)
	}
	if id == 2107 && b.hiddenDisk {
		volumes = append(volumes, "local-lvm:vm-2107-disk-9")
	}
	return volumes, nil
}

func (b *retentionTestBackend) ParkMount(_ context.Context, source, carrier int, mount RetainedMount, sourceDigest, carrierDigest string) error {
	if b.failMove {
		return errors.New("move failed")
	}
	if b.configs[source].Digest != sourceDigest || b.configs[carrier].Digest != carrierDigest {
		return errors.New("stale digest")
	}
	b.moveCount++
	delete(b.configs[source].Mounts, mount.SourceSlot)
	b.configs[carrier].Mounts[mount.CarrierSlot] = "local-lvm:vm-2114-disk-1"
	return nil
}

func TestRetainDownMounts(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	delete(m.Services, "nginx")
	service := m.Services["redis"]
	service.VMID = 2107
	m.Services["redis"] = service
	owner, image := serviceTags(m.Name, "redis", service.Image)
	tags := owner + ";" + image
	storages := []*api.Storage{{Name: "local", Content: "vztmpl"}, {Name: "local-lvm", Content: "rootdir", Plugintype: "lvmthin"}}
	guests := []*api.VM{
		{ID: 2107, Name: "demo-redis", Type: api.VMTypeLXC, Status: api.VMStatusStopped, Tags: tags},
		{ID: 2114, Name: "carrier", Type: api.VMTypeLXC, Status: api.VMStatusStopped},
	}
	b := &retentionTestBackend{replacementTestBackend: replacementTestBackend{
		testBackend: testBackend{guests: guests},
		configs: map[int]api.LXCVolumeConfig{
			2107: {Digest: "source", Hostname: "demo-redis", Tags: tags, Unprivileged: true, RootFS: "local-lvm:vm-2107-disk-0",
				Mounts: map[string]string{"mp0": "local-lvm:vm-2107-disk-1,mp=/data,backup=1"}},
			2114: {Digest: "carrier", Hostname: "carrier", Unprivileged: true, RootFS: "local-lvm:vm-2114-disk-0", Mounts: map[string]string{}},
		},
	}}
	rows, err := PreviewDown(t.Context(), b, m, storages, guests, 2114)
	require.NoError(t, err)
	b.hiddenDisk = true
	neverRecord := func(RetentionEvent) error { return errors.New("journal unavailable") }
	err = RetainDownMounts(t.Context(), b, m, storages, rows, 2114, neverRecord)
	require.ErrorContains(t, err, "storage inventory")
	b.hiddenDisk = false
	err = RetainDownMounts(t.Context(), b, m, storages, rows, 2114, neverRecord)
	require.ErrorContains(t, err, "journal unavailable")
	require.Zero(t, b.moveCount)
	require.Equal(t, tags, b.configs[2107].Tags)
	var events []RetentionEvent
	source := b.configs[2107]
	b.failMove = true
	err = RetainDownMounts(t.Context(), b, m, storages, rows, 2114, func(e RetentionEvent) error {
		events = append(events, e)
		return nil
	})
	require.ErrorContains(t, err, "move failed")
	require.Len(t, events, 1)
	require.Equal(t, "transfer-pending", events[0].State)
	require.Equal(t, source.Mounts, b.configs[2107].Mounts)
	require.Empty(t, b.configs[2114].Mounts)
	require.Empty(t, b.deleted)
	b.failMove, events, b.configs[2107], guests[0].Tags = false, nil, source, tags
	err = RetainDownMounts(t.Context(), b, m, storages, rows, 2114, func(e RetentionEvent) error {
		events = append(events, e)
		return nil
	})
	require.NoError(t, err)
	require.Len(t, events, 2)
	require.Equal(t, "transfer-pending", events[0].State)
	require.Equal(t, rows[0].Retain.Mount, events[0].Mount.Mount)
	require.Equal(t, "retained", events[1].State)
	require.Equal(t, "local-lvm:vm-2114-disk-1", events[1].NewVolume)
	require.Contains(t, b.configs[2107].Tags, teardownParkedTag)
	// up must stop even when the manifest still names the original image.
	plan, err := BuildPlan(m, storages, guests)
	require.NoError(t, err)
	require.Equal(t, "blocked", plan[0].Action)
	seal, err := SealRetention(t.Context(), b, rows, 2114, events[1:])
	require.NoError(t, err)
	b.hasSnapshots = true
	_, err = DeleteRetainedSources(t.Context(), b, m, storages, rows, 2114, events[1:], seal)
	require.ErrorContains(t, err, "snapshot exists")
	b.hasSnapshots = false
	carrier := b.configs[2114]
	stale := carrier
	stale.Digest = "changed"
	b.configs[2114] = stale
	_, err = DeleteRetainedSources(t.Context(), b, m, storages, rows, 2114, events[1:], seal)
	require.ErrorContains(t, err, "changed after journaling")
	require.Empty(t, b.deleted)
	b.configs[2114] = carrier
	carrier.Mounts["unused0"] = "local-lvm:vm-2114-disk-9"
	_, err = DeleteRetainedSources(t.Context(), b, m, storages, rows, 2114, events[1:], seal)
	require.ErrorContains(t, err, "carrier configuration")
	require.Empty(t, b.deleted)
	carrier.Mounts["unused0"] = events[1].NewVolume
	deleted, err := DeleteRetainedSources(t.Context(), b, m, storages, rows, 2114, events[1:], seal)
	require.NoError(t, err)
	require.Equal(t, []int{2107}, deleted)
	require.Equal(t, deleted, b.deleted)
}
