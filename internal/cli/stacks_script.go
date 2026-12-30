package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/extensions"
	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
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
	overrides := make(map[string]string)
	for _, item := range stackScriptEnv(m, a, pending) {
		overrides[item.Name] = item.Value
	}
	req := extensions.StackRequest{Reference: a.Script, Prepared: install.prepared, SSHUser: install.user,
		HostDefaults: m.Services[a.Service].ScriptHostDefaults, Overrides: overrides}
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

func validateStackScriptVars(vars map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		switch name {
		case "var_ctid", "var_hostname", "var_tags", "var_unprivileged", "var_protection",
			"var_container_storage", "var_template_storage", "var_storage",
			"var_brg", "var_bridge", "var_sdn_vnet", "var_net", "var_gateway", "var_vlan",
			"var_cpu", "var_ram", "var_disk", "var_unattended", "var_external_installer", "var_post_install":
			return fmt.Errorf("installer variable %q is reserved by stacks", name)
		}
		if err := core.ValidateEnvOverride(core.EnvOverride{Name: name, Value: vars[name]}); err != nil {
			return err
		}
	}
	return nil
}

func matchesStackScriptGuest(cfg api.LXCVolumeConfig, hostname, pending, storage string) bool {
	return cfg.Digest != "" && cfg.Hostname == hostname && cfg.Unprivileged && !cfg.Locked && !cfg.Protected &&
		strings.HasPrefix(cfg.RootFS, storage+":") && len(cfg.Mounts) == 0 &&
		strings.Contains(";"+cfg.Tags+";", ";"+pending+";") &&
		!strings.Contains(";"+cfg.Tags, ";pvetui-stack-") && !strings.Contains(";"+cfg.Tags, ";pvetui-image-")
}

func stackScriptEnv(m stacks.Manifest, a stacks.Action, pending string) []core.EnvOverride {
	s := m.Services[a.Service]
	bridge, ip := s.Bridge, s.Network.IPv4
	if bridge == "" {
		bridge = "vmbr0"
	}
	if ip == "" {
		ip = "dhcp"
	}
	env := []core.EnvOverride{
		{Name: "var_ctid", Value: strconv.Itoa(a.VMID)},
		{Name: "var_hostname", Value: a.Hostname},
		{Name: "var_tags", Value: pending},
		{Name: "var_unprivileged", Value: "1"},
		{Name: "var_container_storage", Value: m.RootStorage},
		{Name: "var_template_storage", Value: m.ImageStorage},
		{Name: "var_brg", Value: bridge},
		{Name: "var_net", Value: ip},
	}
	for _, option := range []struct {
		name  string
		value int
	}{{"var_cpu", s.Cores}, {"var_ram", s.MemoryMB}, {"var_disk", s.RootSizeGB}, {"var_vlan", s.Network.VLAN}} {
		if option.value != 0 {
			env = append(env, core.EnvOverride{Name: option.name, Value: strconv.Itoa(option.value)})
		}
	}
	if s.Network.Gateway != "" {
		env = append(env, core.EnvOverride{Name: "var_gateway", Value: s.Network.Gateway})
	}
	for _, name := range slices.Sorted(maps.Keys(s.ScriptVars)) {
		env = append(env, core.EnvOverride{Name: name, Value: s.ScriptVars[name]})
	}
	return env
}
