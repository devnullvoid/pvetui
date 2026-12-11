package stacks

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/pkg/api"
)

// TeardownBackend verifies current retention and deletes only ordinary stopped LXCs.
type TeardownBackend interface {
	DownInventory
	ListGuests(ctx context.Context) ([]*api.VM, error)
	ListOwnedVolumes(ctx context.Context, storage string, id int) ([]string, error)
	CheckNoSnapshots(ctx context.Context, id int) error
	DeleteStoppedLXC(ctx context.Context, id int) error
}

// DeleteRetainedSources verifies the completed retention plan before deleting
// sources. Concurrent Proxmox changes are unsupported; DELETE has no digest.
func DeleteRetainedSources(ctx context.Context, b TeardownBackend, m Manifest, storages []*api.Storage, rows []DownService, carrier int, events []RetentionEvent, seal RetentionSeal) ([]int, error) {
	if carrier < 100 || carrier > 999999999 || len(rows) != len(m.Services) || len(seal.SourceDigests) != len(rows) || seal.CarrierDigest == "" {
		return nil, fmt.Errorf("journal does not cover the entire manifest and carrier")
	}
	byID := make(map[int]RetentionEvent, len(events))
	slots := make(map[string]bool)
	for _, event := range events {
		slot, ok := strings.CutPrefix(event.Mount.CarrierSlot, "unused")
		index, err := strconv.Atoi(slot)
		_, exists := byID[event.VMID]
		if !ok || err != nil || index < 0 || index >= 256 || slot != strconv.Itoa(index) || exists || slots[event.Mount.CarrierSlot] {
			return nil, fmt.Errorf("journal has invalid or duplicate retained VMIDs or carrier slots")
		}
		byID[event.VMID] = event
		slots[event.Mount.CarrierSlot] = true
	}
	seen := make(map[string]bool)
	expectedEvents := 0
	for _, row := range rows {
		service, ok := m.Services[row.Service]
		if !ok || seen[row.Service] || row.VMID < 100 || row.VMID != service.VMID || row.VMID == carrier || seal.SourceDigests[row.VMID] == "" {
			return nil, fmt.Errorf("journal source does not match the manifest")
		}
		seen[row.Service] = true
		rootStorage, _, _ := strings.Cut(row.RootFS, ":")
		if !ownedThinVolume(row.RootFS, rootStorage, row.VMID, storages) {
			return nil, fmt.Errorf("source %d does not have a supported root disk", row.VMID)
		}
		if row.Retain == nil && len(service.Mounts) == 0 {
			continue
		}
		if row.Retain == nil || len(service.Mounts) != 1 {
			return nil, fmt.Errorf("journal mount count does not match service %s", row.Service)
		}
		expectedEvents++
		event, ok := byID[row.VMID]
		mount := service.Mounts[0]
		if !ok || event.State != "retained" || event.Mount != *row.Retain || row.Retain.Volume == row.RootFS ||
			!ownedThinVolume(row.Retain.Volume, mount.Storage, row.VMID, storages) ||
			!ownedThinVolume(event.NewVolume, mount.Storage, carrier, storages) ||
			!hasTag(strings.Split(row.Retain.Mount, ","), "mp="+mount.Target) {
			return nil, fmt.Errorf("journal does not prove retention of service %s", row.Service)
		}
	}
	if len(events) != expectedEvents {
		return nil, fmt.Errorf("journal includes unexpected retention results")
	}
	verifyCarrier := func(guests []*api.VM) error {
		if !stoppedLXC(guests, carrier) {
			return fmt.Errorf("retention carrier is not stopped on the target node")
		}
		config, err := b.ReadVolumeConfig(ctx, carrier)
		if err != nil {
			return err
		}
		if !validRetentionCarrier(config) || config.Digest != seal.CarrierDigest {
			return fmt.Errorf("retention carrier configuration changed after journaling")
		}
		return verifyRetainedInventory(ctx, b, carrier, config, events)
	}
	guests, err := b.ListGuests(ctx)
	if err != nil {
		return nil, err
	}
	if err := verifyCarrier(guests); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := verifyDeletionSource(ctx, b, m, storages, guests, row, seal.SourceDigests[row.VMID]); err != nil {
			return nil, err
		}
	}
	deleted := make([]int, 0, len(rows))
	for _, row := range rows {
		guests, err = b.ListGuests(ctx)
		if err != nil {
			return deleted, err
		}
		if err := verifyCarrier(guests); err != nil {
			return deleted, err
		}
		if err := verifyDeletionSource(ctx, b, m, storages, guests, row, seal.SourceDigests[row.VMID]); err != nil {
			return deleted, err
		}
		if err := b.DeleteStoppedLXC(ctx, row.VMID); err != nil {
			return deleted, fmt.Errorf("delete VMID %d: %w", row.VMID, err)
		}
		deleted = append(deleted, row.VMID)
	}
	return deleted, nil
}

func verifyRetainedInventory(ctx context.Context, b ownedVolumeReader, carrier int, config api.LXCVolumeConfig, events []RetentionEvent) error {
	for _, event := range events {
		storage, _, _ := strings.Cut(event.NewVolume, ":")
		if config.Mounts[event.Mount.CarrierSlot] != event.NewVolume {
			return fmt.Errorf("retained mount not found in carrier configuration")
		}
		volumes, err := b.ListOwnedVolumes(ctx, storage, carrier)
		if err != nil {
			return err
		}
		if !hasTag(volumes, event.NewVolume) {
			return fmt.Errorf("retained volume not found in carrier storage inventory")
		}
	}
	return nil
}

func verifyDeletionSource(ctx context.Context, b TeardownBackend, m Manifest, storages []*api.Storage, guests []*api.VM, row DownService, digest string) error {
	expected := Action{Service: row.Service, Hostname: m.Name + "-" + row.Service, VMID: row.VMID}
	guest, reason := findOwned(m.Name, expected, guests)
	if reason != "" || guest == nil || guest.Status != api.VMStatusStopped {
		return fmt.Errorf("VMID %d is not an owned, stopped source", row.VMID)
	}
	source, err := b.ReadVolumeConfig(ctx, row.VMID)
	if err != nil {
		return err
	}
	tags := strings.Split(source.Tags, ";")
	owner, _ := serviceTags(m.Name, row.Service, "")
	if source.Digest != digest || source.Hostname != expected.Hostname || !source.Unprivileged || source.Locked || source.Protected ||
		len(source.Mounts) != 0 || rootVolume(source.RootFS) != row.RootFS || !hasTag(tags, owner) ||
		countTags(tags, "pvetui-stack-") != 1 || countTags(tags, "pvetui-trial-") != 0 || hasTag(tags, parkedTag) ||
		(row.Retain != nil) != hasTag(tags, teardownParkedTag) {
		return fmt.Errorf("VMID %d config does not match the sealed, emptied source", row.VMID)
	}
	if err := verifyOwnedVolumes(ctx, b, storages, row.VMID, []string{row.RootFS}); err != nil {
		return err
	}
	return b.CheckNoSnapshots(ctx, row.VMID)
}
