// Package stacks plans and manages declarative Proxmox LXC stacks.
package stacks

import (
	"crypto/sha256"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/devnullvoid/pvetui/pkg/api"
)

var (
	slug        = regexp.MustCompile(`^[a-z](?:[a-z0-9-]{0,30}[a-z0-9])?$`)
	scriptPath  = regexp.MustCompile(`^(dev:)?ct/[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
	resource    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	imageRef    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@-]*$`)
	templateRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}:vztmpl/[A-Za-z0-9][A-Za-z0-9_.+-]*\.tar(?:\.(?:gz|xz|zst|bz2))?$`)
)

// Manifest describes a stack placed on one Proxmox node.
type Manifest struct {
	Version      int                `yaml:"version"`
	Name         string             `yaml:"name"`
	Node         string             `yaml:"node"`
	ImageStorage string             `yaml:"image_storage"`
	RootStorage  string             `yaml:"rootfs_storage"`
	Services     map[string]Service `yaml:"services"`
}

// Service describes one unprivileged LXC using an OCI image or stored template.
type Service struct {
	VMID               int                   `yaml:"vmid"`
	Image              string                `yaml:"image"`
	Template           string                `yaml:"template"`
	Script             string                `yaml:"community_script"`
	ScriptVars         map[string]string     `yaml:"script_vars"`
	ScriptHostDefaults bool                  `yaml:"script_host_defaults"`
	Cores              int                   `yaml:"cores"`
	MemoryMB           int                   `yaml:"memory_mb"`
	RootSizeGB         int                   `yaml:"rootfs_size_gib"`
	Bridge             string                `yaml:"bridge"`
	Network            api.LXCNetworkOptions `yaml:",inline"`
	Mounts             []api.LXCMount        `yaml:"mounts"`
	Environment        map[string]string     `yaml:"environment"`
	Entrypoint         string                `yaml:"entrypoint"`
}

func (s Service) source() string {
	if s.Script != "" {
		return "community-script\x00" + s.Script
	}
	if s.Template != "" {
		return s.Template
	}
	return s.Image
}

func (s Service) sourceStorage(ociStorage string) string {
	if storage, _, ok := strings.Cut(s.Template, ":"); ok {
		return storage
	}
	return ociStorage
}

// ReadManifest decodes one strict YAML document. Decoder details are withheld
// because YAML errors can include inline environment values.
func ReadManifest(r io.Reader) (Manifest, error) {
	var m Manifest
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	if err := decoder.Decode(&m); err != nil {
		return m, fmt.Errorf("invalid stack YAML: check syntax, field names, and value types")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return m, fmt.Errorf("stack file must contain exactly one YAML document")
	}
	if m.Version != 1 || !slug.MatchString(m.Name) || !resource.MatchString(m.Node) ||
		(m.ImageStorage != "" && !resource.MatchString(m.ImageStorage)) || !resource.MatchString(m.RootStorage) || len(m.Services) == 0 {
		return m, fmt.Errorf("stack requires version 1, a lowercase name, a node, rootfs storage, and at least one service")
	}
	ids := make(map[int]bool)
	addresses := make(map[string]string)
	for _, name := range serviceNames(m) {
		s := m.Services[name]
		if !slug.MatchString(name) || len(m.Name)+1+len(name) > 63 {
			return m, fmt.Errorf("invalid service name or combined stack hostname exceeds 63 characters")
		}
		if s.VMID != 0 {
			if s.VMID < 100 || s.VMID > 999999999 || ids[s.VMID] {
				return m, fmt.Errorf("service %s requires a unique VMID between 100 and 999999999", name)
			}
			ids[s.VMID] = true
		}
		sources := 0
		for _, source := range []string{s.Image, s.Template, s.Script} {
			if source != "" {
				sources++
			}
		}
		switch {
		case sources != 1:
			return m, fmt.Errorf("service %s requires exactly one of image, template, or community_script", name)
		case s.Script != "" && ((!slug.MatchString(s.Script) && !scriptPath.MatchString(s.Script)) || s.VMID == 0 || m.ImageStorage == ""):
			return m, fmt.Errorf("service %s: community_script requires a script slug or ct/ path (optionally prefixed with dev:), explicit vmid, and image_storage", name)
		case s.Script != "" && (len(s.Mounts) != 0 || len(s.Environment) != 0 || s.Entrypoint != ""):
			return m, fmt.Errorf("service %s: community_script does not support mounts, environment, or entrypoint", name)
		case s.Script == "" && (len(s.ScriptVars) != 0 || s.ScriptHostDefaults):
			return m, fmt.Errorf("service %s requires community_script to set script_vars or script_host_defaults", name)
		case s.Template != "" && !templateRef.MatchString(s.Template):
			return m, fmt.Errorf("service %s requires a template volume ID in storage:vztmpl/archive.tar format", name)
		case s.Template != "" && (len(s.Environment) != 0 || s.Entrypoint != ""):
			return m, fmt.Errorf("service %s: environment and entrypoint require an OCI image", name)
		case s.Image != "" && m.ImageStorage == "":
			return m, fmt.Errorf("service %s requires image_storage for OCI images", name)
		case s.Image != "" && (!imageRef.MatchString(s.Image) || strings.Contains(s.Image, "://") || strings.Contains(s.Image, ":vztmpl/")):
			return m, fmt.Errorf("service %s requires an OCI image reference without a URL scheme", name)
		}
		if vlan, ok := s.ScriptVars["var_vlan"]; ok {
			tag, err := strconv.Atoi(vlan)
			if err != nil || tag < 1 || tag > 4094 || (s.Network.VLAN != 0 && s.Network.VLAN != tag) {
				return m, fmt.Errorf("service %s: var_vlan must be a VLAN ID from 1 to 4094 and agree with vlan", name)
			}
			s.Network.VLAN = tag
			delete(s.ScriptVars, "var_vlan")
			m.Services[name] = s
		}
		if s.Cores < 0 || s.MemoryMB < 0 || s.RootSizeGB < 0 || (s.Bridge != "" && !resource.MatchString(s.Bridge)) {
			return m, fmt.Errorf("service %s has invalid resource settings or bridge name", name)
		}
		if err := api.ValidateLXCMounts(s.Mounts); err != nil {
			return m, fmt.Errorf("service %s: %w", name, err)
		}
		if err := s.Network.Validate(); err != nil {
			return m, fmt.Errorf("service %s: %w", name, err)
		}
		if ip, _, static := strings.Cut(s.Network.IPv4, "/"); static {
			if previous, exists := addresses[ip]; exists {
				return m, fmt.Errorf("services %s and %s request the same static IPv4 address", previous, name)
			}
			addresses[ip] = name
		}
		if err := (api.LXCRuntimeOptions{Environment: s.Environment, Entrypoint: s.Entrypoint}).Validate(); err != nil {
			return m, fmt.Errorf("service %s: %w", name, err)
		}
	}
	return m, nil
}

// Action is the proposed disposition of one stack service.
type Action struct {
	Service  string `json:"service"`
	Hostname string `json:"hostname"`
	Image    string `json:"image,omitempty"`
	Template string `json:"template,omitempty"`
	Script   string `json:"community_script,omitempty"`
	VMID     int    `json:"vmid,omitempty"`
	Action   string `json:"action"`
	Reason   string `json:"reason,omitempty"`
	Network  string `json:"net0,omitempty"`
}

// BuildPlan compares desired services with inventory on the selected node.
// It neither adopts guests by hostname nor resolves registry tags to digests.
func BuildPlan(m Manifest, storages []*api.Storage, guests []*api.VM) ([]Action, error) {
	if !supports(storages, m.RootStorage, "rootdir") {
		return nil, fmt.Errorf("rootfs storage %q must support rootdir on node %s", m.RootStorage, m.Node)
	}
	actions := make([]Action, 0, len(m.Services))
	for _, name := range serviceNames(m) {
		s := m.Services[name]
		if storage := s.sourceStorage(m.ImageStorage); !supports(storages, storage, "vztmpl") {
			return nil, fmt.Errorf("service %s source storage %q must support vztmpl on node %s", name, storage, m.Node)
		}
		for _, mount := range s.Mounts {
			if !supports(storages, mount.Storage, "rootdir") {
				return nil, fmt.Errorf("service %s mount storage %q must support rootdir on node %s", name, mount.Storage, m.Node)
			}
		}
		a := Action{Service: name, Hostname: m.Name + "-" + name, Image: s.Image, Template: s.Template, Script: s.Script, VMID: s.VMID, Action: "create"}
		if s.Bridge != "" || s.Network != (api.LXCNetworkOptions{}) {
			var err error
			a.Network, err = s.Network.Net0(s.Bridge)
			if err != nil {
				return nil, fmt.Errorf("service %s: %w", name, err)
			}
		}
		_, image := serviceTags(m.Name, name, s.source())
		owned, reason := findOwned(m.Name, a, guests)
		switch {
		case reason != "":
			a.Action, a.Reason = "blocked", reason
		case owned != nil:
			a.VMID = owned.ID
			tags := strings.Split(owned.Tags, ";")
			switch {
			case countTags(tags, restoreTagPrefix) != 0:
				a.Action, a.Reason = "blocked", "retained volume restore is incomplete; resume stacks restore"
			case hasTag(tags, teardownParkedTag):
				a.Action, a.Reason = "blocked", "data retention started; inspect the teardown journal"
			case hasTag(tags, parkedTag):
				a.Action, a.Reason = "blocked", "replacement trial in progress; inspect volume ownership before recovery"
			case countTags(tags, "pvetui-image-") != 1:
				a.Action, a.Reason = "blocked", "owned guest has missing or ambiguous image metadata"
			case !hasTag(tags, image):
				a.Action, a.Reason = "replace-required", "recorded source reference differs; replacement is not automatic"
			case owned.Status == api.VMStatusStopped:
				a.Action = "start"
			case owned.Status == api.VMStatusRunning:
				a.Action = "unchanged"
			default:
				a.Action, a.Reason = "blocked", "guest is neither running nor stopped"
			}
		}
		actions = append(actions, a)
	}
	return actions, nil
}

func findOwned(stack string, expected Action, guests []*api.VM) (*api.VM, string) {
	owner, _ := serviceTags(stack, expected.Service, expected.Image)
	var owned *api.VM
	retired := false
	for _, guest := range guests {
		if guest == nil {
			continue
		}
		tags := strings.Split(guest.Tags, ";")
		if hasTag(tags, ScriptPendingTag(owner)) {
			return nil, "pending Community Script install found; inspect the guest before retrying"
		}
		retired = retired || hasTag(tags, retiredOwnerTag(owner))
		if hasTag(tags, owner) {
			if owned != nil {
				return nil, "duplicate stack ownership"
			}
			owned = guest
		} else if strings.EqualFold(guest.Name, expected.Hostname) || (expected.VMID != 0 && guest.ID == expected.VMID) {
			return nil, "hostname or VMID collision"
		}
	}
	if owned == nil && retired {
		return nil, "retired source found without an active owner; inspect the promotion"
	}
	if owned != nil && (owned.ID <= 0 || (expected.VMID != 0 && owned.ID != expected.VMID) ||
		owned.Type != api.VMTypeLXC || owned.Template || owned.Name != expected.Hostname) {
		return nil, "owned guest does not match the expected LXC"
	}
	return owned, ""
}

func serviceTags(stack, service, image string) (string, string) {
	return tag("pvetui-stack-", stack+"\x00"+service), tag("pvetui-image-", image)
}

// ScriptPendingTag identifies an installer-created guest before stack adoption.
func ScriptPendingTag(owner string) string {
	return "pvetui-pending-" + strings.TrimPrefix(owner, "pvetui-stack-")
}

func serviceNames(m Manifest) []string {
	names := make([]string, 0, len(m.Services))
	for name := range m.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func tag(prefix, value string) string {
	sum := sha256.Sum256([]byte(value))
	return fmt.Sprintf("%s%x", prefix, sum[:12])
}

func hasTag(tags []string, want string) bool {
	for _, value := range tags {
		if value == want {
			return true
		}
	}
	return false
}

func countTags(tags []string, prefix string) int {
	count := 0
	for _, value := range tags {
		if strings.HasPrefix(value, prefix) {
			count++
		}
	}
	return count
}

func supports(storages []*api.Storage, name, content string) bool {
	for _, storage := range storages {
		if storage != nil && storage.Name == name && hasTag(strings.Split(storage.Content, ","), content) {
			return true
		}
	}
	return false
}
