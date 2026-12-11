package stacks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api"
)

type testBackend struct {
	guests       []*api.VM
	creates      int
	pulls        int
	lastTemplate string
	rejectConfig bool
}

func (*testBackend) CheckID(int) error { return nil }
func (b *testBackend) EnsureImage(_ context.Context, storage, source, filename string) (string, error) {
	if strings.HasPrefix(source, storage+":vztmpl/") {
		return source, nil
	}
	b.pulls++
	return storage + ":vztmpl/" + filename + ".tar", nil
}
func (b *testBackend) Create(_ context.Context, opts api.LXCCreateOptions) error {
	b.creates++
	b.lastTemplate = opts.OSTemplate
	b.guests = append(b.guests, &api.VM{
		ID: opts.VMID, Name: opts.Hostname, Type: api.VMTypeLXC,
		Status: api.VMStatusStopped, Tags: strings.Join(opts.Tags, ";"),
	})
	return nil
}

func TestUpFromNativeTemplate(t *testing.T) {
	const template = "local:vztmpl/debian-template.tar.zst"
	m := Manifest{Name: "demo", Node: "pve2", RootStorage: "local-lvm",
		Services: map[string]Service{"db": {VMID: 2125, Template: template}}}
	storages := []*api.Storage{{Name: "local", Content: "vztmpl"}, {Name: "local-lvm", Content: "rootdir"}}
	b := &testBackend{}
	plan, err := BuildPlan(m, storages, nil)
	require.NoError(t, err)
	_, err = Up(t.Context(), b, m, plan)
	require.NoError(t, err)
	require.Equal(t, template, b.lastTemplate)
	require.Zero(t, b.pulls)
	plan, err = BuildPlan(m, storages, b.guests)
	require.NoError(t, err)
	require.Equal(t, "unchanged", plan[0].Action)
}

type scriptTestBackend struct {
	testBackend
	installs int
	fail     bool
}

func (b *scriptTestBackend) InstallStackScript(_ context.Context, _ Manifest, a Action, owner, source string) error {
	b.installs++
	tags := owner + ";" + source
	if b.fail {
		tags = ScriptPendingTag(owner)
	}
	b.guests = append(b.guests, &api.VM{ID: a.VMID, Name: a.Hostname, Type: api.VMTypeLXC,
		Status: api.VMStatusRunning, Tags: tags})
	if b.fail {
		return errors.New("installer failed")
	}
	return nil
}

func TestScriptServiceRerun(t *testing.T) {
	m := Manifest{Name: "demo", Node: "pve2", ImageStorage: "local", RootStorage: "local-lvm",
		Services: map[string]Service{"os": {VMID: 2125, Script: "alpine"}}}
	storages := []*api.Storage{{Name: "local", Content: "vztmpl"}, {Name: "local-lvm", Content: "rootdir"}}
	for _, fail := range []bool{false, true} {
		b := &scriptTestBackend{fail: fail}
		plan, err := BuildPlan(m, storages, nil)
		require.NoError(t, err)
		_, err = Up(t.Context(), b, m, plan)
		if fail {
			require.ErrorContains(t, err, "installer failed")
		} else {
			require.NoError(t, err)
		}
		plan, err = BuildPlan(m, storages, b.guests)
		require.NoError(t, err)
		_, err = Up(t.Context(), b, m, plan)
		if fail {
			require.ErrorContains(t, err, "pending Community Script")
		} else {
			require.NoError(t, err)
		}
		require.Equal(t, 1, b.installs)
		require.Zero(t, b.creates)
	}
}
func (b *testBackend) Configure(context.Context, int, api.LXCRuntimeOptions) error {
	if b.rejectConfig {
		return errors.New("config rejected")
	}
	return nil
}
func (b *testBackend) Start(_ context.Context, id int) error {
	for _, guest := range b.guests {
		if guest.ID == id {
			guest.Status = api.VMStatusRunning
			return nil
		}
	}
	return errors.New("guest missing")
}

func TestUpResumesAfterConfigurationFailure(t *testing.T) {
	m, err := ReadManifest(strings.NewReader(sample))
	require.NoError(t, err)
	for name, id := range map[string]int{"nginx": 2106, "redis": 2107} {
		service := m.Services[name]
		service.VMID = id
		m.Services[name] = service
	}
	storage := []*api.Storage{{Name: "local", Content: "vztmpl"}, {Name: "local-lvm", Content: "rootdir"}}
	backend := &testBackend{rejectConfig: true}
	plan, err := BuildPlan(m, storage, backend.guests)
	require.NoError(t, err)

	blocked := append([]Action(nil), plan...)
	blocked[1].Action = "blocked"
	_, err = Up(t.Context(), backend, m, blocked)
	require.Error(t, err)
	require.Zero(t, backend.pulls)

	_, err = Up(t.Context(), backend, m, plan)
	require.ErrorContains(t, err, "config rejected")
	require.Equal(t, 1, backend.creates)
	require.Equal(t, api.VMStatusStopped, backend.guests[0].Status)

	backend.rejectConfig = false
	plan, err = BuildPlan(m, storage, backend.guests)
	require.NoError(t, err)
	require.Equal(t, "start", plan[0].Action)
	_, err = Up(t.Context(), backend, m, plan)
	require.NoError(t, err)
	require.Equal(t, 2, backend.creates)

	plan, err = BuildPlan(m, storage, backend.guests)
	require.NoError(t, err)
	results, err := Up(t.Context(), backend, m, plan)
	require.NoError(t, err)
	require.Equal(t, "unchanged", results[0].Action)
	require.Equal(t, "unchanged", results[1].Action)
	require.Equal(t, 2, backend.pulls)
}
