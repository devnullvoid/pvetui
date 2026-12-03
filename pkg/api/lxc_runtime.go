package api

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
)

// LXCMount allocates a Proxmox-managed volume at a guest path during creation.
type LXCMount struct {
	Storage string `yaml:"storage"`
	SizeGB  int    `yaml:"size_gib"`
	Target  string `yaml:"target"`
	Backup  bool   `yaml:"backup"`
}

var (
	lxcStorageName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]*$`)
	lxcEnvName     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	lxcControl     = regexp.MustCompile(`[\x00-\x08\x0a-\x1f\x7f]`)
)

// ValidateLXCMounts validates managed volume requests without contacting Proxmox.
func ValidateLXCMounts(mounts []LXCMount) error {
	if len(mounts) > 256 {
		return fmt.Errorf("at most 256 LXC mount points are supported")
	}
	targets := make(map[string]bool, len(mounts))
	for i, mount := range mounts {
		if !lxcStorageName.MatchString(mount.Storage) || mount.SizeGB <= 0 {
			return fmt.Errorf("mount %d requires a valid storage name and positive size", i+1)
		}
		if !path.IsAbs(mount.Target) || path.Clean(mount.Target) != mount.Target ||
			mount.Target == "/" || strings.ContainsAny(mount.Target, ",=\t") || lxcControl.MatchString(mount.Target) {
			return fmt.Errorf("mount %d requires a clean absolute guest path other than /", i+1)
		}
		if targets[mount.Target] {
			return fmt.Errorf("mount %d duplicates a guest path", i+1)
		}
		targets[mount.Target] = true
	}
	return nil
}

func addLXCMounts(data map[string]interface{}, mounts []LXCMount) error {
	if err := ValidateLXCMounts(mounts); err != nil {
		return err
	}
	for i, mount := range mounts {
		backup := 0
		if mount.Backup {
			backup = 1
		}
		data[fmt.Sprintf("mp%d", i)] = fmt.Sprintf("%s:%d,mp=%s,backup=%d", mount.Storage, mount.SizeGB, mount.Target, backup)
	}
	return nil
}

// LXCRuntimeOptions overrides selected environment keys and optionally the
// entrypoint of a stopped container. Other imported environment keys are kept.
type LXCRuntimeOptions struct {
	Environment map[string]string
	Entrypoint  string
}

// Validate checks runtime overrides without including their values in errors.
func (o LXCRuntimeOptions) Validate() error {
	for name, value := range o.Environment {
		if !lxcEnvName.MatchString(name) || lxcControl.MatchString(value) {
			return fmt.Errorf("invalid LXC environment assignment: use NAME=VALUE without control characters")
		}
	}
	if o.Entrypoint != "" && (strings.TrimSpace(o.Entrypoint) == "" || lxcControl.MatchString(o.Entrypoint)) {
		return fmt.Errorf("invalid LXC entrypoint: expected a command without control characters")
	}
	return nil
}

func mergeLXCRuntimeEnvironment(imported string, overrides map[string]string) (string, error) {
	values := make(map[string]string)
	if imported != "" {
		for _, entry := range strings.Split(imported, "\x00") {
			key, value, ok := strings.Cut(entry, "=")
			if !ok || key == "" {
				return "", fmt.Errorf("unexpected imported LXC environment format")
			}
			values[key] = value
		}
	}
	for key, value := range overrides {
		values[key] = value
	}
	entries := make([]string, 0, len(values))
	for key, value := range values {
		entries = append(entries, key+"="+value)
	}
	sort.Strings(entries)
	return strings.Join(entries, "\x00"), nil
}

// ConfigureLXCRuntime updates native runtime settings before a container starts.
// The caller must ensure the container is stopped.
func (c *Client) ConfigureLXCRuntime(ctx context.Context, node string, id int, options LXCRuntimeOptions) error {
	if err := options.Validate(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultAPITimeout)
	defer cancel()
	endpoint := fmt.Sprintf("/nodes/%s/lxc/%d/config", url.PathEscape(node), id)
	payload := make(map[string]interface{})
	if len(options.Environment) > 0 {
		var response map[string]interface{}
		if err := c.httpClient.Get(ctx, endpoint+"?current=1", &response); err != nil {
			return fmt.Errorf("could not read current LXC runtime config (response omitted)")
		}
		data, ok := response["data"].(map[string]interface{})
		if !ok {
			return fmt.Errorf("unexpected LXC runtime config response")
		}
		digest, ok := data["digest"].(string)
		if !ok || digest == "" {
			return fmt.Errorf("LXC runtime config did not include a digest")
		}
		imported, ok := data["env"].(string)
		if !ok && data["env"] != nil {
			return fmt.Errorf("unexpected imported LXC environment format")
		}
		merged, err := mergeLXCRuntimeEnvironment(imported, options.Environment)
		if err != nil {
			return err
		}
		payload["digest"] = digest
		payload["env"] = merged
	}
	if options.Entrypoint != "" {
		payload["entrypoint"] = options.Entrypoint
	}
	if len(payload) == 0 {
		return nil
	}
	if err := c.httpClient.Put(ctx, endpoint, payload, nil); err != nil {
		// Validation errors can echo the environment or entrypoint verbatim.
		return fmt.Errorf("could not update LXC runtime config; check node support and API permissions (response omitted)")
	}
	c.ClearAPICache()
	return nil
}
