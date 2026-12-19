package stacks

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

const sample = `version: 1
name: demo
node: pve2
image_storage: local
rootfs_storage: local-lvm
services:
  redis:
    image: redis:7-alpine
    mounts:
      - storage: local-lvm
        size_gib: 1
        target: /data
  nginx:
    image: nginx:latest
    environment:
      APP_MODE: test
`

func TestReadManifest(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	require.Equal(t, "test", m.Services["nginx"].Environment["APP_MODE"])
	require.Equal(t, "/data", m.Services["redis"].Mounts[0].Target)
	for _, input := range []string{
		sample + "---\n{}\n",
		sample + "    unknown: sensitive-marker\n",
		strings.Replace(sample, "version: 1", "version: 2", 1),
		strings.Replace(sample, "target: /data", "target: /", 1),
		strings.Replace(sample, "nginx:latest", "https://example.invalid/foo", 1),
	} {
		_, err := ReadManifest(strings.NewReader(input))
		require.Error(t, err)
		require.NotContains(t, err.Error(), "sensitive-marker")
	}
}

func TestReadManifestNetwork(t *testing.T) {
	input := strings.Replace(sample, "    image: nginx:latest", "    image: nginx:latest\n    vlan: 42\n    ipv4: 192.0.2.10/24\n    gateway: 192.0.2.1", 1)
	m, err := ReadManifest(strings.NewReader(input))
	require.NoError(t, err)
	net0, err := m.Services["nginx"].Network.Net0("")
	require.NoError(t, err)
	require.Equal(t, "name=eth0,bridge=vmbr0,ip=192.0.2.10/24,tag=42,gw=192.0.2.1", net0)
	_, err = ReadManifest(strings.NewReader(strings.Replace(input, "    image: redis:7-alpine", "    image: redis:7-alpine\n    ipv4: 192.0.2.10/25", 1)))
	require.ErrorContains(t, err, "same static IPv4 address")
}

func TestReadDockerScriptService(t *testing.T) {
	input := strings.Replace(sample, "    image: nginx:latest\n    environment:\n      APP_MODE: test",
		"    vmid: 2125\n    community_script: docker\n    script_vars:\n      var_docker_compose: \"y\"", 1)
	m, err := ReadManifest(strings.NewReader(input))
	require.NoError(t, err)
	require.Equal(t, "docker", m.Services["nginx"].Script)
	require.Equal(t, "y", m.Services["nginx"].ScriptVars["var_docker_compose"])
	m, err = ReadManifest(strings.NewReader(strings.Replace(input, "community_script: docker", "community_script: ct/docker.sh", 1)))
	require.NoError(t, err)
	require.Equal(t, "ct/docker.sh", m.Services["nginx"].Script)
	m, err = ReadManifest(strings.NewReader(strings.Replace(input, "community_script: docker", "community_script: dev:ct/docker.sh", 1)))
	require.NoError(t, err)
	require.Equal(t, "dev:ct/docker.sh", m.Services["nginx"].Script)
	_, err = ReadManifest(strings.NewReader(strings.Replace(input, "community_script: docker", "community_script: dev:vm/docker.sh", 1)))
	require.ErrorContains(t, err, "ct/ path")
	_, err = ReadManifest(strings.NewReader(strings.Replace(input, "community_script: docker", "community_script: ../docker", 1)))
	require.ErrorContains(t, err, "script slug")
}

func TestReadNativeTemplate(t *testing.T) {
	const native = "local:vztmpl/debian-template.tar.zst"
	input := strings.Replace(sample, "image: redis:7-alpine", "template: "+native, 1)
	m, err := ReadManifest(strings.NewReader(input))
	require.NoError(t, err)
	require.Equal(t, native, m.Services["redis"].source())
	require.Equal(t, "local", m.Services["redis"].sourceStorage("other"))
	for _, invalid := range []string{
		strings.Replace(input, native, "local:vztmpl/../bad.tar", 1),
		strings.Replace(input, "template: "+native, "template: "+native+"\n    image: redis:7-alpine", 1),
		strings.Replace(input, "template: "+native, "template: "+native+"\n    entrypoint: /bin/sh", 1),
		strings.Replace(input, "image_storage: local\n", "", 1),
	} {
		_, err := ReadManifest(strings.NewReader(invalid))
		require.Error(t, err)
	}
}

func TestBuildPlan(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	storage := []*api.Storage{
		{Name: "local", Content: "iso,vztmpl"},
		{Name: "local-lvm", Content: "rootdir,images"},
	}
	owner := tag("pvetui-stack-", "demo\x00nginx")
	image := tag("pvetui-image-", "nginx:latest")
	stopped := &api.VM{ID: 233, Name: "demo-nginx", Type: api.VMTypeLXC, Status: api.VMStatusStopped, Tags: owner + ";" + image}
	for _, tc := range []struct {
		name   string
		guests []*api.VM
		want   string
	}{
		{name: "empty", want: "create"},
		{name: "untagged collision", guests: []*api.VM{{Name: "demo-nginx"}}, want: "blocked"},
		{name: "owned stopped", guests: []*api.VM{stopped}, want: "start"},
		{name: "owned running", guests: []*api.VM{{ID: 233, Name: "demo-nginx", Type: api.VMTypeLXC, Status: api.VMStatusRunning, Tags: stopped.Tags}}, want: "unchanged"},
		{name: "multiple owners", guests: []*api.VM{stopped, stopped}, want: "blocked"},
		{name: "image changed", guests: []*api.VM{{ID: 233, Name: "demo-nginx", Type: api.VMTypeLXC, Tags: owner + ";" + tag("pvetui-image-", "nginx:old")}}, want: "replace-required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actions, err := BuildPlan(m, storage, tc.guests)
			require.NoError(t, err)
			require.Len(t, actions, 2)
			require.Equal(t, "nginx", actions[0].Service)
			require.Equal(t, tc.want, actions[0].Action)
			require.Equal(t, "create", actions[1].Action)
		})
	}
	_, err = BuildPlan(m, storage[:1], nil)
	require.ErrorContains(t, err, "rootdir")
	redis := m.Services["redis"]
	redis.Mounts[0].Storage = "missing"
	_, err = BuildPlan(m, storage, nil)
	require.ErrorContains(t, err, "mount storage")
}
