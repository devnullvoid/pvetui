package stacks

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/pkg/api"
)

const teardownParkedTag = "pvetui-teardown-parked"

// RetentionBackend reads live ownership and moves mounts without deleting guests.
type RetentionBackend interface {
	DownInventory
	ListGuests(ctx context.Context) ([]*api.VM, error)
	ListOwnedVolumes(ctx context.Context, storage string, id int) ([]string, error)
	SetTags(ctx context.Context, id int, digest, tags string) error
	ParkMount(ctx context.Context, source, carrier int, mount RetainedMount, sourceDigest, carrierDigest string) error
}

// RetentionEvent records a transfer attempt or its verified result.
type RetentionEvent struct {
	State     string        `json:"state"`
	VMID      int           `json:"vmid"`
	Mount     RetainedMount `json:"mount"`
	NewVolume string        `json:"retained_volume,omitempty"`
}

// RetentionSeal pins the configurations observed after verified retention.
type RetentionSeal struct {
	CarrierDigest string         `json:"carrier_digest"`
	SourceDigests map[int]string `json:"source_digests"`
}

// SealRetention captures the current configuration digests for later teardown.
func SealRetention(ctx context.Context, b RetentionBackend, rows []DownService, carrier int, events []RetentionEvent) (RetentionSeal, error) {
	seal := RetentionSeal{SourceDigests: make(map[int]string)}
	config, err := b.ReadVolumeConfig(ctx, carrier)
	if err != nil {
		return seal, err
	}
	if !validRetentionCarrier(config) {
		return seal, fmt.Errorf("carrier changed before sealing retention")
	}
	for _, event := range events {
		if config.Mounts[event.Mount.CarrierSlot] != event.NewVolume || event.NewVolume == "" {
			return seal, fmt.Errorf("retained volume changed before sealing retention")
		}
	}
	seal.CarrierDigest = config.Digest
	for _, row := range rows {
		source, err := b.ReadVolumeConfig(ctx, row.VMID)
		if err != nil {
			return seal, err
		}
		if len(source.Mounts) != 0 || rootVolume(source.RootFS) != row.RootFS {
			return seal, fmt.Errorf("source VMID %d still has data mounts or its root volume changed", row.VMID)
		}
		seal.SourceDigests[row.VMID] = source.Digest
	}
	return seal, nil
}

// RetainDownMounts parks every declared data mount, leaving source LXCs intact.
// The recorder must persist each event before returning nil.
func RetainDownMounts(ctx context.Context, b RetentionBackend, manifest Manifest, storages []*api.Storage, rows []DownService, carrier int, record func(RetentionEvent) error) error {
	for _, row := range rows {
		if row.Status != api.VMStatusStopped {
			return fmt.Errorf("service %s must be stopped before retaining mounts", row.Service)
		}
		expected := []string{row.RootFS}
		if row.Retain != nil {
			expected = append(expected, row.Retain.Volume)
		}
		if err := verifyOwnedVolumes(ctx, b, storages, row.VMID, expected); err != nil {
			return err
		}
	}
	for _, row := range rows {
		if row.Retain != nil {
			if err := retainDownMount(ctx, b, manifest, storages, row, carrier, record); err != nil {
				return fmt.Errorf("service %s (VMID %d): %w", row.Service, row.VMID, err)
			}
		}
	}
	return nil
}

func retainDownMount(ctx context.Context, b RetentionBackend, manifest Manifest, storages []*api.Storage, row DownService, carrier int, record func(RetentionEvent) error) error {
	guests, err := b.ListGuests(ctx)
	if err != nil {
		return err
	}
	state := Action{Service: row.Service, Hostname: manifest.Name + "-" + row.Service, VMID: row.VMID, Action: api.VMStatusStopped}
	owned, reason := findOwned(manifest.Name, state, guests)
	if reason != "" || owned == nil || owned.Status != api.VMStatusStopped || !stoppedLXC(guests, carrier) {
		return fmt.Errorf("source and carrier must still be the expected stopped LXCs")
	}
	source, err := b.ReadVolumeConfig(ctx, row.VMID)
	if err != nil {
		return err
	}
	current, err := previewDownService(manifest, storages, state, source, make(map[string]bool))
	if err != nil || current.RootFS != row.RootFS || current.Retain == nil ||
		current.Retain.Volume != row.Retain.Volume || current.Retain.SourceSlot != row.Retain.SourceSlot || current.Retain.Mount != row.Retain.Mount {
		return fmt.Errorf("source mount or root disk changed after preview")
	}
	target, err := b.ReadVolumeConfig(ctx, carrier)
	if err != nil {
		return err
	}
	if _, exists := target.Mounts[row.Retain.CarrierSlot]; exists || !validRetentionCarrier(target) {
		return fmt.Errorf("carrier or destination slot changed after preview")
	}
	event := RetentionEvent{State: "transfer-pending", VMID: row.VMID, Mount: *row.Retain}
	if err := record(event); err != nil {
		return fmt.Errorf("write recovery journal before moving mount: %w", err)
	}
	tags := source.Tags + ";" + teardownParkedTag
	if err := b.SetTags(ctx, row.VMID, source.Digest, tags); err != nil {
		return fmt.Errorf("park source: %w", err)
	}
	parked, err := b.ReadVolumeConfig(ctx, row.VMID)
	if err != nil {
		return err
	}
	if !verifiedParkedSource(source, parked) || !maps.Equal(source.Mounts, parked.Mounts) {
		return fmt.Errorf("source config changed while parking")
	}
	if err := b.ParkMount(ctx, row.VMID, carrier, *row.Retain, parked.Digest, target.Digest); err != nil {
		return fmt.Errorf("move mount to carrier: %w", err)
	}
	released, err := b.ReadVolumeConfig(ctx, row.VMID)
	if err != nil {
		return err
	}
	retained, err := b.ReadVolumeConfig(ctx, carrier)
	if err != nil {
		return err
	}
	volume := retained.Mounts[row.Retain.CarrierSlot]
	storage, _, _ := strings.Cut(row.Retain.Volume, ":")
	expectedMounts := make(map[string]string, len(target.Mounts)+1)
	maps.Copy(expectedMounts, target.Mounts)
	expectedMounts[row.Retain.CarrierSlot] = volume
	if !verifiedParkedSource(source, released) || len(released.Mounts) != 0 ||
		!validRetentionCarrier(retained) || target.Hostname != retained.Hostname || target.RootFS != retained.RootFS ||
		!maps.Equal(expectedMounts, retained.Mounts) || !ownedThinVolume(volume, storage, carrier, storages) {
		return fmt.Errorf("could not verify source release and carrier mount")
	}
	if err := verifyOwnedVolumes(ctx, b, storages, row.VMID, []string{row.RootFS}); err != nil {
		return err
	}
	carrierVolumes, err := b.ListOwnedVolumes(ctx, storage, carrier)
	if err != nil {
		return err
	}
	if !slices.Contains(carrierVolumes, volume) {
		return fmt.Errorf("retained volume %q not found in carrier storage inventory", volume)
	}
	event.State, event.NewVolume = "retained", volume
	return record(event)
}

func validRetentionCarrier(config api.LXCVolumeConfig) bool {
	return config.Unprivileged && !config.Locked && !config.Protected &&
		countTags(strings.Split(config.Tags, ";"), "pvetui-") == 0
}

func stoppedLXC(guests []*api.VM, id int) bool {
	for _, guest := range guests {
		if guest != nil && guest.ID == id && guest.Type == api.VMTypeLXC && !guest.Template && guest.Status == api.VMStatusStopped {
			return true
		}
	}
	return false
}

func verifiedParkedSource(before, after api.LXCVolumeConfig) bool {
	tags := strings.Split(after.Tags, ";")
	expectedTags := append(strings.Split(before.Tags, ";"), teardownParkedTag)
	slices.Sort(tags)
	slices.Sort(expectedTags)
	return !after.Locked && !after.Protected && after.Unprivileged &&
		after.Hostname == before.Hostname && after.RootFS == before.RootFS && slices.Equal(tags, expectedTags)
}

type ownedVolumeReader interface {
	ListOwnedVolumes(ctx context.Context, storage string, id int) ([]string, error)
}

func verifyOwnedVolumes(ctx context.Context, b ownedVolumeReader, storages []*api.Storage, id int, expected []string) error {
	var found []string
	for _, storage := range storages {
		if storage == nil || !hasTag(strings.Split(storage.Content, ","), "rootdir") {
			continue
		}
		volumes, err := b.ListOwnedVolumes(ctx, storage.Name, id)
		if err != nil {
			return err
		}
		found = append(found, volumes...)
	}
	slices.Sort(found)
	slices.Sort(expected)
	if !slices.Equal(found, expected) {
		return fmt.Errorf("storage inventory for VMID %d does not match its expected root and data volumes", id)
	}
	return nil
}
