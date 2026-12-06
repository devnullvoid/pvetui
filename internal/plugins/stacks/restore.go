package stacks

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/pkg/api"
)

const restoreTagPrefix = "pvetui-restore-"

// RestoreBackend provides the guarded operations needed for a retained mount restore.
type RestoreBackend interface {
	DownInventory
	ListGuests(ctx context.Context) ([]*api.VM, error)
	ListOwnedVolumes(ctx context.Context, storage string, id int) ([]string, error)
	SetTags(ctx context.Context, id int, digest, tags string) error
	CheckID(id int) error
	EnsureImage(ctx context.Context, storage, image, filename string) (string, error)
	Create(ctx context.Context, options api.LXCCreateOptions) error
	Configure(ctx context.Context, id int, options api.LXCRuntimeOptions) error
	TransferUnused(ctx context.Context, source, target int, slot, sourceDigest, targetDigest string) error
	AttachMount(ctx context.Context, id int, digest, slot, value string) error
}

// RestoreResult reports the original mount and its destination.
type RestoreResult struct {
	Service     string        `json:"service"`
	Carrier     int           `json:"retention_vmid"`
	Destination int           `json:"destination_vmid"`
	Mount       RetainedMount `json:"mount"`
	Volume      string        `json:"volume"`
	State       string        `json:"state"`
}

// RestoreRetained previews or restores one retained mount. The destination is
// kept stopped, and a tagged incomplete destination can be resumed.
func RestoreRetained(ctx context.Context, b RestoreBackend, m Manifest, storages []*api.Storage, rows []DownService, events []RetentionEvent, seal RetentionSeal, name string, carrier, destination int, apply bool) (RestoreResult, error) {
	out := RestoreResult{Service: name, Carrier: carrier, Destination: destination, State: "restore-planned"}
	service, ok := m.Services[name]
	if !ok || service.VMID < 100 || carrier < 100 || destination < 100 || destination > 999999999 ||
		destination == carrier || destination == service.VMID || len(service.Mounts) != 1 {
		return out, fmt.Errorf("restore requires a declared stateful service and a distinct fresh destination VMID")
	}
	for _, other := range m.Services {
		if other.VMID == destination {
			return out, fmt.Errorf("destination VMID is reserved by the manifest")
		}
	}
	mount := service.Mounts[0]
	event, err := restoreJournalMount(rows, events, seal, name, service.VMID, carrier, mount, storages)
	if err != nil {
		return out, err
	}
	options, err := mountOptions(event.Mount.Mount, event.Mount.Volume)
	if err != nil {
		return out, err
	}
	out.Mount, out.Volume = event.Mount, event.NewVolume
	if !supports(storages, service.sourceStorage(m.ImageStorage), "vztmpl") ||
		!ownedThinVolume(fmt.Sprintf("%s:vm-%d-disk-0", m.RootStorage, destination), m.RootStorage, destination, storages) {
		return out, fmt.Errorf("restore requires template storage and an active LVM-thin rootfs storage")
	}
	if err := b.CheckID(service.VMID); err != nil {
		return out, fmt.Errorf("original VMID %d must have been removed: %w", service.VMID, err)
	}
	hostname := m.Name + "-" + name
	owner, image := serviceTags(m.Name, name, service.source())
	stage := tag(restoreTagPrefix, fmt.Sprintf("%s\x00%s\x00%d\x00%d\x00%d\x00%s", m.Name, name, service.VMID, carrier, destination, event.NewVolume))
	guests, err := b.ListGuests(ctx)
	if err != nil {
		return out, err
	}
	if !stoppedLXC(guests, carrier) {
		return out, fmt.Errorf("carrier must be a stopped LXC on the selected node")
	}
	guest, reason := findOwned(m.Name, Action{Service: name, Hostname: hostname, VMID: destination}, guests)
	if reason != "" {
		return out, fmt.Errorf("restore destination is blocked: %s", reason)
	}
	if guest != nil && (guest.Status != api.VMStatusStopped || !hasTag(strings.Split(guest.Tags, ";"), stage)) {
		return out, fmt.Errorf("existing destination is not the stopped restore for this journal")
	}
	carrierConfig, err := b.ReadVolumeConfig(ctx, carrier)
	if err != nil {
		return out, err
	}
	if !validRetentionCarrier(carrierConfig) {
		return out, fmt.Errorf("retention carrier is not eligible")
	}
	parked, exists := carrierConfig.Mounts[event.Mount.CarrierSlot]
	if exists && parked != event.NewVolume {
		return out, fmt.Errorf("carrier slot no longer contains the journaled volume")
	}
	if exists {
		if err := verifyRetainedInventory(ctx, b, carrier, carrierConfig, []RetentionEvent{event}); err != nil {
			return out, err
		}
	}
	if guest == nil {
		if !exists {
			return out, fmt.Errorf("retained volume is missing and there is no staged destination")
		}
		if err := b.CheckID(destination); err != nil {
			return out, fmt.Errorf("destination VMID is not confirmed free: %w", err)
		}
		if !apply {
			return out, nil
		}
		archive, err := b.EnsureImage(ctx, service.sourceStorage(m.ImageStorage), service.source(), image)
		if err != nil {
			return out, err
		}
		err = b.Create(ctx, api.LXCCreateOptions{VMID: destination, Hostname: hostname, OSTemplate: archive,
			RootFSStorage: m.RootStorage, RootFSSizeGB: positiveOr(service.RootSizeGB, 8), Cores: positiveOr(service.Cores, 1),
			MemoryMB: positiveOr(service.MemoryMB, 512), Bridge: service.Bridge, Network: service.Network, Unprivileged: true, Tags: []string{owner, image, stage}})
		if err != nil {
			return out, fmt.Errorf("create stopped restore destination: %w", err)
		}
	}
	_, volume, _, err := restoreDestination(ctx, b, destination, hostname, owner, image, stage, m.RootStorage, mount.Storage, event.Mount.SourceSlot, options, storages)
	if err != nil {
		return out, err
	}
	if exists == (volume != "") {
		return out, fmt.Errorf("retained volume ownership is ambiguous; inspect carrier and destination")
	}
	if !apply {
		return out, nil
	}
	if err := b.Configure(ctx, destination, api.LXCRuntimeOptions{Environment: service.Environment, Entrypoint: service.Entrypoint}); err != nil {
		return out, err
	}
	cfg, volume, attached, err := restoreDestination(ctx, b, destination, hostname, owner, image, stage, m.RootStorage, mount.Storage, event.Mount.SourceSlot, options, storages)
	if err != nil {
		return out, err
	}
	if exists == (volume != "") {
		return out, fmt.Errorf("volume ownership changed during restore")
	}
	fresh, err := b.ListGuests(ctx)
	if err != nil {
		return out, err
	}
	if !stoppedLXC(fresh, carrier) || !stoppedLXC(fresh, destination) {
		return out, fmt.Errorf("carrier and destination must remain stopped during restore")
	}
	if exists {
		if err := b.TransferUnused(ctx, carrier, destination, event.Mount.CarrierSlot, carrierConfig.Digest, cfg.Digest); err != nil {
			return out, fmt.Errorf("transfer retained mount: %w", err)
		}
		cfg, volume, attached, err = restoreDestination(ctx, b, destination, hostname, owner, image, stage, m.RootStorage, mount.Storage, event.Mount.SourceSlot, options, storages)
		if err != nil || volume == "" || attached {
			return out, fmt.Errorf("could not verify transferred unused volume")
		}
	}
	if err := verifyCarrierReleased(ctx, b, carrier, mount.Storage, event); err != nil {
		return out, err
	}
	if !attached {
		if err := b.AttachMount(ctx, destination, cfg.Digest, event.Mount.SourceSlot, volume+","+options); err != nil {
			return out, fmt.Errorf("attach restored volume: %w", err)
		}
	}
	cfg, actual, attached, err := restoreDestination(ctx, b, destination, hostname, owner, image, stage, m.RootStorage, mount.Storage, event.Mount.SourceSlot, options, storages)
	if err != nil || !attached || actual != volume {
		return out, fmt.Errorf("could not verify attached mount and original options")
	}
	if err := b.SetTags(ctx, destination, cfg.Digest, owner+";"+image); err != nil {
		return out, fmt.Errorf("clear restore marker: %w", err)
	}
	out.Volume, out.State = volume, "restored-stopped"
	return out, nil
}

func restoreJournalMount(rows []DownService, events []RetentionEvent, seal RetentionSeal, name string, source, carrier int, mount api.LXCMount, storages []*api.Storage) (RetentionEvent, error) {
	var expected *RetainedMount
	for _, row := range rows {
		if row.Service == name {
			if expected != nil || row.VMID != source || row.Retain == nil {
				return RetentionEvent{}, fmt.Errorf("journal source does not match the selected service")
			}
			expected = row.Retain
		}
	}
	var found RetentionEvent
	for _, event := range events {
		if event.VMID != source {
			continue
		}
		if found.NewVolume != "" || expected == nil || event.Mount != *expected || event.State != "retained" ||
			!restoreSlot(event.Mount.SourceSlot, "mp") || !restoreSlot(event.Mount.CarrierSlot, "unused") ||
			!ownedThinVolume(event.Mount.Volume, mount.Storage, source, storages) || !ownedThinVolume(event.NewVolume, mount.Storage, carrier, storages) ||
			!hasTag(strings.Split(event.Mount.Mount, ","), "mp="+mount.Target) {
			return RetentionEvent{}, fmt.Errorf("journal does not identify one matching retained mount")
		}
		found = event
	}
	if found.NewVolume == "" || seal.CarrierDigest == "" || seal.SourceDigests[source] == "" {
		return RetentionEvent{}, fmt.Errorf("missing completed retention record for service %s", name)
	}
	return found, nil
}

func restoreDestination(ctx context.Context, b RestoreBackend, id int, hostname, owner, image, stage, rootStorage, storage, slot, options string, storages []*api.Storage) (api.LXCVolumeConfig, string, bool, error) {
	cfg, err := b.ReadVolumeConfig(ctx, id)
	if err != nil {
		return cfg, "", false, err
	}
	want := []string{owner, image, stage}
	tags := strings.Split(cfg.Tags, ";")
	slices.Sort(want)
	slices.Sort(tags)
	root := rootVolume(cfg.RootFS)
	if cfg.Hostname != hostname || !cfg.Unprivileged || cfg.Locked || cfg.Protected || !slices.Equal(tags, want) ||
		len(cfg.Mounts) > 1 || !ownedThinVolume(root, rootStorage, id, storages) {
		return cfg, "", false, fmt.Errorf("destination does not match the staged restore")
	}
	volume, attached := "", false
	for key, value := range cfg.Mounts {
		volume = rootVolume(value)
		actual, err := mountOptions(value, volume)
		attached = key == slot
		if volume == root || !ownedThinVolume(volume, storage, id, storages) ||
			(attached && (err != nil || actual != options)) || (!attached && (key != "unused0" || value != volume)) {
			return cfg, "", false, fmt.Errorf("destination mount does not match the staged restore")
		}
	}
	volumes := []string{root}
	if volume != "" {
		volumes = append(volumes, volume)
	}
	return cfg, volume, attached, verifyOwnedVolumes(ctx, b, storages, id, volumes)
}

func verifyCarrierReleased(ctx context.Context, b RestoreBackend, carrier int, storage string, event RetentionEvent) error {
	config, err := b.ReadVolumeConfig(ctx, carrier)
	if err != nil {
		return err
	}
	volumes, err := b.ListOwnedVolumes(ctx, storage, carrier)
	if err != nil {
		return err
	}
	if config.Mounts[event.Mount.CarrierSlot] != "" || hasTag(volumes, event.NewVolume) {
		return fmt.Errorf("carrier has not released the original volume")
	}
	return nil
}

func restoreSlot(slot, prefix string) bool {
	value, ok := strings.CutPrefix(slot, prefix)
	i, err := strconv.Atoi(value)
	return ok && err == nil && i >= 0 && i < 256 && value == strconv.Itoa(i)
}

func mountOptions(raw, volume string) (string, error) {
	device, options, ok := strings.Cut(raw, ",")
	if !ok || strings.TrimPrefix(device, "volume=") != volume || options == "" {
		return "", fmt.Errorf("invalid stored mount options")
	}
	parts := strings.Split(options, ",")
	slices.Sort(parts)
	return strings.Join(parts, ","), nil
}
