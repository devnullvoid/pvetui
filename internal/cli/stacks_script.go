package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	"github.com/devnullvoid/pvetui/internal/ssh"
	"github.com/devnullvoid/pvetui/internal/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
)

type stackInstaller struct {
	dir    string
	action extensions.Action
}

type stackScriptInstall struct {
	provider            stackInstaller
	prepared            json.RawMessage
	user, host, keyfile string
	jump                config.SSHJumpHost
}

func findStackInstaller(cfg *config.Config, source string) (stackInstaller, error) {
	root := extensions.Directory()
	manifests, _, err := extensions.Discover(root)
	if err != nil {
		return stackInstaller{}, err
	}
	var provider stackInstaller
	for _, manifest := range manifests {
		id := manifest.StackInstallers[source]
		if id == "" || !extensions.Enabled(cfg.Plugins.Enabled, manifest.ID) {
			continue
		}
		if provider.dir != "" {
			return stackInstaller{}, fmt.Errorf("multiple enabled plugins provide stack installer %q", source)
		}
		action, err := manifest.FindAction(id)
		if err != nil {
			return stackInstaller{}, err
		}
		provider = stackInstaller{dir: filepath.Join(root, manifest.ID), action: action}
	}
	if provider.dir == "" {
		return stackInstaller{}, fmt.Errorf("install and enable a plugin providing stack installer %q", source)
	}
	return provider, nil
}

func prepareStackScript(ctx context.Context, session *cliSession, node *api.Node, provider stackInstaller, ref string) (*stackScriptInstall, error) {
	var result extensions.StackResult
	if err := extensions.Run(ctx, provider.dir, provider.action, extensions.StackRequest{Reference: ref}, &result); err != nil {
		return nil, err
	}
	if len(result.Prepared) == 0 || string(result.Prepared) == "null" {
		return nil, fmt.Errorf("stack installer returned no preflight data")
	}
	user, jump := session.resolveNodeSSHCreds(node)
	if user == "" {
		return nil, fmt.Errorf("SSH user not configured for stack installation")
	}
	host := node.IP
	if host == "" {
		host = node.Name
	}
	return &stackScriptInstall{provider: provider, prepared: result.Prepared, user: user, host: host,
		jump: jump, keyfile: session.resolveNodeSSHKeyfile(node)}, nil
}

func (b stackBackend) InstallStackScript(ctx context.Context, m stacks.Manifest, a stacks.Action, owner, sourceTag string) error {
	install := b.scriptInstalls[a.Script]
	if install == nil {
		return fmt.Errorf("community script was not preflighted")
	}
	pending := stacks.ScriptPendingTag(owner)
	service := m.Services[a.Service]
	req := extensions.StackRequest{Reference: a.Script, Prepared: install.prepared, SSHUser: install.user,
		HostDefaults: service.ScriptHostDefaults, Overrides: service.ScriptVars, Guest: &extensions.StackGuest{
			VMID: a.VMID, Hostname: a.Hostname, PendingTag: pending, RootStorage: m.RootStorage,
			ImageStorage: m.ImageStorage, Bridge: service.Bridge, IPv4: service.Network.IPv4,
			Gateway: service.Network.Gateway, VLAN: service.Network.VLAN, Cores: service.Cores,
			MemoryMB: service.MemoryMB, RootSizeGB: service.RootSizeGB,
		}}
	var result extensions.StackResult
	if err := extensions.Run(ctx, install.provider.dir, install.provider.action, req, &result); err != nil {
		return fmt.Errorf("prepare stack installer: %w", err)
	}
	if err := b.CheckID(a.VMID); err != nil {
		return fmt.Errorf("installer VMID is no longer available: %w", err)
	}
	if _, err := ssh.RunNodeCommand(ctx, ssh.NewDefaultExecutor(), install.user, install.host, install.jump, install.keyfile,
		result.Command, true, os.Stderr, os.Stderr); err != nil {
		return fmt.Errorf("stack installer did not complete; inspect VMID %d and tag %s before retrying: %w", a.VMID, pending, err)
	}
	guests, err := b.ListGuests(ctx)
	if err != nil {
		return fmt.Errorf("verify running installer guest: %w", err)
	}
	running := false
	for _, guest := range guests {
		if guest != nil && guest.ID == a.VMID && guest.Type == api.VMTypeLXC && guest.Status == api.VMStatusRunning && !guest.Template {
			running = true
			break
		}
	}
	if !running {
		return fmt.Errorf("expected installer LXC %d is not running; no guest adopted", a.VMID)
	}
	cfg, err := b.ReadVolumeConfig(ctx, a.VMID)
	if err != nil {
		return fmt.Errorf("verify installer output for tag %s: %w", pending, err)
	}
	if !matchesStackScriptGuest(cfg, a.Hostname, pending, m.RootStorage) {
		return fmt.Errorf("installer output does not match the expected unprivileged LXC and pending tag %s; no guest adopted", pending)
	}
	if a.Network != "" {
		cfg, err := b.client.GetVMConfig(&api.VM{ID: a.VMID, Node: b.node, Type: api.VMTypeLXC})
		if err != nil {
			return fmt.Errorf("could not verify installer network for VMID %d; no guest adopted", a.VMID)
		}
		if !matchesStackNetwork(a.Network, cfg.NetworkInterfaces["net0"]) {
			return fmt.Errorf("installer network differs from the manifest for VMID %d; no guest adopted", a.VMID)
		}
	}
	tags := strings.Split(cfg.Tags, ";")
	for i, tag := range tags {
		if tag == pending {
			tags[i] = owner
		}
	}
	return b.SetTags(ctx, a.VMID, cfg.Digest, strings.Join(append(tags, sourceTag), ";"))
}

func matchesStackScriptGuest(cfg api.LXCVolumeConfig, hostname, pending, storage string) bool {
	return cfg.Digest != "" && cfg.Hostname == hostname && cfg.Unprivileged && !cfg.Locked && !cfg.Protected &&
		strings.HasPrefix(cfg.RootFS, storage+":") && len(cfg.Mounts) == 0 &&
		strings.Contains(";"+cfg.Tags+";", ";"+pending+";") &&
		!strings.Contains(";"+cfg.Tags, ";pvetui-stack-") && !strings.Contains(";"+cfg.Tags, ";pvetui-image-")
}
