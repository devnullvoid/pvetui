package stacks

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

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
