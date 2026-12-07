package stacks

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/pkg/api"
)

const parkedTag = "pvetui-replacement-parked"

// ReplacementBackend provides guarded volume operations on one node.
type ReplacementBackend interface {
	Backend
	ListGuests(ctx context.Context) ([]*api.VM, error)
	ReadVolumeConfig(ctx context.Context, id int) (api.LXCVolumeConfig, error)
	SetTags(ctx context.Context, id int, digest, tags string) error
	MoveDataMount(ctx context.Context, source, target int, slot, sourceDigest, targetDigest string) error
}

// Replacement describes a stopped source and a candidate that is not promoted.
type Replacement struct {
	Service   string `json:"service"`
	Source    int    `json:"source_vmid"`
	Candidate int    `json:"candidate_vmid"`
	Mount     string `json:"mount"`
	Volume    string `json:"volume"`
	State     string `json:"state"`
}

// TrialReplacement previews or runs one same-node LVM-thin volume transfer.
// A trial never deletes or promotes either guest. Failed trials require manual
// reconciliation before the source can be used again.
func TrialReplacement(ctx context.Context, backend ReplacementBackend, m Manifest, storages []*api.Storage, guests []*api.VM, name string, candidate int, apply bool) (Replacement, error) {
	service, ok := m.Services[name]
	result := Replacement{Service: name, Source: service.VMID, Candidate: candidate, State: "planned"}
	if !ok || service.VMID == 0 || candidate < 100 || candidate > 999999999 || candidate == service.VMID {
		return result, fmt.Errorf("replacement requires a declared service VMID and a distinct candidate VMID")
	}
	for _, other := range m.Services {
		if other.VMID == candidate {
			return result, fmt.Errorf("candidate VMID is reserved by the stack")
		}
	}
	if len(service.Mounts) != 1 {
		return result, fmt.Errorf("replacement trials require exactly one declared data mount")
	}
	mount := service.Mounts[0]
	if !supports(storages, service.sourceStorage(m.ImageStorage), "vztmpl") || !supports(storages, m.RootStorage, "rootdir") {
		return result, fmt.Errorf("image or rootfs storage does not support the required content")
	}
	lvmThin := false
	for _, storage := range storages {
		if storage != nil && storage.Name == mount.Storage && storage.Plugintype == "lvmthin" {
			lvmThin = supports(storages, mount.Storage, "rootdir")
		}
	}
	if !lvmThin {
		return result, fmt.Errorf("replacement trials require active LVM-thin data storage")
	}
	hostname := fmt.Sprintf("pvetui-replacement-%d", candidate)
	for _, guest := range guests {
		if guest != nil && (guest.ID == candidate || strings.EqualFold(guest.Name, hostname)) {
			return result, fmt.Errorf("candidate VMID or hostname is already in use")
		}
	}
	expected := Action{Service: name, Hostname: m.Name + "-" + name, VMID: service.VMID}
	source, reason := findOwned(m.Name, expected, guests)
	if reason != "" || source == nil || source.Status != api.VMStatusStopped {
		return result, fmt.Errorf("replacement source must be an owned, stopped LXC")
	}
	sourceConfig, err := backend.ReadVolumeConfig(ctx, source.ID)
	if err != nil {
		return result, err
	}
	ownerTag, imageTag := serviceTags(m.Name, name, service.source())
	validSource := func(c api.LXCVolumeConfig) bool {
		return c.Unprivileged && c.Hostname == expected.Hostname && hasTag(strings.Split(c.Tags, ";"), ownerTag)
	}
	sourceTags := strings.Split(sourceConfig.Tags, ";")
	if !validSource(sourceConfig) || hasTag(sourceTags, parkedTag) || countTags(sourceTags, "pvetui-trial-") != 0 ||
		countTags(sourceTags, restoreTagPrefix) != 0 || hasTag(sourceTags, teardownParkedTag) {
		return result, fmt.Errorf("source is not an unprivileged stack LXC or already has a replacement trial")
	}
	result.Mount, result.Volume, err = matchingDataMount(sourceConfig, source.ID, mount)
	if err != nil {
		return result, err
	}
	if err := backend.CheckID(candidate); err != nil {
		return result, fmt.Errorf("candidate VMID is not confirmed available: %w", err)
	}
	if !apply {
		return result, nil
	}
	archive, err := backend.EnsureImage(ctx, service.sourceStorage(m.ImageStorage), service.source(), imageTag)
	if err != nil {
		return result, err
	}
	candidateTag := replacementTag(m.Name, name, source.ID, candidate)
	err = backend.Create(ctx, api.LXCCreateOptions{
		VMID: candidate, Hostname: hostname, OSTemplate: archive,
		RootFSStorage: m.RootStorage, RootFSSizeGB: positiveOr(service.RootSizeGB, 8),
		Cores: positiveOr(service.Cores, 1), MemoryMB: positiveOr(service.MemoryMB, 512),
		Bridge: service.Bridge, Network: service.Network, Unprivileged: true, Tags: []string{candidateTag, imageTag},
	})
	if err != nil {
		return result, fmt.Errorf("create candidate: %w", err)
	}
	runtime := api.LXCRuntimeOptions{Environment: service.Environment, Entrypoint: service.Entrypoint}
	if err := backend.Configure(ctx, candidate, runtime); err != nil {
		return result, fmt.Errorf("configure candidate: %w", err)
	}
	target, err := backend.ReadVolumeConfig(ctx, candidate)
	if err != nil {
		return result, err
	}
	if !target.Unprivileged || target.Hostname != hostname || !hasTag(strings.Split(target.Tags, ";"), candidateTag) || len(target.Mounts) != 0 {
		return result, fmt.Errorf("candidate must be the expected unprivileged LXC with no data mounts")
	}
	parkedTags := sourceConfig.Tags + ";" + parkedTag + ";" + candidateTag
	if err := backend.SetTags(ctx, source.ID, sourceConfig.Digest, parkedTags); err != nil {
		return result, fmt.Errorf("mark source as parked: %w", err)
	}
	parked, err := backend.ReadVolumeConfig(ctx, source.ID)
	if err != nil {
		return result, err
	}
	slot, volume, matchErr := matchingDataMount(parked, source.ID, mount)
	trialTags := strings.Split(parked.Tags, ";")
	if !validSource(parked) || !hasTag(trialTags, parkedTag) || !hasTag(trialTags, candidateTag) ||
		matchErr != nil || slot != result.Mount || volume != result.Volume {
		return result, fmt.Errorf("source configuration changed before volume reassignment")
	}
	if err := backend.MoveDataMount(ctx, source.ID, candidate, slot, parked.Digest, target.Digest); err != nil {
		return result, fmt.Errorf("move data mount: %w", err)
	}
	moved, err := backend.ReadVolumeConfig(ctx, candidate)
	if err != nil {
		return result, err
	}
	movedSlot, movedVolume, err := matchingDataMount(moved, candidate, mount)
	if err != nil || movedSlot != slot || !moved.Unprivileged || moved.Hostname != hostname ||
		!hasTag(strings.Split(moved.Tags, ";"), candidateTag) {
		return result, fmt.Errorf("could not verify the candidate data mount after reassignment")
	}
	result.Volume = movedVolume
	released, err := backend.ReadVolumeConfig(ctx, source.ID)
	if err != nil {
		return result, err
	}
	if !validSource(released) || !hasTag(strings.Split(released.Tags, ";"), parkedTag) || len(released.Mounts) != 0 {
		return result, fmt.Errorf("could not verify the parked source released its data mount")
	}
	if err := backend.Start(ctx, candidate); err != nil {
		return result, fmt.Errorf("start candidate: %w", err)
	}
	fresh, err := backend.ListGuests(ctx)
	if err != nil {
		return result, err
	}
	for _, guest := range fresh {
		if guest != nil && guest.ID == candidate && guest.Type == api.VMTypeLXC && guest.Name == hostname &&
			guest.Status == api.VMStatusRunning &&
			hasTag(strings.Split(guest.Tags, ";"), candidateTag) {
			result.State = "candidate-running"
			return result, nil
		}
	}
	return result, fmt.Errorf("candidate running state was not confirmed")
}

func replacementTag(stack, service string, source, candidate int) string {
	return tag("pvetui-trial-", fmt.Sprintf("%s\x00%s\x00%d\x00%d", stack, service, source, candidate))
}

func matchingDataMount(config api.LXCVolumeConfig, id int, mount api.LXCMount) (string, string, error) {
	return findDataMount(config, id, mount, func(volume string) bool {
		prefix := fmt.Sprintf("%s:vm-%d-disk-", mount.Storage, id)
		name, ok := strings.CutPrefix(volume, prefix)
		index, err := strconv.Atoi(name)
		return ok && err == nil && index >= 0
	})
}

func findDataMount(config api.LXCVolumeConfig, id int, mount api.LXCMount, owns func(string) bool) (string, string, error) {
	for slot, raw := range config.Mounts {
		parts := strings.Split(raw, ",")
		volume := strings.TrimPrefix(parts[0], "volume=")
		if len(config.Mounts) == 1 && strings.HasPrefix(slot, "mp") && owns(volume) && hasTag(parts[1:], "mp="+mount.Target) {
			return slot, volume, nil
		}
	}
	return "", "", fmt.Errorf("VMID %d does not have exactly one matching owned data mount", id)
}
