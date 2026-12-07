package stacks

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/pkg/api"
)

// DownInventory reads current guest disk configuration for the preview.
type DownInventory interface {
	ReadVolumeConfig(ctx context.Context, id int) (api.LXCVolumeConfig, error)
}

// RetainedMount records the proposed destination and original mount options.
type RetainedMount struct {
	Volume      string `json:"volume"`
	SourceSlot  string `json:"source_slot"`
	CarrierSlot string `json:"carrier_slot"`
	Mount       string `json:"original_mount"`
}

// DownService describes a source LXC that a future teardown would remove.
type DownService struct {
	Service    string         `json:"service"`
	VMID       int            `json:"vmid"`
	Status     string         `json:"status"`
	RootFS     string         `json:"delete_rootfs"`
	DataVolume string         `json:"data_volume,omitempty"`
	Retain     *RetainedMount `json:"retain,omitempty"`
}

// PreviewDown validates current ownership and proposes retention slots. It
// performs no mutations and does not authorize a later teardown.
func PreviewDown(ctx context.Context, reader DownInventory, manifest Manifest, storages []*api.Storage, guests []*api.VM, carrier int) ([]DownService, error) {
	if carrier != 0 && (carrier < 100 || carrier > 999999999) {
		return nil, fmt.Errorf("invalid retention carrier VMID")
	}
	for _, service := range manifest.Services {
		if service.VMID == 0 || service.VMID == carrier {
			return nil, fmt.Errorf("down requires explicit service VMIDs distinct from the retention carrier")
		}
	}
	var occupied map[string]bool
	if carrier != 0 {
		var err error
		occupied, err = retentionSlots(ctx, reader, guests, carrier)
		if err != nil {
			return nil, err
		}
	}
	rows := make([]DownService, 0, len(manifest.Services))
	for _, state := range Status(manifest, guests) {
		if state.Action != api.VMStatusStopped && state.Action != api.VMStatusRunning {
			return nil, fmt.Errorf("service %s cannot be previewed for teardown: %s %s", state.Service, state.Action, state.Reason)
		}
		config, err := reader.ReadVolumeConfig(ctx, state.VMID)
		if err != nil {
			return nil, err
		}
		row, err := previewDownService(manifest, storages, state, config, occupied)
		if err != nil {
			return nil, fmt.Errorf("service %s (VMID %d): %w", state.Service, state.VMID, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func retentionSlots(ctx context.Context, reader DownInventory, guests []*api.VM, carrier int) (map[string]bool, error) {
	carrierFound := false
	for _, guest := range guests {
		if guest != nil && guest.ID == carrier && guest.Type == api.VMTypeLXC && !guest.Template && guest.Status == api.VMStatusStopped {
			carrierFound = true
			break
		}
	}
	if !carrierFound {
		return nil, fmt.Errorf("retention carrier %d must be a stopped LXC on the selected node", carrier)
	}
	carrierConfig, err := reader.ReadVolumeConfig(ctx, carrier)
	if err != nil {
		return nil, err
	}
	if !validRetentionCarrier(carrierConfig) {
		return nil, fmt.Errorf("retention carrier %d must be unlocked, unprotected, unprivileged, and independent of stack management", carrier)
	}
	occupied := make(map[string]bool, len(carrierConfig.Mounts))
	for slot := range carrierConfig.Mounts {
		occupied[slot] = true
	}
	return occupied, nil
}

func previewDownService(manifest Manifest, storages []*api.Storage, state Action, config api.LXCVolumeConfig, occupied map[string]bool) (DownService, error) {
	row := DownService{Service: state.Service, VMID: state.VMID, Status: state.Action}
	owner, _ := serviceTags(manifest.Name, state.Service, state.Image)
	tags := strings.Split(config.Tags, ";")
	if !config.Unprivileged || config.Locked || config.Protected || config.Hostname != state.Hostname ||
		!hasTag(tags, owner) || countTags(tags, "pvetui-stack-") != 1 || hasTag(tags, parkedTag) || hasTag(tags, teardownParkedTag) ||
		countTags(tags, "pvetui-trial-") != 0 || countTags(tags, restoreTagPrefix) != 0 {
		return row, fmt.Errorf("source must be owned, unprivileged, unlocked, unprotected, and outside a trial")
	}
	root := rootVolume(config.RootFS)
	storage, _, _ := strings.Cut(root, ":")
	ownedVolume := ownedDownVolume
	if occupied != nil {
		ownedVolume = ownedThinVolume
	}
	if !ownedVolume(root, storage, state.VMID, storages) {
		return row, fmt.Errorf("rootfs must be an owned volume on storage supported by this teardown mode")
	}
	row.RootFS = root
	mounts := manifest.Services[state.Service].Mounts
	if len(mounts) != len(config.Mounts) || len(mounts) > 1 {
		return row, fmt.Errorf("expected at most one declared data mount and no additional or unused volumes")
	}
	if len(mounts) == 0 {
		return row, nil
	}
	slot, volume, err := findDataMount(config, state.VMID, mounts[0], func(volume string) bool {
		return ownedVolume(volume, mounts[0].Storage, state.VMID, storages)
	})
	if err != nil || volume == root {
		return row, fmt.Errorf("data mount must match the manifest and be an owned volume on storage supported by this teardown mode")
	}
	if occupied == nil {
		row.DataVolume = volume
		return row, nil
	}
	for index := range 256 {
		dest := "unused" + strconv.Itoa(index)
		if !occupied[dest] {
			occupied[dest] = true
			row.Retain = &RetainedMount{Volume: volume, SourceSlot: slot, CarrierSlot: dest, Mount: config.Mounts[slot]}
			return row, nil
		}
	}
	return row, fmt.Errorf("retention carrier has no free unused volume slots")
}

func rootVolume(configValue string) string {
	root, _, _ := strings.Cut(configValue, ",")
	return strings.TrimPrefix(root, "volume=")
}

func ownedDownVolume(volume, storage string, id int, storages []*api.Storage) bool {
	if ownedThinVolume(volume, storage, id, storages) {
		return true
	}
	index, ok := strings.CutPrefix(volume, fmt.Sprintf("%s:%d/vm-%d-disk-", storage, id, id))
	index, raw := strings.CutSuffix(index, ".raw")
	n, err := strconv.Atoi(index)
	if !ok || !raw || err != nil || n < 0 || index != strconv.Itoa(n) {
		return false
	}
	for _, item := range storages {
		if item != nil && item.Name == storage && item.Plugintype == "nfs" && hasTag(strings.Split(item.Content, ","), "rootdir") {
			return true
		}
	}
	return false
}
func ownedThinVolume(volume, storage string, id int, storages []*api.Storage) bool {
	name, ok := strings.CutPrefix(volume, fmt.Sprintf("%s:vm-%d-disk-", storage, id))
	index, err := strconv.Atoi(name)
	if !ok || err != nil || index < 0 || name != strconv.Itoa(index) {
		return false
	}
	for _, item := range storages {
		if item != nil && item.Name == storage && item.Plugintype == "lvmthin" && hasTag(strings.Split(item.Content, ","), "rootdir") {
			return true
		}
	}
	return false
}
