package cli

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func newStacksCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "stacks", Short: "Manage LXC stacks"}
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
	status := &cobra.Command{
		Use:   "status <file>",
		Short: "Show observed states of stack services",
		Args:  cobra.ExactArgs(1),
		RunE:  runStacks,
	}
	stop := &cobra.Command{
		Use:   "stop <file>",
		Short: "Gracefully shut down owned stack services without deleting them",
		Args:  cobra.ExactArgs(1),
		RunE:  runStacks,
	}
	stop.Flags().Bool("yes", false, "Confirm graceful shutdown of stack services")
	replace := &cobra.Command{
		Use:   "replace <file> <service>",
		Short: "Preview or stage a same-node replacement without deleting the source",
		Args:  cobra.ExactArgs(2),
		RunE:  runStacks,
	}
	replace.Flags().Int("candidate-vmid", 0, "Unused cluster-wide VMID for the replacement candidate")
	replace.Flags().Bool("yes", false, "Confirm creation and transfer of the source data mount")
	_ = replace.MarkFlagRequired("candidate-vmid")
	rollback := &cobra.Command{
		Use:   "rollback <file> <service>",
		Short: "Preview or return a trial data mount to its original LXC",
		Args:  cobra.ExactArgs(2),
		RunE:  runStacks,
	}
	rollback.Flags().Int("candidate-vmid", 0, "Exact VMID of the replacement candidate")
	rollback.Flags().Bool("yes", false, "Confirm candidate shutdown and return of the data mount")
	_ = rollback.MarkFlagRequired("candidate-vmid")
	promote := &cobra.Command{
		Use:   "promote <file> <service>",
		Short: "Preview or assign stack identity to a stopped replacement candidate",
		Args:  cobra.ExactArgs(2),
		RunE:  runStacks,
	}
	promote.Flags().Int("candidate-vmid", 0, "Exact VMID of the verified replacement candidate")
	promote.Flags().Bool("yes", false, "Confirm retirement of the original and assignment of stack identity")
	_ = promote.MarkFlagRequired("candidate-vmid")
	down := &cobra.Command{
		Use:   "down <file>",
		Short: "Preview or gracefully shut down and remove a stack",
		Args:  cobra.ExactArgs(1),
		RunE:  runStacks,
	}
	down.Flags().Int("retain-on", 0, "VMID of the stopped retention LXC")
	down.Flags().Bool("retain", false, "Move data mounts to the carrier without deleting guests")
	down.Flags().Bool("delete", false, "Delete stopped sources only after verifying a completed retention journal")
	down.Flags().Bool("yes", false, "Confirm graceful shutdown and stack removal")
	down.Flags().Bool("delete-volumes", false, "Delete declared managed data volumes instead of retaining them")
	down.Flags().String("journal", "", "Override the new retention journal path, or read a completed journal with --delete")
	cmd.AddCommand(newStacksListCmd(), plan, up, status, stop, replace, rollback, promote, down, newStacksRestoreCmd())
	return cmd
}

func runStacks(cmd *cobra.Command, args []string) error {
	operation := cmd.Name()
	if operation == "up" || operation == "stop" {
		confirmed, _ := cmd.Flags().GetBool("yes")
		if !confirmed {
			return printError(fmt.Errorf("stacks %s requires --yes", operation))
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
	var provider stackInstaller
	for name, service := range manifest.Services {
		if service.Script != "" {
			if provider.dir == "" {
				provider, err = findStackInstaller(session.cfg, "community_script")
				if err != nil {
					return printError(err)
				}
			}
			var validated extensions.StackResult
			request := extensions.StackRequest{ValidateOnly: true, Overrides: service.ScriptVars}
			if err := extensions.Run(cmd.Context(), provider.dir, provider.action, request, &validated); err != nil {
				return printError(fmt.Errorf("service %s: %w", name, err))
			}
		}
	}
	if len(args) > 1 && manifest.Services[args[1]].Script != "" {
		return printError(fmt.Errorf("stacks %s is not supported for Community Script services", operation))
	}
	client := session.single
	nodes, err := client.ListBasicNodes()
	if err != nil {
		return printError(err)
	}
	var targetNode *api.Node
	for _, node := range nodes {
		if node != nil && node.Name == manifest.Node && node.Online {
			targetNode = node
			break
		}
	}
	if targetNode == nil {
		return printError(fmt.Errorf("node %q is not online or visible in profile %q", manifest.Node, profile))
	}
	backend := stackBackend{client: client, node: manifest.Node, scriptInstalls: make(map[string]*stackScriptInstall)}
	guests, err := backend.ListGuests(cmd.Context())
	if err != nil {
		return printError(err)
	}
	switch operation {
	case "status":
		return printStackActions(cmd, manifest, profile, stacks.Status(manifest, guests))
	case "stop":
		results, stopErr := stacks.Stop(cmd.Context(), backend, manifest, guests)
		if stopErr != nil {
			return printError(stopErr)
		}
		return printStackActions(cmd, manifest, profile, results)
	}
	if operation == "replace" || operation == "rollback" || operation == "promote" {
		candidate, _ := cmd.Flags().GetInt("candidate-vmid")
		apply, _ := cmd.Flags().GetBool("yes")
		var result stacks.Replacement
		switch operation {
		case "promote":
			result, err = stacks.PromoteReplacement(cmd.Context(), backend, manifest, guests, args[1], candidate, apply)
		case "rollback":
			result, err = stacks.RollbackReplacement(cmd.Context(), backend, manifest, guests, args[1], candidate, apply)
		default:
			storages, storageErr := client.GetNodeStorages(manifest.Node)
			if storageErr != nil {
				return printError(storageErr)
			}
			result, err = stacks.TrialReplacement(cmd.Context(), backend, manifest, storages, guests, args[1], candidate, apply)
		}
		if err != nil {
			return printError(fmt.Errorf("%s for %s (source %d, candidate %d): %w; inspect both VMIDs before retrying", operation, result.Service, result.Source, result.Candidate, err))
		}
		if getOutputFormat(cmd) == outputTable {
			printTable([]string{"SERVICE", "SOURCE", "CANDIDATE", "MOUNT", "VOLUME", "STATE"}, [][]string{{
				result.Service, strconv.Itoa(result.Source), strconv.Itoa(result.Candidate), result.Mount, result.Volume, result.State,
			}})
			return nil
		}
		return printJSON(result)
	}
	storages, err := client.GetNodeStorages(manifest.Node)
	if err != nil {
		return printError(err)
	}
	if operation == "restore" {
		return runStackRestore(cmd, backend, manifest, profile, storages, args[1])
	}
	if operation == "down" {
		carrier, _ := cmd.Flags().GetInt("retain-on")
		retain, _ := cmd.Flags().GetBool("retain")
		remove, _ := cmd.Flags().GetBool("delete")
		apply, _ := cmd.Flags().GetBool("yes")
		deleteVolumes, _ := cmd.Flags().GetBool("delete-volumes")
		journal, _ := cmd.Flags().GetString("journal")
		if err := validateDownMode(retain, remove, apply, deleteVolumes, carrier, journal); err != nil {
			return printError(err)
		}
		if remove {
			return runStackDeletion(cmd, backend, manifest, profile, storages, carrier, journal)
		}
		services, err := stacks.PreviewDown(cmd.Context(), backend, manifest, storages, guests, carrier)
		if err != nil {
			return printError(err)
		}
		if retain || (apply && carrier != 0) {
			return runStackRetention(cmd, backend, manifest, profile, storages, carrier, services, journal, guests, !apply)
		}
		if apply {
			stopped, err := stacks.StopForDown(cmd.Context(), backend, manifest, storages, guests, services, 0, deleteVolumes)
			if err != nil {
				return printError(err)
			}
			deleted, err := stacks.DeleteDownSources(cmd.Context(), backend, manifest, storages, stopped)
			if err != nil {
				return printError(fmt.Errorf("teardown halted (confirmed deleted VMIDs: %v): %w; inspect current state before any retry", deleted, err))
			}
			if getOutputFormat(cmd) == outputTable {
				rows := make([][]string, 0, len(deleted))
				for _, id := range deleted {
					rows = append(rows, []string{strconv.Itoa(id)})
				}
				printTable([]string{"DELETED VMID"}, rows)
				return nil
			}
			return printJSON(map[string]any{"deleted_vmids": deleted})
		}
		return printDownPreview(cmd, manifest, profile, carrier, deleteVolumes, services)
	}
	actions, err := stacks.BuildPlan(manifest, storages, guests)
	if err != nil {
		return printError(err)
	}
	for i := range actions {
		action := &actions[i]
		if action.Script != "" && action.Action == "create" {
			if backend.scriptInstalls[action.Script] == nil {
				backend.scriptInstalls[action.Script], err = prepareStackScript(cmd.Context(), session, targetNode, provider, action.Script)
				if err != nil {
					return printError(fmt.Errorf("service %s: %w", action.Service, err))
				}
			}
		}
		if action.Template != "" && action.Action == "create" {
			needsDownload, err := backend.stageStackTemplate(cmd.Context(), action.Template, false)
			if err != nil {
				return printError(fmt.Errorf("service %s: %w", action.Service, err))
			}
			if needsDownload && operation == "plan" {
				action.Reason = "download template from the Proxmox catalog"
			}
		}
		if action.Network == "" || (action.Action != "start" && action.Action != "unchanged") {
			continue
		}
		cfg, err := client.GetVMConfig(&api.VM{ID: action.VMID, Node: manifest.Node, Type: api.VMTypeLXC})
		if err != nil {
			return printError(fmt.Errorf("read network config for service %s (VMID %d): %w", action.Service, action.VMID, err))
		}
		if !matchesStackNetwork(action.Network, cfg.NetworkInterfaces["net0"]) {
			action.Action, action.Reason = "blocked", "existing net0 differs from the manifest; network changes are not automatic"
		}
	}
	if operation == "up" {
		results, applyErr := stacks.Up(cmd.Context(), backend, manifest, actions)
		if applyErr != nil {
			return printError(applyErr)
		}
		actions = results
	}
	return printStackActions(cmd, manifest, profile, actions)
}

func matchesStackNetwork(requested, actual string) bool {
	parse := func(value string) map[string]string {
		fields := make(map[string]string)
		for _, option := range strings.Split(value, ",") {
			if key, val, ok := strings.Cut(option, "="); ok {
				fields[key] = val
			}
		}
		return fields
	}
	want, got := parse(requested), parse(actual)
	for _, key := range []string{"name", "bridge", "ip", "tag", "gw"} {
		if want[key] != got[key] {
			return false
		}
	}
	return true
}

func validateDownMode(retain, remove, apply, deleteVolumes bool, carrier int, journal string) error {
	if (retain && remove) || (apply && (retain || remove)) || (deleteVolumes && (carrier != 0 || retain || remove)) {
		return fmt.Errorf("choose one teardown mode; --delete-volumes cannot be combined with retention")
	}
	if (retain || remove) && carrier == 0 {
		return fmt.Errorf("staged retention and deletion require --retain-on")
	}
	if remove && journal == "" {
		return fmt.Errorf("--delete requires a completed --journal")
	}
	if journal != "" && !(carrier != 0 && (retain || remove || apply)) {
		return fmt.Errorf("--journal requires a retention apply or staged deletion")
	}
	return nil
}

func printDownPreview(cmd *cobra.Command, manifest stacks.Manifest, profile string, carrier int, deleteVolumes bool, services []stacks.DownService) error {
	if getOutputFormat(cmd) == outputTable {
		rows := make([][]string, 0, len(services))
		for _, service := range services {
			mount, destination := "-", "-"
			if service.Retain != nil {
				mount = service.Retain.Mount
				destination = fmt.Sprintf("%d/%s", carrier, service.Retain.CarrierSlot)
			}
			if service.DataVolume != "" {
				mount = service.DataVolume
			}
			rows = append(rows, []string{service.Service, strconv.Itoa(service.VMID), service.Status, service.RootFS, mount, destination})
		}
		data := "DATA VOLUME (REQUIRES A DECISION)"
		if carrier != 0 {
			data = "WOULD RETAIN MOUNT"
		} else if deleteVolumes {
			data = "WOULD DELETE DATA VOLUME"
		}
		printTable([]string{"SERVICE", "VMID", "STATE", "WOULD DELETE ROOTFS", data, "CARRIER SLOT"}, rows)
		return nil
	}
	return printJSON(struct {
		Stack         string               `json:"stack"`
		Profile       string               `json:"profile"`
		Node          string               `json:"node"`
		Carrier       int                  `json:"retention_vmid,omitempty"`
		DeleteVolumes bool                 `json:"delete_volumes,omitempty"`
		Preview       bool                 `json:"preview"`
		Services      []stacks.DownService `json:"services"`
	}{manifest.Name, profile, manifest.Node, carrier, deleteVolumes, true, services})
}

func (b stackBackend) SetIdentity(ctx context.Context, id int, digest, hostname, tags string) error {
	return b.client.SetLXCIdentity(ctx, b.node, id, digest, hostname, tags)
}

func printStackActions(cmd *cobra.Command, manifest stacks.Manifest, profile string, actions []stacks.Action) error {
	if getOutputFormat(cmd) == outputTable {
		showNetwork := false
		for _, action := range actions {
			showNetwork = showNetwork || action.Network != ""
		}
		rows := make([][]string, 0, len(actions))
		for _, action := range actions {
			id := "-"
			if action.VMID != 0 {
				id = strconv.Itoa(action.VMID)
			}
			source := action.Image
			if action.Template != "" {
				source = action.Template
			}
			if action.Script != "" {
				source = "community-script:" + action.Script
			}
			row := []string{action.Service, action.Hostname, source, id, action.Action, action.Reason}
			if showNetwork {
				row = append(row, action.Network)
			}
			rows = append(rows, row)
		}
		column := "ACTION"
		if cmd.Name() == "status" || cmd.Name() == "stop" {
			column = "STATE"
		}
		headers := []string{"SERVICE", "HOSTNAME", "SOURCE", "VMID", column, "REASON"}
		if showNetwork {
			headers = append(headers, "REQUESTED NET0")
		}
		printTable(headers, rows)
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
	client         *api.Client
	node           string
	scriptInstalls map[string]*stackScriptInstall
}

func (b stackBackend) ListGuests(ctx context.Context) ([]*api.VM, error) {
	return b.client.ListNodeGuestsContext(ctx, b.node)
}

func (b stackBackend) ReadVolumeConfig(ctx context.Context, id int) (api.LXCVolumeConfig, error) {
	return b.client.ReadLXCVolumeConfig(ctx, b.node, id)
}

func (b stackBackend) SetTags(ctx context.Context, id int, digest, tags string) error {
	return b.client.SetLXCTags(ctx, b.node, id, digest, tags)
}

func (b stackBackend) MoveDataMount(ctx context.Context, source, target int, slot, sourceDigest, targetDigest string) error {
	upid, err := b.client.MoveLXCDataMountTask(ctx, b.node, source, target, slot, sourceDigest, targetDigest)
	if err != nil {
		return err
	}
	_, err = waitForTask(ctx, b.client, b.node, upid, "move stack data mount")
	return err
}

func (b stackBackend) Shutdown(ctx context.Context, id int) error {
	upid, err := b.client.ShutdownVM(&api.VM{Node: b.node, ID: id, Type: api.VMTypeLXC})
	if err != nil {
		return err
	}
	_, err = waitForTask(ctx, b.client, b.node, upid, "shut down stack LXC")
	return err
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
	if strings.HasPrefix(image, storage+":vztmpl/") {
		_, err := b.stageStackTemplate(ctx, image, true)
		return image, err
	}
	volID := storage + ":vztmpl/" + filename + ".tar"
	found, err := b.hasTemplateVolume(storage, volID)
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
	found, err = b.hasTemplateVolume(storage, volID)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("pull completed but the expected image archive %q was not listed", volID)
	}
	return volID, nil
}

func (b stackBackend) hasTemplateVolume(storage, volume string) (bool, error) {
	items, err := b.client.GetStorageContent(b.node, storage, "vztmpl")
	if err != nil {
		return false, err
	}
	for _, item := range items {
		if item.VolID == volume {
			return true, nil
		}
	}
	return false, nil
}

func (b stackBackend) stageStackTemplate(ctx context.Context, volume string, apply bool) (bool, error) {
	storage, filename, ok := strings.Cut(volume, ":vztmpl/")
	if !ok || storage == "" || filename == "" {
		return false, fmt.Errorf("invalid template volume ID")
	}
	found, err := b.hasTemplateVolume(storage, volume)
	if err != nil || found {
		return false, err
	}
	catalog, err := b.client.GetAvailableTemplates(b.node)
	if err != nil {
		return false, err
	}
	matches := 0
	for _, item := range catalog {
		if item.Filename == filename {
			matches++
		}
	}
	if matches != 1 {
		return false, fmt.Errorf("template %q is absent from storage and has %d exact catalog matches on node %s; expected one", volume, matches, b.node)
	}
	if !apply {
		return true, nil
	}
	upid, err := b.client.DownloadApplianceTemplate(b.node, storage, filename)
	if err != nil {
		return false, err
	}
	if _, err := waitForTask(ctx, b.client, b.node, upid, "download stack template"); err != nil {
		return false, err
	}
	b.client.ClearAPICache()
	found, err = b.hasTemplateVolume(storage, volume)
	if err != nil {
		return false, err
	}
	if !found {
		return false, fmt.Errorf("download completed but template %q was not listed", volume)
	}
	return true, nil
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
