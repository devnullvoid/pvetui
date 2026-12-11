package stacks

import (
	"context"
	"fmt"

	"github.com/devnullvoid/pvetui/pkg/api"
)

// DownBackend supplies the shutdown and disk checks needed for direct teardown.
type DownBackend interface {
	TeardownBackend
	StopBackend
}

// StopForDown checks all expected volumes and snapshots before shutdown, then
// verifies the stopped guests still match the plan before allowing disk work.
func StopForDown(ctx context.Context, b DownBackend, m Manifest, storages []*api.Storage, guests []*api.VM, rows []DownService, carrier int, deleteVolumes bool) ([]DownService, error) {
	if len(rows) != len(m.Services) {
		return nil, fmt.Errorf("teardown plan does not cover the entire manifest")
	}
	for _, row := range rows {
		if row.DataVolume != "" && !deleteVolumes {
			return nil, fmt.Errorf("service %s has a managed data volume; supply --retain-on and --journal or explicitly use --delete-volumes", row.Service)
		}
		if err := checkDownDisks(ctx, b, storages, row); err != nil {
			return nil, fmt.Errorf("teardown preflight for VMID %d: %w", row.VMID, err)
		}
	}
	states, err := Stop(ctx, b, m, guests)
	if err != nil {
		var stopped []int
		for _, state := range states {
			if state.Action == api.VMStatusStopped {
				stopped = append(stopped, state.VMID)
			}
		}
		return nil, fmt.Errorf("teardown shutdown halted (confirmed stopped VMIDs: %v); no disks changed: %w", stopped, err)
	}
	fresh, err := b.ListGuests(ctx)
	if err != nil {
		return nil, err
	}
	current, err := PreviewDown(ctx, b, m, storages, fresh, carrier)
	if err != nil {
		return nil, err
	}
	for i, row := range current {
		if row.Status != api.VMStatusStopped || !sameDownDisks(rows[i], row) {
			return nil, fmt.Errorf("VMID %d changed during shutdown; no disks changed", row.VMID)
		}
		if err := checkDownDisks(ctx, b, storages, row); err != nil {
			return nil, fmt.Errorf("recheck stopped VMID %d: %w", row.VMID, err)
		}
	}
	return current, nil
}

// DeleteDownSources removes each stopped source and its verified disks. The
// caller must pass the stopped plan returned by StopForDown.
func DeleteDownSources(ctx context.Context, b TeardownBackend, m Manifest, storages []*api.Storage, rows []DownService) ([]int, error) {
	deleted := make([]int, 0, len(rows))
	for _, row := range rows {
		guests, err := b.ListGuests(ctx)
		if err != nil {
			return deleted, err
		}
		state := inspectService(m.Name, Action{Service: row.Service, VMID: row.VMID, Hostname: m.Name + "-" + row.Service}, guests)
		if state.Action != api.VMStatusStopped {
			return deleted, fmt.Errorf("VMID %d is no longer an owned, stopped source", row.VMID)
		}
		cfg, err := b.ReadVolumeConfig(ctx, row.VMID)
		if err != nil {
			return deleted, err
		}
		current, err := previewDownService(m, storages, state, cfg, nil)
		if err != nil || !sameDownDisks(row, current) {
			return deleted, fmt.Errorf("VMID %d no longer matches the deletion plan", row.VMID)
		}
		if err := checkDownDisks(ctx, b, storages, current); err != nil {
			return deleted, fmt.Errorf("verify VMID %d: %w", row.VMID, err)
		}
		if err := b.DeleteStoppedLXC(ctx, row.VMID); err != nil {
			return deleted, fmt.Errorf("delete VMID %d: %w", row.VMID, err)
		}
		deleted = append(deleted, row.VMID)
	}
	return deleted, nil
}

func sameDownDisks(a, b DownService) bool {
	if a.Service != b.Service || a.VMID != b.VMID || a.RootFS != b.RootFS || a.DataVolume != b.DataVolume {
		return false
	}
	if a.Retain != nil && b.Retain != nil {
		return *a.Retain == *b.Retain
	}
	return a.Retain == nil && b.Retain == nil
}

func checkDownDisks(ctx context.Context, b TeardownBackend, storages []*api.Storage, row DownService) error {
	expected := []string{row.RootFS}
	if row.Retain != nil {
		expected = append(expected, row.Retain.Volume)
	} else if row.DataVolume != "" {
		expected = append(expected, row.DataVolume)
	}
	if err := verifyOwnedVolumes(ctx, b, storages, row.VMID, expected); err != nil {
		return err
	}
	return b.CheckNoSnapshots(ctx, row.VMID)
}
