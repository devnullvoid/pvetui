package stacks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

type restoreTestBackend struct {
	retentionTestBackend
	failConfigure, failAttach bool
}

func (b *restoreTestBackend) Create(ctx context.Context, opts api.LXCCreateOptions) error {
	if len(opts.Mounts) != 0 || opts.Start {
		return errors.New("restore must create stopped without data disks")
	}
	if err := b.replacementTestBackend.Create(ctx, opts); err != nil {
		return err
	}
	cfg := b.configs[opts.VMID]
	cfg.RootFS = "local-lvm:vm-2118-disk-0,size=2G"
	b.configs[opts.VMID] = cfg
	return nil
}

func (b *restoreTestBackend) ListOwnedVolumes(_ context.Context, _ string, id int) ([]string, error) {
	volumes := []string{rootVolume(b.configs[id].RootFS)}
	for _, mount := range b.configs[id].Mounts {
		volumes = append(volumes, rootVolume(mount))
	}
	return volumes, nil
}

func (b *restoreTestBackend) Configure(context.Context, int, api.LXCRuntimeOptions) error {
	if b.failConfigure {
		return errors.New("config failed")
	}
	return nil
}

func (b *restoreTestBackend) TransferUnused(_ context.Context, source, target int, slot, sourceDigest, targetDigest string) error {
	if b.configs[source].Digest != sourceDigest || b.configs[target].Digest != targetDigest {
		return errors.New("stale digest")
	}
	b.moveCount++
	delete(b.configs[source].Mounts, slot)
	b.configs[target].Mounts["unused0"] = "local-lvm:vm-2118-disk-1"
	return nil
}

func (b *restoreTestBackend) AttachMount(_ context.Context, id int, digest, slot, value string) error {
	if b.failAttach || b.configs[id].Digest != digest {
		return errors.New("attach failed")
	}
	delete(b.configs[id].Mounts, "unused0")
	b.configs[id].Mounts[slot] = value
	return nil
}

func TestRestoreResumesWithoutCreatingOrTransferringTwice(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	service := m.Services["redis"]
	service.VMID = 2107
	m.Services["redis"] = service
	storages := []*api.Storage{{Name: "local", Content: "vztmpl"}, {Name: "local-lvm", Content: "rootdir", Plugintype: "lvmthin"}}
	event := RetentionEvent{State: "retained", VMID: 2107, NewVolume: "local-lvm:vm-2117-disk-1",
		Mount: RetainedMount{Volume: "local-lvm:vm-2107-disk-1", SourceSlot: "mp0", CarrierSlot: "unused0",
			Mount: "local-lvm:vm-2107-disk-1,mp=/data,backup=1,size=1G"}}
	rows := []DownService{{Service: "redis", VMID: 2107, Retain: &event.Mount}}
	seal := RetentionSeal{CarrierDigest: "carrier", SourceDigests: map[int]string{2107: "source"}}
	b := &restoreTestBackend{retentionTestBackend: retentionTestBackend{replacementTestBackend: replacementTestBackend{
		testBackend: testBackend{guests: []*api.VM{{ID: 2117, Name: "carrier", Type: api.VMTypeLXC, Status: api.VMStatusStopped}}},
		configs: map[int]api.LXCVolumeConfig{2117: {Digest: "carrier", Hostname: "carrier", Unprivileged: true,
			RootFS: "local-lvm:vm-2117-disk-0", Mounts: map[string]string{"unused0": event.NewVolume}}},
	}}}
	run := func(apply bool) (RestoreResult, error) {
		return RestoreRetained(t.Context(), b, m, storages, rows, []RetentionEvent{event}, seal, "redis", 2117, 2118, apply)
	}
	result, err := run(false)
	require.NoError(t, err)
	require.Equal(t, "restore-planned", result.State)
	require.Zero(t, b.creates)
	b.failConfigure = true
	_, err = run(true)
	require.ErrorContains(t, err, "config failed")
	require.Equal(t, 1, b.creates)
	require.Zero(t, b.moveCount)
	service.VMID = 2118
	m.Services["redis"] = service
	plan, err := BuildPlan(m, storages, b.guests)
	require.NoError(t, err)
	require.Equal(t, "blocked", plan[1].Action)
	service.VMID = 2107
	m.Services["redis"] = service
	b.failConfigure, b.failAttach = false, true
	_, err = run(true)
	require.ErrorContains(t, err, "attach failed")
	require.Equal(t, 1, b.moveCount)
	b.failAttach = false
	result, err = run(true)
	require.NoError(t, err)
	require.Equal(t, "restored-stopped", result.State)
	require.Equal(t, 1, b.creates)
	require.Equal(t, 1, b.moveCount)
	require.Equal(t, "local-lvm:vm-2118-disk-1,backup=1,mp=/data,size=1G", b.configs[2118].Mounts["mp0"])
	require.Equal(t, api.VMStatusStopped, b.guests[1].Status)
}
