package cli

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/plugins/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func newStacksCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "stacks", Short: "Plan and deploy OCI LXC stacks"}
	plan := &cobra.Command{
		Use:   "plan <file>",
		Short: "Preview stack changes without modifying Proxmox",
		Args:  cobra.ExactArgs(1),
		RunE:  runStacks,
	}
	up := &cobra.Command{
		Use:   "up <file>",
		Short: "Create or start stack services without replacing guests",
		Args:  cobra.ExactArgs(1),
		RunE:  runStacks,
	}
	up.Flags().Bool("yes", false, "Confirm image pulls and guest creation or startup")
	cmd.AddCommand(plan, up)
	return cmd
}

func runStacks(cmd *cobra.Command, args []string) error {
	apply := cmd.Name() == "up"
	if apply {
		confirmed, _ := cmd.Flags().GetBool("yes")
		if !confirmed {
			return printError(fmt.Errorf("stacks up requires --yes; use stacks plan to preview changes"))
		}
	}
	profile, _ := cmd.Flags().GetString("profile")
	if profile == "" {
		return printError(fmt.Errorf("stacks %s requires an explicit --profile", cmd.Name()))
	}
	// #nosec G304 -- the stack file is an explicit CLI argument.
	file, err := os.Open(args[0])
	if err != nil {
		return printError(fmt.Errorf("open stack file: %w", err))
	}
	defer func() { _ = file.Close() }()
	manifest, err := stacks.ReadManifest(file)
	if err != nil {
		return printError(err)
	}
	session, err := initCLISession(cmd)
	if err != nil || session == nil {
		if err != nil {
			return printError(err)
		}
		return nil
	}
	if session.group != nil {
		return printError(fmt.Errorf("stacks requires a single connection profile, not an aggregate group"))
	}
	client := session.single
	nodes, err := client.ListBasicNodes()
	if err != nil {
		return printError(err)
	}
	online := false
	for _, node := range nodes {
		if node != nil && node.Name == manifest.Node && node.Online {
			online = true
			break
		}
	}
	if !online {
		return printError(fmt.Errorf("node %q is not online or visible in profile %q", manifest.Node, profile))
	}
	storages, err := client.GetNodeStorages(manifest.Node)
	if err != nil {
		return printError(err)
	}
	guests, err := client.ListNodeGuestsContext(cmd.Context(), manifest.Node)
	if err != nil {
		return printError(err)
	}
	actions, err := stacks.BuildPlan(manifest, storages, guests)
	if err != nil {
		return printError(err)
	}
	if apply {
		results, applyErr := stacks.Up(cmd.Context(), stackBackend{client: client, node: manifest.Node}, manifest, actions)
		if applyErr != nil {
			return printError(applyErr)
		}
		actions = results
	}
	return printStackActions(cmd, manifest, profile, actions)
}

func printStackActions(cmd *cobra.Command, manifest stacks.Manifest, profile string, actions []stacks.Action) error {
	if getOutputFormat(cmd) == outputTable {
		rows := make([][]string, 0, len(actions))
		for _, action := range actions {
			id := "-"
			if action.VMID != 0 {
				id = strconv.Itoa(action.VMID)
			}
			rows = append(rows, []string{action.Service, action.Hostname, action.Image, id, action.Action, action.Reason})
		}
		printTable([]string{"SERVICE", "HOSTNAME", "IMAGE", "VMID", "ACTION", "REASON"}, rows)
		return nil
	}
	return printJSON(struct {
		Stack   string          `json:"stack"`
		Profile string          `json:"profile"`
		Node    string          `json:"node"`
		Actions []stacks.Action `json:"actions"`
	}{manifest.Name, profile, manifest.Node, actions})
}

type stackBackend struct {
	client *api.Client
	node   string
}

func (b stackBackend) CheckID(id int) error {
	available, err := b.client.GetNextID(id)
	if err != nil {
		return err
	}
	if available != id {
		return fmt.Errorf("expected VMID %d, got %d", id, available)
	}
	return nil
}

func (b stackBackend) EnsureImage(ctx context.Context, storage, image, filename string) (string, error) {
	volID := storage + ":vztmpl/" + filename + ".tar"
	exists := func() (bool, error) {
		items, err := b.client.GetStorageContent(b.node, storage, "vztmpl")
		if err != nil {
			return false, err
		}
		for _, item := range items {
			if item.VolID == volID {
				return true, nil
			}
		}
		return false, nil
	}
	found, err := exists()
	if err != nil || found {
		return volID, err
	}
	upid, err := b.client.PullStorageOCIImage(b.node, storage, api.StorageOCIPullOptions{Reference: image, Filename: filename})
	if err != nil {
		return "", err
	}
	if _, err = waitForTask(ctx, b.client, b.node, upid, "pull stack image"); err != nil {
		return "", err
	}
	found, err = exists()
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("pull completed but the expected image archive %q was not listed", volID)
	}
	return volID, nil
}

func (b stackBackend) Create(ctx context.Context, options api.LXCCreateOptions) error {
	upid, err := b.client.CreateLXC(b.node, options)
	if err != nil {
		return err
	}
	_, err = waitForTask(ctx, b.client, b.node, upid, "create stack LXC")
	return err
}

func (b stackBackend) Configure(ctx context.Context, id int, options api.LXCRuntimeOptions) error {
	return b.client.ConfigureLXCRuntime(ctx, b.node, id, options)
}

func (b stackBackend) Start(ctx context.Context, id int) error {
	upid, err := b.client.StartVM(&api.VM{Node: b.node, ID: id, Type: api.VMTypeLXC})
	if err != nil {
		return err
	}
	_, err = waitForTask(ctx, b.client, b.node, upid, "start stack LXC")
	return err
}
