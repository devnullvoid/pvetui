package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func runStackRetention(cmd *cobra.Command, backend stackBackend, manifest stacks.Manifest, profile string, storages []*api.Storage, carrier int, services []stacks.DownService, path string, guests []*api.VM, report bool) error {
	// #nosec G304 -- an explicit destination, created exclusively with private permissions.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return printError(fmt.Errorf("create new retention journal: %w", err))
	}
	defer func() { _ = file.Close() }()
	encoder := json.NewEncoder(file)
	persist := func(value any) error {
		if err := encoder.Encode(value); err != nil {
			return err
		}
		return file.Sync()
	}
	header := map[string]any{
		"version": 2, "state": "planned", "profile": profile, "node": manifest.Node,
		"stack": manifest.Name, "retention_vmid": carrier, "services": services,
	}
	if err := persist(header); err != nil {
		return printError(fmt.Errorf("persist retention plan: %w", err))
	}
	if !report {
		services, err = stacks.StopForDown(cmd.Context(), backend, manifest, storages, guests, services, carrier, false)
		if err != nil {
			return printError(fmt.Errorf("journal %q was not completed: %w", path, err))
		}
	}
	events := make([]stacks.RetentionEvent, 0)
	record := func(event stacks.RetentionEvent) error {
		if err := persist(event); err != nil {
			return err
		}
		if event.State == "retained" {
			events = append(events, event)
		}
		return nil
	}
	if err := stacks.RetainDownMounts(cmd.Context(), backend, manifest, storages, services, carrier, record); err != nil {
		return printError(fmt.Errorf("retention halted: %w; inspect journal %q and actual volume ownership before recovery", err, path))
	}
	seal, err := stacks.SealRetention(cmd.Context(), backend, services, carrier, events)
	if err != nil {
		return printError(fmt.Errorf("seal retention in %q: %w", path, err))
	}
	if err := persist(map[string]any{"state": "complete", "seal": seal}); err != nil {
		return printError(fmt.Errorf("persist retention completion in %q: %w", path, err))
	}
	if !report {
		return nil
	}
	if getOutputFormat(cmd) == outputTable {
		rows := make([][]string, 0, len(events))
		for _, event := range events {
			rows = append(rows, []string{event.Mount.Volume, event.NewVolume, fmt.Sprintf("%d/%s", carrier, event.Mount.CarrierSlot)})
		}
		printTable([]string{"ORIGINAL VOLUME", "RETAINED VOLUME", "CARRIER SLOT"}, rows)
		fmt.Fprintf(os.Stderr, "Retention journal: %s. No guests deleted.\n", path)
		return nil
	}
	return printJSON(map[string]any{"journal": path, "retention_vmid": carrier, "retained": events, "deleted": false})
}

func (b stackBackend) ListOwnedVolumes(ctx context.Context, storage string, id int) ([]string, error) {
	return b.client.ListLXCOwnedVolumes(ctx, b.node, storage, id)
}

func (b stackBackend) ParkMount(ctx context.Context, source, carrier int, mount stacks.RetainedMount, sourceDigest, carrierDigest string) error {
	upid, err := b.client.ParkLXCDataMountTask(ctx, b.node, source, carrier, mount.SourceSlot, mount.CarrierSlot, sourceDigest, carrierDigest)
	if err != nil {
		return err
	}
	_, err = waitForTask(ctx, b.client, b.node, upid, "retain stack data mount")
	return err
}
