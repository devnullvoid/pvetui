package cli

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/plugins/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func newStacksRestoreCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "restore <file> <service>", Short: "Preview or restore a journaled data mount to a fresh LXC",
		Args: cobra.ExactArgs(2), RunE: runStacks,
	}
	cmd.Flags().Int("destination-vmid", 0, "VMID for the stopped restore destination")
	cmd.Flags().String("journal", "", "Completed version 2 retention journal")
	cmd.Flags().Bool("yes", false, "Confirm creating a stopped guest and reassigning retained data")
	_ = cmd.MarkFlagRequired("journal")
	_ = cmd.MarkFlagRequired("destination-vmid")
	return cmd
}

func runStackRestore(cmd *cobra.Command, backend stackBackend, manifest stacks.Manifest, profile string, storages []*api.Storage, name string) error {
	path, _ := cmd.Flags().GetString("journal")
	destination, _ := cmd.Flags().GetInt("destination-vmid")
	apply, _ := cmd.Flags().GetBool("yes")
	header, events, seal, err := openRetentionJournal(path)
	if err != nil {
		return printError(err)
	}
	if header.Profile != profile || header.Node != manifest.Node || header.Stack != manifest.Name {
		return printError(fmt.Errorf("journal profile, node, or stack does not match the requested target"))
	}
	out, err := stacks.RestoreRetained(cmd.Context(), backend, manifest, storages, header.Services, events, seal, name, header.Carrier, destination, apply)
	if err != nil {
		return printError(fmt.Errorf("restore to VMID %d: %w; inspect carrier %d and destination before retrying", destination, err, header.Carrier))
	}
	if getOutputFormat(cmd) == outputTable {
		printTable([]string{"SERVICE", "CARRIER", "DESTINATION", "ORIGINAL MOUNT", "VOLUME", "STATE"}, [][]string{{
			out.Service, strconv.Itoa(out.Carrier), strconv.Itoa(out.Destination), out.Mount.Mount, out.Volume, out.State,
		}})
		return nil
	}
	return printJSON(out)
}

func (b stackBackend) TransferUnused(ctx context.Context, source, target int, slot, sourceDigest, targetDigest string) error {
	upid, err := b.client.TransferLXCUnusedVolumeTask(ctx, b.node, source, target, slot, "unused0", sourceDigest, targetDigest)
	if err != nil {
		return err
	}
	_, err = waitForTask(ctx, b.client, b.node, upid, "transfer retained LXC volume")
	return err
}

func (b stackBackend) AttachMount(ctx context.Context, id int, digest, slot, value string) error {
	return b.client.AttachLXCDataMount(ctx, b.node, id, digest, slot, value)
}
