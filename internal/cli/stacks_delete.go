package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/plugins/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
)

type retentionHeader struct {
	Version  int                  `json:"version"`
	State    string               `json:"state"`
	Profile  string               `json:"profile"`
	Node     string               `json:"node"`
	Stack    string               `json:"stack"`
	Carrier  int                  `json:"retention_vmid"`
	Services []stacks.DownService `json:"services"`
}

type retentionRecord struct {
	stacks.RetentionEvent
	Seal *stacks.RetentionSeal `json:"seal"`
}

func readRetentionCompletion(r io.Reader) (retentionHeader, []stacks.RetentionEvent, stacks.RetentionSeal, error) {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	var header retentionHeader
	var seal stacks.RetentionSeal
	if err := decoder.Decode(&header); err != nil || header.Version != 2 || header.State != "planned" {
		return header, nil, seal, fmt.Errorf("expected a version 2 retention journal")
	}
	var events []stacks.RetentionEvent
	var pending *stacks.RetentionEvent
	for {
		var entry retentionRecord
		if err := decoder.Decode(&entry); err != nil {
			return header, nil, seal, fmt.Errorf("retention journal is incomplete or invalid")
		}
		switch entry.State {
		case "transfer-pending":
			if pending != nil || entry.NewVolume != "" || entry.Seal != nil {
				return header, nil, seal, fmt.Errorf("ambiguous pending journal transfer")
			}
			pending = &entry.RetentionEvent
		case "retained":
			if pending == nil || pending.VMID != entry.VMID || pending.Mount != entry.Mount || entry.NewVolume == "" || entry.Seal != nil {
				return header, nil, seal, fmt.Errorf("retained result has no matching pending transfer")
			}
			pending = nil
			events = append(events, entry.RetentionEvent)
		case "complete":
			var extra any
			if pending != nil || entry.Seal == nil || !errors.Is(decoder.Decode(&extra), io.EOF) {
				return header, nil, seal, fmt.Errorf("journal does not end with a complete retention seal")
			}
			return header, events, *entry.Seal, nil
		default:
			return header, nil, seal, fmt.Errorf("unexpected retention journal state")
		}
	}
}

func openRetentionJournal(path string) (retentionHeader, []stacks.RetentionEvent, stacks.RetentionSeal, error) {
	// #nosec G304 -- the operator explicitly selects the journal.
	file, err := os.Open(path)
	if err != nil {
		return retentionHeader{}, nil, stacks.RetentionSeal{}, fmt.Errorf("open retention journal: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8*1024*1024 {
		return retentionHeader{}, nil, stacks.RetentionSeal{}, fmt.Errorf("retention journal must be a regular file no larger than 8 MiB")
	}
	return readRetentionCompletion(io.LimitReader(file, 8*1024*1024+1))
}

func runStackDeletion(cmd *cobra.Command, backend stackBackend, manifest stacks.Manifest, profile string, storages []*api.Storage, carrier int, path string) error {
	header, events, seal, err := openRetentionJournal(path)
	if err != nil {
		return printError(err)
	}
	if header.Profile != profile || header.Node != manifest.Node || header.Stack != manifest.Name || header.Carrier != carrier {
		return printError(fmt.Errorf("journal profile, node, stack, or carrier does not match the requested target"))
	}
	deleted, err := stacks.DeleteRetainedSources(cmd.Context(), backend, manifest, storages, header.Services, carrier, events, seal)
	if err != nil {
		return printError(fmt.Errorf("teardown halted (confirmed deleted VMIDs: %v): %w; inspect current state before any retry", deleted, err))
	}
	if getOutputFormat(cmd) == outputTable {
		rows := make([][]string, 0, len(deleted))
		for _, id := range deleted {
			rows = append(rows, []string{strconv.Itoa(id), strconv.Itoa(carrier)})
		}
		printTable([]string{"DELETED VMID", "RETENTION CARRIER"}, rows)
		return nil
	}
	return printJSON(map[string]any{"deleted_vmids": deleted, "retention_vmid": carrier, "journal": path})
}

func (b stackBackend) CheckNoSnapshots(ctx context.Context, id int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	snapshots, err := b.client.GetSnapshots(&api.VM{Node: b.node, ID: id, Type: api.VMTypeLXC})
	if err != nil {
		return err
	}
	for _, snapshot := range snapshots {
		if snapshot.Name != "current" {
			return fmt.Errorf("VMID %d has snapshots or unknown snapshot metadata", id)
		}
	}
	return nil
}

func (b stackBackend) DeleteStoppedLXC(ctx context.Context, id int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	upid, err := b.client.DeleteVM(&api.VM{Node: b.node, ID: id, Type: api.VMTypeLXC})
	if err != nil {
		return err
	}
	_, err = waitForTask(ctx, b.client, b.node, upid, "delete emptied stack LXC")
	return err
}
