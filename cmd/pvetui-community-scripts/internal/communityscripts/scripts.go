package communityscripts

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/devnullvoid/pvetui/internal/cache"
	"github.com/devnullvoid/pvetui/internal/logger"
	"github.com/devnullvoid/pvetui/pkg/api/interfaces"
)

// Endpoints for the upstream Community Scripts repositories.
const (
	GitHubAPIRepo    = "https://api.github.com/repos/community-scripts/ProxmoxVE"
	RawGitHubRepo    = "https://raw.githubusercontent.com/community-scripts/ProxmoxVE/main"
	RawGitHubDevRepo = "https://raw.githubusercontent.com/community-scripts/DevScripts/main"
)

// Cache TTLs.
const (
	ScriptListTTL = 12 * time.Hour // Cache script list for 12 hours
)

// Cache keys.
const (
	ScriptListCacheKey = "communityscripts_public_index_v1"
)

var allowedMetadataHosts = map[string]struct{}{
	"community-scripts.org":     {},
	"api.github.com":            {},
	"raw.githubusercontent.com": {},
}

// ScriptCategory represents a category of Proxmox scripts.
type ScriptCategory struct {
	Name        string
	Description string
	Path        string
}

// Script represents a single script from the repository.
type Script struct {
	Name          string   `json:"name"`
	Slug          string   `json:"slug"`
	Description   string   `json:"description"`
	Categories    []string `json:"categories"`
	Type          string   `json:"type"` // "ct" for containers, "vm" for VMs
	SourceType    string   `json:"source_type,omitempty"`
	Target        string   `json:"target,omitempty"`
	Updateable    bool     `json:"updateable"`
	Privileged    bool     `json:"privileged"`
	InterfacePort int      `json:"interface_port"`
	Documentation string   `json:"documentation"`
	Website       string   `json:"website"`
	ConfigPath    string   `json:"config_path"`
	Logo          string   `json:"logo"`
	ScriptPath    string   // Added for our use, not in the JSON
	DateCreated   string   `json:"date_created"`
	IsDev         bool     `json:"is_dev"`
	IsDisabled    bool     `json:"is_disabled"`
	IsDeleted     bool     `json:"is_deleted"`
	DiscoveryOnly bool     `json:"discovery_only,omitempty"`
}

// EnvOverride is a validated Community Scripts environment variable override.
type EnvOverride struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

var allowedEnvOverrideNames = map[string]struct{}{
	"var_apt_cacher": {}, "var_apt_cacher_ip": {}, "var_brg": {}, "var_cpu": {}, "var_disk": {},
	"var_fuse": {}, "var_gateway": {}, "var_github_token": {}, "var_gpu": {}, "var_hostname": {},
	"var_http_no_proxy": {}, "var_http_proxy": {}, "var_ipv6_method": {}, "var_keyctl": {},
	"var_mac": {}, "var_mknod": {}, "var_mount_fs": {}, "var_mtu": {}, "var_net": {},
	"var_nesting": {}, "var_ns": {}, "var_os": {}, "var_post_install": {}, "var_protection": {},
	"var_pw": {}, "var_ram": {}, "var_sdn_vnet": {}, "var_searchdomain": {}, "var_ssh": {},
	"var_ssh_authorized_key": {}, "var_tags": {}, "var_template_storage": {}, "var_timezone": {},
	"var_tun": {}, "var_unprivileged": {}, "var_verbose": {}, "var_version": {}, "var_vlan": {},
	"var_container_storage": {}, "var_ctid": {}, "var_ssh_authorized_keys": {},
	"var_docker_socket": {}, "var_docker_compose": {}, "var_docker_lxcfs": {}, "var_external_installer": {},
}

// Scripts logger instance.
var (
	scriptsLogger     interfaces.Logger
	scriptsLoggerOnce sync.Once
	pluginCache       cache.Cache
	pluginCacheOnce   sync.Once
)

var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)

// getScriptsLogger returns the scripts logger, initializing it if necessary.
func getScriptsLogger() interfaces.Logger {
	scriptsLoggerOnce.Do(func() {
		// Use the global logger system for unified logging
		scriptsLogger = logger.GetPackageLogger("scripts")
	})

	return scriptsLogger
}

// getPluginCache returns a cache instance dedicated to the community scripts plugin.
func getPluginCache() cache.Cache {
	pluginCacheOnce.Do(func() {
		pluginCache = cache.GetNamespacedCache("communityscripts")
	})

	return pluginCache
}

func validateMetadataURL(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	if parsed.Scheme != "https" {
		return "", fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}

	host := parsed.Hostname()
	if host == "" {
		return "", fmt.Errorf("missing URL host")
	}

	if _, ok := allowedMetadataHosts[strings.ToLower(host)]; !ok {
		return "", fmt.Errorf("unsupported metadata host %q", host)
	}

	if ip := net.ParseIP(host); ip != nil {
		return "", fmt.Errorf("IP hosts are not allowed")
	}

	return parsed.String(), nil
}

func buildScriptPath(scriptType, slug string) string {
	switch scriptType {
	case "lxc":
		return fmt.Sprintf("ct/%s.sh", slug)
	case "vm":
		return fmt.Sprintf("vm/%s.sh", slug)
	case "addon":
		return fmt.Sprintf("tools/addon/%s.sh", slug)
	case "pve":
		return fmt.Sprintf("tools/pve/%s.sh", slug)
	case "turnkey":
		return "turnkey/turnkey.sh"
	default:
		return ""
	}
}

func normalizeScriptType(scriptType string) string {
	switch scriptType {
	case "lxc":
		return "ct"
	case "vm":
		return "vm"
	case "addon", "pve":
		return "tools"
	default:
		return scriptType
	}
}

func inferInstallTarget(scriptType string) string {
	switch scriptType {
	case "lxc", "vm", "turnkey":
		return "node-create"
	case "pve":
		return "node"
	case "addon":
		return "node-or-guest"
	default:
		return "unknown"
	}
}

func inferSourceType(script Script) string {
	if script.SourceType != "" {
		return script.SourceType
	}

	switch {
	case strings.HasPrefix(script.ScriptPath, "ct/"):
		return "lxc"
	case strings.HasPrefix(script.ScriptPath, "vm/"):
		return "vm"
	case strings.HasPrefix(script.ScriptPath, "tools/addon/"):
		return "addon"
	case strings.HasPrefix(script.ScriptPath, "tools/pve/"):
		return "pve"
	case strings.HasPrefix(script.ScriptPath, "turnkey/"):
		return "turnkey"
	}

	switch script.Type {
	case "ct":
		return "lxc"
	case "vm":
		return "vm"
	default:
		return script.Type
	}
}

func cleanDescription(description string) string {
	description = html.UnescapeString(description)
	description = htmlTagPattern.ReplaceAllString(description, " ")
	return strings.Join(strings.Fields(description), " ")
}

// NormalizeScript fills derived metadata and cleans display text for cached scripts.
func NormalizeScript(script Script) Script {
	script.Description = cleanDescription(script.Description)

	sourceType := inferSourceType(script)
	if sourceType != "" {
		script.SourceType = sourceType
	}
	if script.Type == "" && sourceType != "" {
		script.Type = normalizeScriptType(sourceType)
	}
	if script.Target == "" && sourceType != "" {
		script.Target = inferInstallTarget(sourceType)
	}

	return script
}

// SupportsGuestInstall reports whether the script can be run inside an existing LXC.
func (s Script) SupportsGuestInstall() bool {
	return strings.HasPrefix(s.ScriptPath, "tools/addon/")
}

// SupportsNodeInstall reports whether the script can be run on a Proxmox node.
func (s Script) SupportsNodeInstall() bool {
	return s.ScriptPath != ""
}

func fetchMetadata(url string, target any) error {
	url, err := validateMetadataURL(url)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Add("User-Agent", "pvetui")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to fetch metadata: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)

		return fmt.Errorf("metadata API error: %s - %s", resp.Status, string(body))
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(target); err != nil {
		return fmt.Errorf("failed to parse metadata response: %w", err)
	}

	return nil
}

// GetScriptCategories returns the available script categories.
func GetScriptCategories() []ScriptCategory {
	return []ScriptCategory{
		{
			Name:        "Container Templates",
			Description: "LXC container templates",
			Path:        "ct",
		},
		{
			Name:        "Virtual Machines",
			Description: "VM installation scripts",
			Path:        "vm",
		},
		// {
		// 	Name:        "Utilities",
		// 	Description: "Utility scripts for Proxmox",
		// 	Path:        "misc",
		// },
		// {
		// 	Name:        "Installation",
		// 	Description: "Installation scripts for Proxmox",
		// 	Path:        "install",
		// },
		{
			Name:        "Tools",
			Description: "Tool scripts for Proxmox",
			Path:        "tools",
		},
	}
}

// FetchScripts fetches all available scripts from the repository.
func FetchScripts() ([]Script, error) {
	return fetchScripts(getPluginCache(), fetchMetadata)
}

func fetchScripts(c cache.Cache, fetch func(string, any) error) ([]Script, error) {
	var cachedScripts []Script
	found, err := c.Get(ScriptListCacheKey, &cachedScripts)
	if err != nil {
		getScriptsLogger().Debug("Cache error for fetched scripts: %v", err)
	} else if found && len(cachedScripts) > 0 {
		getScriptsLogger().Debug("Using cached fetched scripts (%d items)", len(cachedScripts))
		for i := range cachedScripts {
			cachedScripts[i] = NormalizeScript(cachedScripts[i])
		}

		return cachedScripts, nil
	}

	var fallback []Script
	if found, err := c.Get(repositoryCatalogCacheKey, &fallback); err == nil && found && len(fallback) > 0 {
		return fallback, nil
	}

	scripts, err := fetchPublicIndex(fetch)
	if err != nil {
		getScriptsLogger().Debug("Public script index unavailable: %v", err)
		fallback, fallbackErr := fetchRepositoryCatalog(fetch)
		if fallbackErr != nil {
			return nil, fmt.Errorf("public script index unavailable: %v; GitHub fallback failed: %w", err, fallbackErr)
		}
		if err := c.Set(repositoryCatalogCacheKey, fallback, 15*time.Minute); err != nil {
			getScriptsLogger().Debug("Failed to cache GitHub fallback: %v", err)
		}
		return fallback, nil
	}
	if err := c.Set(ScriptListCacheKey, scripts, ScriptListTTL); err != nil {
		getScriptsLogger().Debug("Failed to cache fetched scripts: %v", err)
	}
	return scripts, nil
}

// SearchScripts returns scripts whose name, slug, or description contains query.
func SearchScripts(scripts []Script, query string) []Script {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return append([]Script(nil), scripts...)
	}

	matches := make([]Script, 0)
	for _, script := range scripts {
		if strings.Contains(strings.ToLower(script.Name), query) ||
			strings.Contains(strings.ToLower(script.Slug), query) ||
			strings.Contains(strings.ToLower(script.Description), query) {
			matches = append(matches, script)
		}
	}

	return matches
}

// FindScript finds a script by exact slug or case-insensitive name.
func FindScript(scripts []Script, nameOrSlug string) (Script, error) {
	target := strings.ToLower(strings.TrimSpace(nameOrSlug))
	if target == "" {
		return Script{}, fmt.Errorf("script name or slug is required")
	}

	pathRef, pathErr := ParseRepositoryScript(nameOrSlug)
	var exact []Script
	for _, script := range scripts {
		if pathErr == nil && script.ScriptPath == pathRef.ScriptPath && script.IsDev == pathRef.IsDev {
			return script, nil
		}
		if pathErr != nil && script.ScriptPath == nameOrSlug {
			return script, nil
		}
	}
	for _, script := range scripts {
		if strings.ToLower(script.Slug) == target || strings.ToLower(script.Name) == target {
			if !script.DiscoveryOnly {
				return script, nil
			}
			exact = append(exact, script)
		}
	}

	matches := exact
	if len(matches) == 0 {
		matches = SearchScripts(scripts, target)
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		labels := make([]string, 0, len(matches))
		for _, match := range matches {
			label := match.Slug
			if match.DiscoveryOnly {
				label = match.ScriptPath
			}
			labels = append(labels, label)
		}

		return Script{}, fmt.Errorf("script %q is ambiguous; matches: %s", nameOrSlug, strings.Join(labels, ", "))
	}

	return Script{}, fmt.Errorf("script %q not found", nameOrSlug)
}

// InstallScript installs a script on a Proxmox node interactively.
func validateScriptPath(scriptPath string) error {
	for _, c := range scriptPath {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '/' || c == '.' || c == '_' || c == '-') {
			return fmt.Errorf("invalid script path character: %c", c)
		}
	}
	return nil
}

// ParseEnvOverride parses and validates a KEY=VALUE Community Scripts override.
func ParseEnvOverride(raw string) (EnvOverride, error) {
	name, value, ok := strings.Cut(raw, "=")
	if !ok {
		return EnvOverride{}, fmt.Errorf("override must use KEY=VALUE format")
	}

	override := EnvOverride{
		Name:  strings.TrimSpace(name),
		Value: value,
	}
	if err := ValidateEnvOverride(override); err != nil {
		return EnvOverride{}, err
	}

	return override, nil
}

// ValidateEnvOverride validates a Community Scripts var_* override.
func ValidateEnvOverride(override EnvOverride) error {
	if override.Name == "" {
		return fmt.Errorf("override name is required")
	}
	if _, ok := allowedEnvOverrideNames[override.Name]; !ok {
		return fmt.Errorf("unsupported community script override %q", override.Name)
	}
	if strings.ContainsAny(override.Value, "\x00\r\n") {
		return fmt.Errorf("override %q contains unsupported control characters", override.Name)
	}

	return nil
}

// IsSensitiveEnvOverride reports whether an override value should be redacted in output.
func IsSensitiveEnvOverride(name string) bool {
	switch name {
	case "var_pw", "var_github_token", "var_http_proxy", "var_https_proxy", "var_ssh_authorized_key", "var_ssh_authorized_keys":
		return true
	default:
		return false
	}
}

// RedactEnvOverrides returns a copy with sensitive values replaced.
func RedactEnvOverrides(env []EnvOverride) []EnvOverride {
	redacted := make([]EnvOverride, 0, len(env))
	for _, override := range env {
		if IsSensitiveEnvOverride(override.Name) {
			override.Value = "[redacted]"
		}
		redacted = append(redacted, override)
	}

	return redacted
}

// ShellSingleQuote escapes a value for inclusion inside a single-quoted shell string.
func ShellSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", `'"'"'`)
}

// ShellQuote wraps a value in single quotes for POSIX shell usage.
func ShellQuote(s string) string {
	return "'" + ShellSingleQuote(s) + "'"
}

// WrapRemoteCommandWithBash wraps a remote command in /bin/bash -lc.
func WrapRemoteCommandWithBash(cmd string) string {
	return fmt.Sprintf("/bin/bash -lc '%s'", ShellSingleQuote(cmd))
}

func wrapRemoteCommandWithBash(cmd string) string {
	return WrapRemoteCommandWithBash(cmd)
}

// RawRepoForScript returns the raw GitHub repository URL for a script.
func RawRepoForScript(script Script) string {
	if script.IsDev {
		return RawGitHubDevRepo
	}

	return RawGitHubRepo
}

// RawScriptURL returns the direct raw shell script URL.
func RawScriptURL(script Script) string {
	return fmt.Sprintf("%s/%s", RawRepoForScript(script), script.ScriptPath)
}

func rawScriptURL(script Script) string {
	return RawScriptURL(script)
}

// BuildInstallScriptCommandWithEnvAndPreset builds the shell command that runs
// a remote script with var_* overrides and an optional Community Scripts preset.
func BuildInstallScriptCommandWithEnvAndPreset(scriptURL string, env []EnvOverride, preset string) (string, error) {
	// Several upstream scripts print ${IP} after creation. The shared
	// description helper normally sets it, but if that helper misses the
	// assignment, set -u can make an otherwise successful install roll back.
	prefix := "TERM=" + ShellQuote("xterm-256color") + " IP='' "
	for _, override := range env {
		if err := ValidateEnvOverride(override); err != nil {
			return "", err
		}
		name := override.Name
		if name == "var_ssh_authorized_keys" {
			name = "var_ssh_authorized_key"
		}
		prefix += name + "=" + ShellQuote(override.Value) + " "
	}

	bashArgs := ""
	if strings.TrimSpace(preset) != "" {
		if err := ValidateInstallPreset(preset); err != nil {
			return "", err
		}
		prefix += "DISABLE_UPDATE=" + ShellQuote("yes") + " "
		prefix += "PHS_SILENT=" + ShellQuote("1") + " "
		prefix += "mode=" + ShellQuote(preset) + " "
		bashArgs = " -s -- " + ShellQuote(preset)
	}

	prelude := ""
	switch preset {
	case "generated":
		prefix += "var_unattended='yes' "
	case "mydefaults":
		prefix += "var_unattended='yes' "
		prelude = "test -s /usr/local/community-scripts/default.vars || { echo 'Host default.vars is missing or empty' >&2; exit 1; }; "
	default:
		prelude = buildStorageDefaultsPrelude(env)
	}
	return fmt.Sprintf("set -o pipefail && %scurl -fsSL %s | %s/bin/bash%s", prelude, scriptURL, prefix, bashArgs), nil
}

func buildStorageDefaultsPrelude(env []EnvOverride) string {
	var templateStorage, containerStorage string
	for _, override := range env {
		switch override.Name {
		case "var_template_storage":
			templateStorage = override.Value
		case "var_container_storage":
			containerStorage = override.Value
		}
	}

	if templateStorage == "" || containerStorage == "" {
		return ""
	}

	// Upstream first-run defaults bootstrap reads this file before honoring
	// storage env vars. Seed only the storage lines needed for unattended runs,
	// then restore or remove the file when the installer process exits.
	lines := []string{
		"var_template_storage=" + templateStorage,
		"var_container_storage=" + containerStorage,
	}

	return fmt.Sprintf(
		"cs_defaults=/usr/local/community-scripts/default.vars && cs_backup= && "+
			"if [ -f \"$cs_defaults\" ]; then cs_backup=$(mktemp) && cp \"$cs_defaults\" \"$cs_backup\"; fi && "+
			"mkdir -p /usr/local/community-scripts && "+
			"touch \"$cs_defaults\" && "+
			"sed -i '/^[#[:space:]]*var_template_storage=/d;/^[#[:space:]]*var_container_storage=/d' \"$cs_defaults\" && "+
			"printf '%%s\\n' %s %s >> \"$cs_defaults\" && "+
			"trap 'if [ -n \"$cs_backup\" ]; then cp \"$cs_backup\" \"$cs_defaults\"; rm -f \"$cs_backup\"; else rm -f \"$cs_defaults\"; fi' EXIT && ",
		ShellQuote(lines[0]),
		ShellQuote(lines[1]),
	)
}

// BuildRemoteInstallCommandWithMode returns the shell command executed on the
// target node. In non-interactive mode, sudo uses -n so password prompts fail
// immediately instead of blocking automation.
func BuildRemoteInstallCommandWithMode(user string, script Script, env []EnvOverride, preset string, nonInteractive bool) (string, error) {
	if script.DiscoveryOnly {
		return "", fmt.Errorf("cannot install %q: GitHub fallback entries are discovery-only", script.ScriptPath)
	}
	if err := validateScriptPath(script.ScriptPath); err != nil {
		return "", err
	}

	installCmd, err := BuildInstallScriptCommandWithEnvAndPreset(RawScriptURL(script), env, preset)
	if err != nil {
		return "", err
	}

	remoteCmd := installCmd
	if !strings.EqualFold(user, "root") {
		quotedInstallCmd := ShellQuote(installCmd)
		sudoCmd := "sudo"
		if nonInteractive {
			sudoCmd = "sudo -n"
		}
		remoteCmd = fmt.Sprintf("if command -v sudo >/dev/null 2>&1; then %s su - root -c %s; else su - root -c %s; fi", sudoCmd, quotedInstallCmd, quotedInstallCmd)
	}

	return WrapRemoteCommandWithBash(remoteCmd), nil
}

// ValidateInstallPreset validates a Community Scripts menu preset argument.
func ValidateInstallPreset(preset string) error {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "", "1", "default", "2", "advanced", "3", "mydefaults", "userdefaults", "4", "appdefaults", "generated":
		return nil
	default:
		return fmt.Errorf("unsupported community script install preset %q", preset)
	}
}

// UnattendedPreset selects the common preset for host installations. Older
// installer types retain their existing unattended behavior.
func UnattendedPreset(script Script, hostDefaults bool) string {
	if script.Type == "ct" && !script.SupportsGuestInstall() {
		if hostDefaults {
			return "mydefaults"
		}
		return "generated"
	}
	return "default"
}

// ScriptURLExists checks whether the raw install script exists.
func ScriptURLExists(script Script) (bool, error) {
	scriptURL := RawScriptURL(script)
	scriptURL, err := validateMetadataURL(scriptURL)
	if err != nil {
		return false, fmt.Errorf("invalid script URL: %w", err)
	}

	req, err := http.NewRequest(http.MethodHead, scriptURL, nil)
	if err != nil {
		return false, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Add("User-Agent", "pvetui")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("failed to verify script URL: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("unexpected script URL status: %s", resp.Status)
	}

	return true, nil
}

// BuildRemoteInstallInLXCCommandWithEnv returns the shell command executed on a
// Proxmox node to run a Community Scripts addon inside an existing LXC with
// optional environment overrides.
func BuildRemoteInstallInLXCCommandWithEnv(user string, vmid int, script Script, env []EnvOverride, preset string, nonInteractive bool) (string, error) {
	if script.DiscoveryOnly {
		return "", fmt.Errorf("cannot install %q: GitHub fallback entries are discovery-only", script.ScriptPath)
	}
	if err := validateScriptPath(script.ScriptPath); err != nil {
		return "", err
	}
	if vmid <= 0 {
		return "", fmt.Errorf("vmid must be positive")
	}

	innerCmd, err := BuildInstallScriptCommandWithEnvAndPreset(rawScriptURL(script), env, preset)
	if err != nil {
		return "", err
	}
	pctCmd := fmt.Sprintf("pct exec %d -- /bin/bash -lc %s", vmid, ShellQuote(innerCmd))
	if !strings.EqualFold(user, "root") {
		if nonInteractive {
			pctCmd = "sudo -n " + pctCmd
		} else {
			pctCmd = "sudo " + pctCmd
		}
	}
	return wrapRemoteCommandWithBash(pctCmd), nil
}
