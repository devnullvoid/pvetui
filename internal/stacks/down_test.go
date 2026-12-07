package stacks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

type downTestBackend struct {
	retentionTestBackend
	failShutdown bool
	failVMID     int
	shutdowns    []int
}

func (b *downTestBackend) Shutdown(ctx context.Context, id int) error {
	b.shutdowns = append(b.shutdowns, id)
	if b.failShutdown || b.failVMID == id {
		return errors.New("shutdown failed")
	}
	return b.replacementTestBackend.Shutdown(ctx, id)
}

func TestDownStopsOnPartialShutdown(t *testing.T) {
	m := Manifest{Name: "demo", Services: map[string]Service{"first": {VMID: 2125}, "second": {VMID: 2126}}}
	storage := []*api.Storage{{Name: "local-lvm", Content: "rootdir", Plugintype: "lvmthin"}}
	b := &downTestBackend{failVMID: 2126}
	b.configs = make(map[int]api.LXCVolumeConfig)
	for name, service := range m.Services {
		owner, _ := serviceTags(m.Name, name, "")
		hostname := m.Name + "-" + name
		b.guests = append(b.guests, &api.VM{ID: service.VMID, Name: hostname, Type: api.VMTypeLXC, Status: api.VMStatusRunning, Tags: owner})
		b.configs[service.VMID] = api.LXCVolumeConfig{Hostname: hostname, Unprivileged: true, Tags: owner,
			RootFS: fmt.Sprintf("local-lvm:vm-%d-disk-0", service.VMID)}
	}
	rows, err := PreviewDown(t.Context(), b, m, storage, b.guests, 0)
	require.NoError(t, err)
	_, err = StopForDown(t.Context(), b, m, storage, b.guests, rows, 0, false)
	require.ErrorContains(t, err, "confirmed stopped VMIDs: [2125]")
	require.ErrorContains(t, err, "no disks changed")
	require.Empty(t, b.deleted)
	require.Zero(t, b.moveCount)
}

func TestDirectDown(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		data, volumes, hidden, failed bool
		wantError                     string
		wantShutdown                  bool
		nfs                           bool
	}{
		{name: "root only", wantShutdown: true},
		{name: "data requires consent", data: true, wantError: "explicitly use --delete-volumes"},
		{name: "declared data", data: true, volumes: true, wantShutdown: true},
		{name: "NFS root only", nfs: true, wantShutdown: true},
		{name: "NFS requires consent", nfs: true, data: true, wantError: "explicitly use --delete-volumes"},
		{name: "NFS root and data", nfs: true, data: true, volumes: true, wantShutdown: true},
		{name: "hidden disk", hidden: true, wantError: "storage inventory"},
		{name: "shutdown failure", failed: true, wantError: "no disks changed", wantShutdown: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := Manifest{Name: "demo", Services: map[string]Service{"redis": {VMID: 2107}}}
			owner, _ := serviceTags(m.Name, "redis", "")
			store, plugin, root, data := "local-lvm", "lvmthin", "vm-2107-disk-0", "vm-2107-disk-1"
			if tc.nfs {
				store, plugin, root, data = "shared", "nfs", "2107/vm-2107-disk-0.raw", "2107/vm-2107-disk-1.raw"
			}
			cfg := api.LXCVolumeConfig{Hostname: "demo-redis", RootFS: store + ":" + root, Unprivileged: true, Tags: owner}
			if tc.data {
				cfg.Mounts = map[string]string{"mp0": store + ":" + data + ",mp=/data"}
				m.Services["redis"] = Service{VMID: 2107, Mounts: []api.LXCMount{{Storage: store, Target: "/data"}}}
			}
			storage := []*api.Storage{{Name: store, Content: "rootdir", Plugintype: plugin}}
			guests := []*api.VM{{ID: 2107, Name: cfg.Hostname, Type: api.VMTypeLXC, Status: api.VMStatusRunning, Tags: owner}}
			b := &downTestBackend{failShutdown: tc.failed, retentionTestBackend: retentionTestBackend{
				hiddenDisk: tc.hidden, replacementTestBackend: replacementTestBackend{
					testBackend: testBackend{guests: guests}, configs: map[int]api.LXCVolumeConfig{2107: cfg},
				},
			}}
			rows, err := PreviewDown(t.Context(), b, m, storage, guests, 0)
			require.NoError(t, err)
			if tc.nfs {
				_, err := previewDownService(m, storage, Action{Service: "redis", VMID: 2107, Hostname: cfg.Hostname}, cfg, map[string]bool{})
				require.ErrorContains(t, err, "rootfs must be an owned volume")
			}
			rows, err = StopForDown(t.Context(), b, m, storage, guests, rows, 0, tc.volumes)
			require.Equal(t, tc.wantShutdown, len(b.shutdowns) != 0)
			require.Empty(t, b.deleted)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				return
			}
			require.NoError(t, err)
			ids, err := DeleteDownSources(t.Context(), b, m, storage, rows)
			require.NoError(t, err)
			require.Equal(t, []int{2107}, ids)
		})
	}
}

func TestOwnedDownVolumeRejectsForeignNFSPaths(t *testing.T) {
	storage := []*api.Storage{{Name: "shared", Content: "rootdir", Plugintype: "nfs"}}
	for _, volume := range []string{
		"shared:999/vm-2107-disk-0.raw",
		"shared:2107/vm-999-disk-0.raw",
		"shared:2107/../vm-2107-disk-0.raw",
		"shared:2107/vm-2107-disk-0.qcow2",
	} {
		require.False(t, ownedDownVolume(volume, "shared", 2107, storage), volume)
	}
}

func TestPreviewDown(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	redis := m.Services["redis"]
	redis.VMID = 2107
	m.Services["redis"] = redis
	delete(m.Services, "nginx")
	owner, image := serviceTags(m.Name, "redis", redis.Image)
	tags := owner + ";" + image
	storage := []*api.Storage{{Name: "local-lvm", Content: "rootdir", Plugintype: "lvmthin"}}
	guests := []*api.VM{
		{ID: 2107, Name: "demo-redis", Type: api.VMTypeLXC, Status: api.VMStatusStopped, Tags: tags},
		{ID: 2114, Name: "carrier", Type: api.VMTypeLXC, Status: api.VMStatusStopped},
	}
	for _, tc := range []struct {
		name, extraSlot, extraTag, root, wantError string
	}{
		{name: "valid", root: "local-lvm:vm-2107-disk-0,size=2G"},
		{name: "parked", root: "local-lvm:vm-2107-disk-0", extraTag: ";" + parkedTag, wantError: "outside a trial"},
		{name: "foreign root", root: "local-lvm:vm-999-disk-0", wantError: "rootfs must be an owned volume"},
		{name: "extra disk", root: "local-lvm:vm-2107-disk-0", extraSlot: "unused1", wantError: "additional or unused"},
		{name: "root also mounted as data", root: "local-lvm:vm-2107-disk-1", wantError: "data mount must match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mount := "local-lvm:vm-2107-disk-1,mp=/data,backup=1,size=1G"
			source := api.LXCVolumeConfig{Hostname: "demo-redis", RootFS: tc.root, Tags: tags + tc.extraTag,
				Unprivileged: true, Mounts: map[string]string{"mp0": mount}}
			if tc.extraSlot != "" {
				source.Mounts[tc.extraSlot] = "local-lvm:vm-2107-disk-2"
			}
			b := &replacementTestBackend{configs: map[int]api.LXCVolumeConfig{
				2107: source,
				2114: {Unprivileged: true, Mounts: map[string]string{"unused0": "local-lvm:vm-2114-disk-1"}},
			}}
			preview, err := PreviewDown(t.Context(), b, m, storage, guests, 2114)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				return
			}
			require.NoError(t, err)
			require.Len(t, preview, 1)
			require.Equal(t, "local-lvm:vm-2107-disk-0", preview[0].RootFS)
			require.Equal(t, &RetainedMount{"local-lvm:vm-2107-disk-1", "mp0", "unused1", mount}, preview[0].Retain)
		})
	}
}
