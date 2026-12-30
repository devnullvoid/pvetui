package cli

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/internal/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
)

func prepareStackScript(ctx context.Context, session *cliSession, node *api.Node, ref string) (*core.InstallOptions, error) {
	script, err := communityScriptCatalogLookup(ctx, "resolve", ref, false)
	if err != nil {
		return nil, err
	}
	if script.IsDev && !strings.HasPrefix(ref, "dev:") {
		return nil, fmt.Errorf("development script %q requires an explicit dev:ct/ path", ref)
	}
	if (!core.IsScriptPath(ref) && script.Slug != ref) || script.Type != "ct" || script.Privileged || script.SupportsGuestInstall() {
		return nil, fmt.Errorf("script %q is not a supported unprivileged LXC installer", ref)
	}
	user, jump := session.resolveNodeSSHCreds(node)
	if user == "" {
		return nil, fmt.Errorf("SSH user not configured for Community Script installation")
	}
	host := node.IP
	if host == "" {
		host = node.Name
	}
	return &core.InstallOptions{User: user, Host: host, JumpHost: jump, Keyfile: session.resolveNodeSSHKeyfile(node),
		Script: script, NonInteractive: true, Stdout: os.Stderr, Stderr: os.Stderr}, nil
}

func (b stackBackend) InstallStackScript(ctx context.Context, m stacks.Manifest, a stacks.Action, owner, sourceTag string) error {
	install := b.scriptInstalls[a.Script]
	if install == nil {
		return fmt.Errorf("community script was not preflighted")
	}
	if err := b.CheckID(a.VMID); err != nil {
		return fmt.Errorf("installer VMID is no longer available: %w", err)
	}
	opts := *install
	opts.Preset = core.UnattendedPreset(opts.Script, m.Services[a.Service].ScriptHostDefaults)
	pending := stacks.ScriptPendingTag(owner)
	opts.Env = stackScriptEnv(m, a, pending)
	if _, err := core.InstallScriptWithOptions(ctx, opts); err != nil {
		return fmt.Errorf("community script did not complete; inspect VMID %d and tag %s before retrying: %w", a.VMID, pending, err)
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
