package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func runStackRetention(cmd *cobra.Command, backend stackBackend, manifest stacks.Manifest, profile string, storages []*api.Storage, carrier int, services []stacks.DownService, path string, guests []*api.VM, retainOnly bool) error {
	file, err := createRetentionJournal(path, manifest.Name)
	if err != nil {
		return printError(fmt.Errorf("create new retention journal: %w", err))
	}
	path = file.Name()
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
		return printError(fmt.Errorf("persist retention plan in %q: %w", path, err))
	}
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Retention journal: %s\n", path)
	if !retainOnly {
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
	if err := file.Close(); err != nil {
		return printError(fmt.Errorf("close retention journal %q: %w", path, err))
	}
	if !retainOnly {
		return runStackDeletion(cmd, backend, manifest, profile, storages, carrier, path)
	}
	if getOutputFormat(cmd) == outputTable {
		rows := make([][]string, 0, len(events))
		for _, event := range events {
			rows = append(rows, []string{event.Mount.Volume, event.NewVolume, fmt.Sprintf("%d/%s", carrier, event.Mount.CarrierSlot)})
		}
		printTable([]string{"ORIGINAL VOLUME", "RETAINED VOLUME", "CARRIER SLOT"}, rows)
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "No guests deleted.")
		return nil
	}
	return printJSON(map[string]any{"journal": path, "retention_vmid": carrier, "retained": events, "deleted": false})
}

func createRetentionJournal(path, stack string) (*os.File, error) {
	if path != "" {
		// #nosec G304 -- an explicit destination, created exclusively with private permissions.
		return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve state directory: %w", err)
		}
		state = filepath.Join(home, ".local", "state")
	}
	dir := filepath.Join(state, "pvetui", "retention")
	// #nosec G703 -- the local operator chooses the state directory.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create retention directory: %w", err)
	}
	return os.CreateTemp(dir, stack+"-*.jsonl")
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
