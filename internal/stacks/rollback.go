package stacks

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/pkg/api"
)

// RollbackBackend provides guarded mount reassignment and graceful shutdown.
type RollbackBackend interface {
	StopBackend
	ReadVolumeConfig(ctx context.Context, id int) (api.LXCVolumeConfig, error)
	SetTags(ctx context.Context, id int, digest, tags string) error
	MoveDataMount(ctx context.Context, source, target int, slot, sourceDigest, targetDigest string) error
}

// RollbackReplacement returns an intact trial mount to its stopped source.
// It leaves both guests stopped and refuses partial or ambiguous trials.
func RollbackReplacement(ctx context.Context, b RollbackBackend, m Manifest, guests []*api.VM, name string, candidate int, apply bool) (Replacement, error) {
	service, ok := m.Services[name]
	result := Replacement{Service: name, Source: service.VMID, Candidate: candidate, State: "rollback-planned"}
	if !ok || service.VMID < 100 || candidate < 100 || candidate > 999999999 || candidate == service.VMID || len(service.Mounts) != 1 {
		return result, fmt.Errorf("rollback requires a declared service VMID, one data mount, and a distinct candidate VMID")
	}
	host := fmt.Sprintf("pvetui-replacement-%d", candidate)
	expected := Action{Service: name, Hostname: m.Name + "-" + name, VMID: service.VMID}
	owner, _ := serviceTags(m.Name, name, service.Image)
	trial := replacementTag(m.Name, name, service.VMID, candidate)
	sourceMatches := func(config api.LXCVolumeConfig) bool {
		tags := strings.Split(config.Tags, ";")
		return config.Unprivileged && config.Hostname == expected.Hostname && hasTag(tags, owner) &&
			hasTag(tags, parkedTag) && hasTag(tags, trial) && countTags(tags, "pvetui-trial-") == 1
	}
	candidateMatches := func(config api.LXCVolumeConfig) bool {
		tags := strings.Split(config.Tags, ";")
		return config.Unprivileged && config.Hostname == host && hasTag(tags, trial) &&
			countTags(tags, "pvetui-trial-") == 1 && countTags(tags, "pvetui-stack-") == 0
	}
	checkGuests := func(inventory []*api.VM) (string, error) {
		source, reason := findOwned(m.Name, expected, inventory)
		if reason != "" || source == nil || source.Status != api.VMStatusStopped {
			return "", fmt.Errorf("rollback source must be an owned, stopped LXC")
		}
		for _, guest := range inventory {
			if guest != nil && guest.ID == candidate && guest.Type == api.VMTypeLXC && !guest.Template && guest.Name == host &&
				(guest.Status == api.VMStatusRunning || guest.Status == api.VMStatusStopped) {
				return guest.Status, nil
			}
		}
		return "", fmt.Errorf("candidate is not the expected running or stopped LXC")
	}
	readPair := func() (api.LXCVolumeConfig, api.LXCVolumeConfig, error) {
		source, err := b.ReadVolumeConfig(ctx, service.VMID)
		if err != nil {
			return source, api.LXCVolumeConfig{}, err
		}
		target, err := b.ReadVolumeConfig(ctx, candidate)
		if err != nil {
			return source, target, err
		}
		if !sourceMatches(source) || !candidateMatches(target) {
			return source, target, fmt.Errorf("source and candidate do not belong to the same parked trial")
		}
		return source, target, nil
	}
	state, err := checkGuests(guests)
	if err != nil {
		return result, err
	}
	source, target, err := readPair()
	if err != nil {
		return result, err
	}
	mount := service.Mounts[0]
	result.Mount, result.Volume, err = matchingDataMount(target, candidate, mount)
	if err != nil || len(source.Mounts) != 0 {
		return result, fmt.Errorf("rollback requires the matching mount on the candidate and an empty source mount configuration")
	}
	if !apply {
		return result, nil
	}
	if state == api.VMStatusRunning {
		if err := b.Shutdown(ctx, candidate); err != nil {
			return result, fmt.Errorf("shut down candidate: %w", err)
		}
	}
	fresh, err := b.ListGuests(ctx)
	if err != nil {
		return result, err
	}
	state, err = checkGuests(fresh)
	if err != nil || state != api.VMStatusStopped {
		return result, fmt.Errorf("could not confirm both trial guests are stopped")
	}
	source, target, err = readPair()
	if err != nil {
		return result, err
	}
	slot, volume, err := matchingDataMount(target, candidate, mount)
	if err != nil || slot != result.Mount || volume != result.Volume || len(source.Mounts) != 0 {
		return result, fmt.Errorf("trial mount changed before rollback")
	}
	if err := b.MoveDataMount(ctx, candidate, service.VMID, slot, target.Digest, source.Digest); err != nil {
		return result, fmt.Errorf("return data mount: %w", err)
	}
	source, target, err = readPair()
	if err != nil {
		return result, err
	}
	restoredSlot, restoredVolume, err := matchingDataMount(source, service.VMID, mount)
	if err != nil || restoredSlot != slot || len(target.Mounts) != 0 {
		return result, fmt.Errorf("could not verify returned mount; source remains parked")
	}
	tags := slices.DeleteFunc(strings.Split(source.Tags, ";"), func(value string) bool {
		return value == parkedTag || value == trial
	})
	if err := b.SetTags(ctx, service.VMID, source.Digest, strings.Join(tags, ";")); err != nil {
		return result, fmt.Errorf("clear parked source tags: %w", err)
	}
	result.Volume, result.State = restoredVolume, "rolled-back"
	return result, nil
}
