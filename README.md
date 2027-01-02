<h1 align="center">pvetui</h1>
<p align="center">
  <strong>A Terminal User Interface For Proxmox Virtual Environment</strong>
</p>

<p align="center">
  <a href="#-features">Features</a> •
  <a href="#-screenshots">Screenshots</a> •
  <a href="#-installation">Installation</a> •
  <a href="#-configuration">Configuration</a> •
  <a href="#-usage">Usage</a> •
  <a href="#-cli-subcommands">CLI</a> •
  <a href="#-theming">Theming</a> •
  <a href="#-vnc-console-access">VNC Console</a> •
  <a href="#-support-pvetui">Support</a>
</p>

<!-- Badges -->
<p align="center">
  <img src="https://img.shields.io/github/v/release/devnullvoid/pvetui" alt="GitHub release">
  <img src="https://img.shields.io/github/license/devnullvoid/pvetui" alt="License">
  <img src="https://img.shields.io/github/go-mod/go-version/devnullvoid/pvetui" alt="Go Version">
  <img src="https://img.shields.io/github/actions/workflow/status/devnullvoid/pvetui/ci.yml?branch=master" alt="Build Status">
  <img src="https://img.shields.io/github/downloads/devnullvoid/pvetui/total" alt="Total Downloads">
  <a href="https://deepwiki.com/devnullvoid/pvetui"><img src="https://deepwiki.com/badge.svg" alt="Ask DeepWiki"></a>
</p>

<!-- Demo Video -->
<https://github.com/user-attachments/assets/c8e1183a-7204-47ac-9a15-e39ba8e275ef>

## 🚀 Features

- **Lightning Fast**: Intelligent caching for responsive performance
- **Complete Management**: VMs, containers, nodes, and cluster resources
- **Multi-Profile Support**: Manage multiple Proxmox connections with profile switching
- **Automatic Migration**: Legacy configs seamlessly migrate to modern profile-based format
- **Secure Authentication**: API tokens or password-based auth with automatic renewal
- **Integrated Shells**: SSH directly to nodes, VMs, and containers
- **VNC Console Access**: Embedded noVNC client with automatic authentication
- **Plugin System**: Opt-in extensions including the Community Scripts installer; enable via Manage Plugins dialog or config file
- **Modern Interface**: Vim-style navigation with customizable key bindings
- **Flexible Theming**: Automatic adaptation to terminal emulator color schemes
- **Comprehensive Documentation**: Detailed guides for configuration, theming, and development
- **Proxmox API Browser**: Interactive Proxmox VE API reference at [devnullvoid.github.io/pvetui-openapi](https://devnullvoid.github.io/pvetui-openapi/)
- **Group Mode (multi-cluster)**: Combine multiple Proxmox profiles into one unified view with routed actions per cluster
- **CLI Subcommands**: Use `pvetui` non-interactively from scripts or AI agent workflows — list/show nodes, guests, and tasks; create and migrate VMs/LXCs; manage storage content, download templates and OCI images, and restore backups

## 📸 Screenshots

<p align="center">
  <img src="docs/screenshot-nodes.png" alt="Node Management" width="800"><br>
  <em>Node Management - Real-time cluster monitoring and control</em>
</p>

<p align="center">
  <img src="docs/screenshot-guests.png" alt="Guest Management" width="800"><br>
  <em>Guest Management - VM and container operations</em>
</p>

**📸 See [docs/SCREENSHOTS.md](docs/SCREENSHOTS.md) for a complete showcase of all available screenshots and interface features**

## 📦 Installation

### Quick Start

### **Install via Go** (Go 1.24+)

> **Recommended for Go users**: pvetui now supports one-command install using Go modules!

```bash
go install github.com/devnullvoid/pvetui/cmd/pvetui@latest
```

**From Pre-compiled Binaries:**

1. Download from [Releases](https://github.com/devnullvoid/pvetui/releases)
2. Extract and run: `./pvetui`

**Linux DEB/RPM Packages:**

Prebuilt `.deb` and `.rpm` packages are published with each GitHub release. Download the package for your architecture from [Releases](https://github.com/devnullvoid/pvetui/releases), then install it with your system package manager:

```bash
# Debian/Ubuntu
sudo apt install ./pvetui_*_linux_amd64.deb

# Fedora/RHEL/openSUSE
sudo dnf install ./pvetui_*_linux_amd64.rpm
```

**Linux Package Repository (Cloudsmith):**

```bash
# Debian/Ubuntu
curl -sLf 'https://dl.cloudsmith.io/public/devnullvoid/pvetui/cfg/setup/bash.deb.sh' | sudo bash
sudo apt update
sudo apt install pvetui

# Fedora/RHEL/openSUSE
curl -sLf 'https://dl.cloudsmith.io/public/devnullvoid/pvetui/cfg/setup/bash.rpm.sh' | sudo bash
sudo dnf install pvetui
```

[![OSS hosting by Cloudsmith](https://img.shields.io/badge/OSS%20hosting%20by-cloudsmith-blue?logo=cloudsmith&style=flat-square)](https://cloudsmith.com)

Package repository hosting is graciously provided by [Cloudsmith](https://cloudsmith.com) as free hosting for open-source projects.

> **macOS Users**: You may encounter Gatekeeper warnings with pre-compiled binaries. See [Troubleshooting Guide](docs/TROUBLESHOOTING.md#-macos-issues) for solutions including bypassing the warning or building from source.

### Package Managers

**Arch Linux (AUR):**
[![pvetui-bin on AUR](https://img.shields.io/aur/version/pvetui-bin?label=pvetui-bin)](https://aur.archlinux.org/packages/pvetui-git/)
[![pvetui on AUR](https://img.shields.io/aur/version/pvetui?label=pvetui)](https://aur.archlinux.org/packages/pvetui/)
[![pvetui-git on AUR](https://img.shields.io/aur/version/pvetui-git?label=pvetui-git)](https://aur.archlinux.org/packages/pvetui-git/)

```bash
# Binary package (recommended)
yay -S pvetui-bin

# Build release package from source
yay -S pvetui

# OR build from source
yay -S pvetui-git
```

**macOS (Homebrew Cask):**

```bash
# Install directly from the tap (brew will auto-clone devnullvoid/homebrew-pvetui)
brew install --cask devnullvoid/pvetui/pvetui
```

**Windows (Scoop):**

```bash
# Add the bucket
scoop bucket add pvetui https://github.com/devnullvoid/scoop-pvetui

# Install pvetui
scoop install pvetui
```

**Windows (WinGet):**

```powershell
winget install --id devnullvoid.pvetui --exact --source winget
```

If the package does not appear yet, refresh the source index with `winget source update`.
The package is a Windows x64 portable ZIP; see the
[WinGet packaging and Windows test guide](docs/WINGET.md) for local validation,
installation, upgrade, and uninstall checks. Track packaging follow-ups in
[#170](https://github.com/devnullvoid/pvetui/issues/170).

**From Source:**

```bash
git clone https://github.com/devnullvoid/pvetui.git
cd pvetui
make install  # Build and install from source
# or: make install-go  # Install via Go toolchain
```

**Nix (From Source):**

```bash
nix run github:devnullvoid/pvetui -- --version
# From a local checkout:
nix build
nix develop
```

The flake pins the 26.05 stable package set, retaining Intel macOS support, and
uses Go 1.26 for builds and development.
After changing Go dependencies or the pinned package set, run
`bash scripts/update-nix-hash.sh` to update `vendorHash` and verify the build.
Use `bash scripts/update-nix-hash.sh --check` for validation without modifying it.
Commit the verified hash with the dependency changes; fork PRs must provide their
own hash updates because CI does not write to forks.

For same-repository updates, CI can commit a verified hash automatically and
dispatch the normal test, lint, and platform builds on the updated branch. The
exact hash commit receives a `Nix / Verified hash` status linking to its build.
It also receives a pending `CI / Final commit` status, resolved only after the
dispatched tests, lint, and platform builds finish; this remains visible even
when GitHub omits dispatched job checks from the PR summary.
This uses only `GITHUB_TOKEN`, with no additional repository secrets. The CI
workflow's `workflow_dispatch` trigger must also be present on `master` (GitHub's
default-branch requirement). Fork PRs remain validation-only.

## 🔧 Configuration

### First Run & Interactive Config Wizard

- On first run, the app will offer to create and edit a config file in a user-friendly TUI wizard
- Launch the wizard anytime with `--config-wizard`
- Create and manage multiple connection profiles with validation
- Edit, validate, and save your config (supports SOPS-encrypted files)
- Only one authentication method (password or token) per profile is allowed
- All errors and confirmations are shown in clear, interactive modals

### Configuration Format

pvetui uses a modern multi-profile configuration format that supports multiple Proxmox connections:

```yaml
profiles:
  default:
    addr: "https://your-proxmox-host:8006"
    user: "your-user"
    realm: "pam"
    # Choose one authentication method:
    password: "your-password"           # Method 1: Password auth
    # OR
    token_id: "your-token-id"          # Method 2: API token (recommended)
    token_secret: "your-secret"
    insecure: false
    ssh_user: "your-ssh-user"
    vm_ssh_user: "vm-login-user"       # Optional: overrides ssh_user for QEMU VM shells
    ssh_keyfile: "~/.ssh/id_ed25519"   # Optional: SSH private key (defaults to SSH agent / standard paths)
    vm_ssh_keyfile: "~/.ssh/id_vm"     # Optional: key for QEMU VM shells (defaults to ssh_keyfile)
    ssh_jump_host:                     # Optional: configure a bastion host for SSH
      addr: "jump.example.com"
      user: "jumpuser"
      keyfile: "/path/to/jump.key"
      port: 2222
    groups:
      - all-servers

  work:
    addr: "https://work-proxmox:8006"
    user: "workuser"
    token_id: "worktoken"
    token_secret: "worksecret"
    realm: "pam"
    insecure: false
    ssh_user: "workuser"
    vm_ssh_user: "work-vm-user"
    ssh_jump_host:
      addr: "work-jump.example.com"
      port: 2222
    groups:
      - all-servers

default_profile: "all-servers" # Can be a profile name or a group name
# Optional per-group behavior:
group_settings:
  all-servers:
    mode: aggregate  # default: combine all member profiles
  prod-ha:
    mode: cluster    # connect to one healthy profile with automatic failover
debug: false
show_icons: true # Controls decorative TUI and startup/status message emoji prefixes
confirm_quit: true # Set false to quit immediately, including with active VNC sessions
startup_page: nodes # nodes, guests, tasks, or storage; override with --startup-page
quiet_startup: false # Hide routine startup/status banners
auto_refresh:
  enabled: false # Enable automatic refresh on startup
  interval: 10 # Seconds between refreshes; minimum 5
```

`vm_ssh_user` is optional; when omitted, pvetui reuses `ssh_user`. Set it if your Proxmox host SSH account differs from the accounts you use to log into QEMU guests so VM shells work without duplicating profiles. `ssh_keyfile` is optional; when configured, pvetui uses that explicit key before SSH agent or default key paths. When omitted, pvetui uses the running SSH agent (`SSH_AUTH_SOCK`) if available, then falls back to `~/.ssh/id_ed25519`, `~/.ssh/id_rsa`, and `~/.ssh/id_ecdsa`. `vm_ssh_keyfile` follows the same logic and falls back to `ssh_keyfile`. `ssh_jump_host` is optional and lets you route SSH connections through a bastion host when your Proxmox nodes or VMs are not directly reachable.

Guest tags can be edited from the VM/LXC **Edit Configuration** form using a semicolon-separated list (for example: `prod;monitoring;db`).

These TUI preferences are global and apply to both individual profiles and groups. For example, `pvetui --startup-page guests` opens the Guests view. `quiet_startup: true` hides routine terminal startup messages while keeping errors, warnings, and interactive prompts visible; debug logging still goes to the log file. Auto-refresh pauses during loading and pending operations, and the footer shows the countdown for the configured interval.

You can also edit these preferences in **Global Menu > Application Settings**. Startup view, quiet startup, and auto-refresh on startup apply on the next launch. Quit confirmation changes apply immediately; a changed refresh interval takes effect at the next countdown reset. The auto-refresh hotkey still controls the current session independently of the saved startup preference.

### Plugins

pvetui loads optional features from separately installed plugin packages. Install the packages for your OS and architecture, then enable the plugin IDs you want to use. Existing enablement settings carry over after you install the corresponding packages. First-party plugin source, ZIPs, offline bundles, and their checksum file live in [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins). See the [plugin installation and upgrade guide](docs/PLUGINS.md#installing-and-upgrading-plugins).

#### External Guest Insights

See the [external plugin API guide](docs/EXTERNAL_PLUGIN_API.md) to build or package a plugin.

External plugins declare their actions and text inputs in a manifest. They can stream progress, request scoped host inventory, and return tables for pvetui to display. To try the Guest Insights reference plugin from a [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins) source checkout:

1. Create `plugins/guest-insights` under the default pvetui configuration directory (`${XDG_CONFIG_HOME:-~/.config}/pvetui` on Linux and macOS, `%APPDATA%\pvetui` on Windows).
2. Copy `cmd/pvetui-guest-insights/manifest.json` there. Build with `go build -o /path/to/plugins/guest-insights/pvetui-plugin-guest-insights ./cmd/pvetui-guest-insights` from that checkout. Use `pvetui-plugin-guest-insights.exe` on Windows.
3. Enable `guest-insights` under `plugins.enabled`. Use the node menu in the TUI or run `pvetui plugin run guest-insights list --node NODE`. Run `pvetui plugin list` to inspect installed manifests.

Guest Insights requires the external package. Use `guest-insights` in `plugins.enabled`. Replace the old `demo-guest-list` entry if present. In the node menu, press `I` to open Guest Insights. The report starts with running guests. Press `a` to include stopped guests or `r` to refresh metrics. The Agent column shows QEMU guest-agent status and uses N/A for LXC. Sort directly with `n` (name), `c` (CPU), `m` (memory), `u` (uptime), or `i` (ID). Uptime is displayed as days, hours, and minutes. In external reports, press `/` to filter, `s` to move the sort to the next column, `S` to reverse the sort, and Enter on a guest-linked row to open that guest. Pass an initial search from the CLI with `--set search=VALUE`. Plugin progress is written to stderr so JSON output can be piped to another command. Installed native plugins run with your local user's privileges.

#### External Command Runner

Install and enable `command-runner` to add **Run Command** to the node and guest context menus. [Command Runner guide](docs/PLUGINS.md#command-runner-plugin)

#### External Ansible Toolkit and Community Scripts

Install the packages with `make install-plugins` from a [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins) checkout.
Ansible Toolkit keeps the `ansible` ID and the `A` shortcut in Global Actions.
Community Scripts keeps the `community-scripts` ID, context menu entries, and
CLI commands. See the [plugin guide](docs/PLUGINS.md).

#### Enabling Plugins

**Manage Plugins dialog**

1. Press `Ctrl+g` to open Global Actions.
2. Select **Manage Plugins → Enable or Disable Plugins**.
3. Highlight an installed package and press `Space` to toggle it.
4. Press `s` to save, then restart pvetui to load the enabled packages.

**Configuration file**

Add plugin IDs to your config file:

```yaml
plugins:
  enabled:
    - "ansible"
    - "community-scripts"
    - "command-runner"
    - "guest-insights"     # Guest Insights plugin
```

The Ansible plugin defaults to pvetui's generated inventory. Choose
`community_proxmox` under **General Settings** to generate a temporary
`.proxmox.yml` source for the `community.proxmox.proxmox` inventory plugin. pvetui
derives non-secret connection fields (`url`, `user`, `token_id`) and password/token
secret environment variables from the active profile when possible, so saved
community inventory files can be reused outside pvetui without writing Proxmox
secrets into them.

Generated YAML and INI inventories define each host's variables once and use
aliases for group membership. Guest tags produce groups such as `tag_prod`; use
`--limit tag_prod` in Ansible or enter `tag_prod` as the direct bootstrap limit.
Tag names preserve case. Hyphens become underscores (`web-api` becomes
`tag_web_api`). Tags starting with punctuation or containing characters other
than ASCII letters, digits, and hyphens use a separate `tag__` prefix followed
by the tag's hex bytes, so distinct tags never share a group.
Literal IP address tags remain in `pvetui_tags` but don't create groups.

**📖 For plugin development and advanced details, see [docs/PLUGINS.md](docs/PLUGINS.md)**

### Profile Management

The built-in profile manager allows you to:

- **Switch between profiles** (e.g., home, work, development)
- **Add new profiles** with different Proxmox connections
- **Edit existing profiles** with validation
- **Delete profiles** with confirmation
- **Set default profile** for automatic connection

Access the profile manager through the global menu.

### Group Mode (multi-cluster)

Combine several profiles into a named group to see a unified cluster view (CPU/mem/storage/tasks/guests). Actions are routed to each guest’s source profile/cluster; migration targets are limited to the VM’s own cluster.

Launch directly into a group:

```bash
pvetui --profile="my-group"
```

Notes:

- Group names must not conflict with profile names (validation enforced).
- Refreshes fetch fresh data from all member profiles; pending states are tracked per source profile.
- Migrations stay within the VM’s original cluster; groups of standalone nodes will show “No other online nodes available.”

#### Group Modes

Groups support two operating modes via `group_settings`:

- `aggregate` (default): combines resources from all profiles in the group.
- `cluster`: active/passive behavior for HA-style setups. pvetui connects through one healthy profile at a time and fails over automatically.

Example:

```yaml
group_settings:
  all-servers:
    mode: aggregate
  prod-ha:
    mode: cluster
```

### API Token Setup (Recommended)

1. In Proxmox web interface: **Datacenter → Permissions → API Tokens**
2. Click **Add** → Set user (e.g., `root`) → Enter token ID
3. Copy the generated **Token ID** and **Secret** to your config

> Note: Proxmox displays the Token ID in the form `user@realm!tokenid` (for example: `root@pam!mytoken`). When configuring pvetui, split those parts into separate fields:

```yaml
profiles:
  default:
    addr: "https://your-proxmox-host:8006"
    user: "root"          # from user@realm!tokenid → user
    realm: "pam"          # from user@realm!tokenid → realm
    token_id: "mytoken"   # from user@realm!tokenid → tokenid
    token_secret: "YOUR_SECRET"
```

### Encrypted Configuration

Supports [SOPS](https://github.com/getsops/sops) encrypted config files. Point to an encrypted YAML file with `--config` and it will decrypt automatically.

Not using SOPS yet? pvetui now auto-detects cleartext `password` and `token_secret` values in plain YAML configs and rewrites the file with encrypted blobs (while updating the running config) as soon as you connect successfully. That keeps legacy configs safe without forcing you to adopt a new workflow.

**📖 For detailed configuration options, key bindings, theming, and advanced features, see [docs/CONFIGURATION.md](docs/CONFIGURATION.md)**

**📚 Complete documentation is available in the [docs/](docs/) folder**

## 🔌 Usage

```bash
# Auto-detects config at ~/.config/pvetui/config.yml
./pvetui

# Or specify custom config
./pvetui --config /path/to/config.yml
```

Default paths:

- Linux/macOS config: `~/.config/pvetui/config.yml`
- Linux/macOS cache: `~/.cache/pvetui`
- Windows config: `%APPDATA%/pvetui/config.yml`
- Windows cache: `%LOCALAPPDATA%/pvetui`

Windows legacy fallback:

- Existing `~/.config/pvetui/config.yml` is still auto-detected.
- Existing `~/.cache/pvetui` is still used if the newer `%LOCALAPPDATA%/pvetui` path does not exist.

### Command Line Options

| Flag | Short | Environment Variable | Description |
|------|-------|----------------------|-------------|
| `--config` | `-c` | n/a | Path to YAML config file |
| `--output` | `-o` | `PVETUI_CLI_DEFAULT_OUTPUT` | CLI subcommand output format: `json` or `table`; overrides `cli.default_output` |
| `--profile` | `-p` | n/a | Connection profile to use (overrides default_profile) |
| `--no-cache` | `-n` | n/a | Disable caching |
| `--version` | `-v` | n/a | Show version information |
| `--config-wizard` | `-w` | n/a | Launch interactive config wizard and exit |
| `--list-profiles` | | n/a | List available connection profiles/groups and exit |
| `--addr` | | `PVETUI_ADDR` | Proxmox API URL |
| `--user` | | `PVETUI_USER` | Proxmox username |
| `--password` | | `PVETUI_PASSWORD` | Proxmox password |
| `--token-id` | | `PVETUI_TOKEN_ID` | Proxmox API token ID |
| `--token-secret` | | `PVETUI_TOKEN_SECRET` | Proxmox API token secret |
| `--realm` | | `PVETUI_REALM` | Proxmox realm |
| `--insecure` | | `PVETUI_INSECURE` | Skip TLS verification |
| `--api-path` | | `PVETUI_API_PATH` | Proxmox API path |
| `--ssh-user` | | `PVETUI_SSH_USER` | SSH username |
| `--vm-ssh-user` | | `PVETUI_VM_SSH_USER` | QEMU VM SSH username (defaults to ssh-user) |
| `--ssh-keyfile` | | `PVETUI_SSH_KEYFILE` | SSH private key file (used before SSH agent / standard paths) |
| `--vm-ssh-keyfile` | | `PVETUI_VM_SSH_KEYFILE` | SSH private key for QEMU VM connections (defaults to ssh-keyfile) |
| `--ssh-jumphost-addr` | | `PVETUI_SSH_JUMPHOST_ADDR` | SSH jump host address |
| `--ssh-jumphost-user` | | `PVETUI_SSH_JUMPHOST_USER` | SSH jump host user |
| `--ssh-jumphost-keyfile` | | `PVETUI_SSH_JUMPHOST_KEYFILE` | SSH jump host identity file |
| `--ssh-jumphost-port` | | `PVETUI_SSH_JUMPHOST_PORT` | SSH jump host port |
| `--debug` | | `PVETUI_DEBUG` | Enable debug logging |
| `--cache-dir` | | `PVETUI_CACHE_DIR` | Cache directory path |
| `--age-dir` | | `PVETUI_AGE_DIR` | Age key directory path |
| `--show-icons` | | `PVETUI_SHOW_ICONS` | Show decorative icons/emojis in UI and startup/status messages |

**Environment Variables**: All flags can also be set via environment variables with `PVETUI_` prefix (e.g., `PVETUI_ADDR`, `PVETUI_USER`).

### Key Bindings

| Key | Action | Key | Action |
|-----|--------|-----|--------|
| `h j k l` | Navigate | `Alt+1/2/3` | Switch views |
| `Enter` | Select | `[ ]` | Previous/Next view |
| `s` | SSH Shell | `v` | VNC Console |
| `m` | Context Menu | `g` | Global Menu |
| `/` | Search | `a` | Auto-refresh |
| `?` | Help | `q` | Quit |

Customize keys via the `key_bindings` section in your config. This includes task-panel controls (`tasks_toggle_queue`, `task_stop_cancel`) in addition to global navigation/actions. See [docs/CONFIGURATION.md#key-bindings](docs/CONFIGURATION.md#key-bindings) for all options (including macOS `Opt` key support).

## 🖥️ CLI Subcommands

> **AI Agent / Claude Code skill available:** `npx skills add github:devnullvoid/pvetui` — installs the [`pvetui-cli` skill](skills/pvetui-cli/SKILL.md) so agents know how to use these commands.

`pvetui` doubles as a non-interactive CLI tool. Running any subcommand skips the TUI entirely, making it easy to use in shell scripts, cron jobs, and AI agent workflows.

All subcommands share the same config file, `--profile` selection, and group/aggregate profile support as the TUI. Output defaults to JSON (stdout); set `cli.default_output: table` in config or `PVETUI_CLI_DEFAULT_OUTPUT=table` for a human-readable default. Pass `--output json` or `--output table` to override the configured default per command. Errors are written as JSON to stderr and the process exits non-zero on failure.

### Nodes

```bash
# List all cluster nodes
pvetui nodes list
pvetui nodes list --output table

# Show a specific node
pvetui nodes show pve01
```

### Guests (VMs and Containers)

```bash
# List all guests
pvetui guests list
pvetui guests list --output table

# Filter by node, status, or type
pvetui guests list --node pve01 --status running --type qemu
pvetui guests list --node pve01 --cluster-scan --status running  # force enriched cluster scan

# Show a specific guest
pvetui guests show 100
pvetui guests show 100 --node pve01 --type lxc

# Lifecycle operations (returns UPID)
pvetui guests start 100
pvetui guests shutdown 100   # graceful ACPI shutdown
pvetui guests stop 100       # force power-off
pvetui guests restart 100
pvetui guests start 100 --node pve01 --type qemu       # direct target when discovery is slow
pvetui guests shutdown 200 --node pve01 --type lxc     # direct target for LXC lifecycle
pvetui guests delete 100     # permanently delete (guest must be stopped)
pvetui guests delete 100 --purge   # also remove from backup/replication jobs

# Resize guest storage
pvetui guests resize 200 rootfs +10G      # grow an LXC rootfs by 10 GiB
pvetui guests resize 100 scsi0 +50G       # grow a QEMU disk
pvetui guests resize 200 rootfs +10G --node pve01 --type lxc

# Execute a command in a QEMU VM via the guest agent (no SSH to the guest needed)
pvetui guests exec 100 "uptime"
# Execute a command in an LXC container via pct exec over SSH to the node
pvetui guests exec 200 "df -h" --timeout 60s
pvetui guests exec 200 "df -h" --node pve01 --type lxc --timeout 60s

# Open an interactive shell (node SSH or container/VM shell)
pvetui nodes shell pve01
pvetui guests shell 100
pvetui guests shell docker-test
pvetui guests show docker-test --node mars
pvetui guests resize docker-test rootfs +10G

# Create a VM (auto-assigns VMID if omitted)
pvetui guests create vm --node pve01 --name myvm --disk-storage local-zfs --disk-size 32
pvetui guests create vm --node pve01 --name myvm --disk-storage local-zfs --disk-size 32 \
  --memory 4096 --cores 4 --iso local:iso/debian-12.iso --start

# Create an LXC container (accepts package name or full template filename)
pvetui guests create lxc --node pve01 --hostname myct --rootfs-storage local-zfs \
  --template debian-12-standard
pvetui guests create lxc --node pve01 --hostname myct --rootfs-storage local-zfs \
  --template debian-12-standard --memory 1024 --swap 512 --start

# Create an LXC from an already pulled OCI image with a managed data mount
pvetui guests create lxc --node pve01 --hostname myapp --rootfs-storage local-lvm \
  --template local:vztmpl/myapp.tar --mount local-lvm:2:/data:backup \
  --env APP_MODE=production --start

# Migrate a guest to another node (mode selected automatically)
pvetui guests migrate 100 pve02
pvetui guests migrate 100 pve02 --offline --target-storage shared-ssd
pvetui guests migrate 200 pve02 --target-storage shared-ssd
pvetui guests migrate 100 pve02 --wait-timeout 2h
pvetui guests migrate 100 pve02 --no-wait   # return UPID immediately
```

Repeat `--mount STORAGE:SIZE_GIB:/PATH[:backup]` for multiple managed volumes.
Mounts persist across restarts, not automatically across guest deletion or replacement.
Repeat `--env NAME=VALUE` for non-secret overrides, or use `--entrypoint 'COMMAND ARGS'`
to replace the image startup command. These options require node support for the
native runtime settings and cannot be combined with `--no-wait`.

`exec` automatically wraps commands in `/bin/sh -c` on Linux guests and `powershell.exe` on Windows guests. The guest must be running with the QEMU guest agent active.

Commands that produce Proxmox tasks (`create`, `migrate`, `resize`) block until completion by default. Pass `--no-wait` to return the task UPID immediately.

Guest commands accept either a numeric ID or an exact, case-sensitive guest name. Numeric arguments always mean IDs. Duplicate names are rejected with matching IDs, nodes, and profiles; use `--profile`, `--node`, or an ID to select the intended guest. With a name and `--node`, pvetui uses node-local inventory and infers the guest type unless `--type` is explicitly provided. Name lookup across aggregate groups requires complete inventory; narrow the scope when a profile is unavailable. Existing numeric `--node` / `--type` lifecycle and resize targeting still skips guest discovery.

Community Scripts tools also accept names with `--guest`, for example `pvetui community-scripts plan dockge --guest docker-test`.

For emergency node drains, use `guests list --node <node> --status running` to avoid full cluster guest discovery, migrate critical guests first, then use direct targeting (`--node <node> --type qemu|lxc`) for show/exec/lifecycle/resize operations when the guest's node and type are already known. Pass `--cluster-scan` to `guests list --node` when you explicitly want the older cluster-wide enriched inventory path. `guests migrate --target-storage <storage>` asks Proxmox to place migrated disks or LXC rootfs volumes on a target storage when the migration mode supports it; shared storage can still remain shared by Proxmox design.

### LXC Stacks

Use `pvetui stacks` to plan and manage unprivileged LXCs on one Proxmox
node. A YAML manifest can mix OCI images, native Proxmox templates, and
unattended installers from the opt-in Community Scripts plugin.

```bash
pvetui --profile pve2 stacks plan stack.yaml --output table
pvetui --profile pve2 stacks up stack.yaml --yes
pvetui --profile pve2 stacks ls --node pve2 --output table
pvetui --profile pve2 stacks down stack.yaml --output table
```

Choose a single profile and unused VMIDs before deploying. `down` previews
by default. Use `stacks stop <file> --yes` to stop guests without removing
anything. Confirmed teardown deletes root disks; managed data requires an
explicit choice to destroy it or retain it on a separate LXC.
See the [stack guide](docs/OCI_STACKS.md) and
[example manifests](examples/stacks/) for networking, retention, and restore.

### Storage

```bash
# List storages (all nodes, or filter to one)
pvetui storage list
pvetui storage list --node pve01 --output table

# Show a specific storage
pvetui storage show pve01 local-zfs

# List content in a storage (optional type filter: iso, vztmpl, backup, images)
pvetui storage content list pve01 local
pvetui storage content list pve01 local --type iso

# Delete a content item
pvetui storage content delete pve01 local local:iso/old-image.iso

# Download an ISO from a URL
pvetui storage download url pve01 local https://example.com/debian-12.iso

# Download an appliance template (package name or full filename)
pvetui storage download template pve01 local debian-12-standard
pvetui storage download template pve01 local debian-12-standard_12.7-1_amd64.tar.zst

# Pull an OCI image
pvetui storage download oci pve01 local registry.example.com/myimage:latest

# Restore a guest from a vzdump backup (dry-run without --confirm)
pvetui storage restore pve01 local local:backup/vzdump-qemu-100-2024.tar.zst 100
pvetui storage restore pve01 local local:backup/vzdump-qemu-100-2024.tar.zst 100 --confirm
```

### Community Scripts

The `community-scripts` plugin also exposes CLI commands when it is enabled in `plugins.enabled`.

pvetui uses the Community Scripts public index for CLI search/show, TUI browsing, and name-based installs. The index supplies names, types, and disabled/deleted status. The TUI details page and CLI `show` fetch descriptions and links on demand when the upstream detail endpoint is available. If it is unavailable, pvetui falls back to the public ProxmoxVE GitHub file index. In the TUI, select an entry in the browser or choose **Install by path**. In the CLI, give the relative script path, for example `pvetui community-scripts install ct/ubuntu --node pve01`. The `.sh` suffix is optional. CLI path installs support `--yes` when the upstream installer supports unattended mode. Paths use ProxmoxVE by default; use `dev:` to explicitly select DevScripts. For stacks, use an LXC installer path such as `community_script: ct/alpine.sh`, or a `dev:ct/` path for a DevScripts installer. pvetui checks that the script file exists on GitHub before connecting. It does not check whether the Community Scripts catalog marks the script as disabled or deleted.

```bash
# Search available Proxmox Community Scripts
pvetui community-scripts search nextcloud
pvetui community-scripts search docker --output table

# Show metadata and install command details
pvetui community-scripts show nextcloud
pvetui community-scripts show nextcloud --output table

# Preview an unattended deployment command
pvetui community-scripts plan grafana --node pve01 --yes \
  --set var_hostname=grafana --set var_cpu=2 --set var_ram=2048 \
  --set var_container_storage=local-lvm --set var_template_storage=local

# Install on a selected Proxmox node over SSH
pvetui community-scripts install nextcloud --node pve01

# Install a tools/addon script inside an existing LXC
pvetui community-scripts install dockge --guest 200
pvetui community-scripts plan dockge --guest 200 --output table

# Deploy with Community Scripts var_* overrides and no interactive TTY
pvetui community-scripts deploy grafana --node pve01 --yes \
  --set var_hostname=grafana --set var_brg=vmbr0 --set var_net=dhcp \
  --set var_cpu=2 --set var_ram=2048 --set var_disk=8 \
  --set var_ssh=yes --set 'var_tags=monitoring;grafana' \
  --set var_container_storage=local-lvm --set var_template_storage=local
```

`install`/`deploy` resolves SSH settings from the node source profile, the active profile, or global `ssh_user` settings. Use `--node` for scripts that create resources from, or modify, a Proxmox node. Use `--guest <vmid>` for `tools/addon` scripts such as Dockge, Coolify, or Komodo that are intended to run inside an existing LXC; pvetui resolves the guest's node and runs the installer through `pct exec`. Upstream installer output is streamed to stderr so stdout can still contain the final JSON/table result. `search`/`show` output includes a derived `target` field: `node-create`, `node`, `node-or-guest`, or `unknown`.

`--set` accepts supported Community Scripts overrides such as `var_ssh`, `var_ssh_authorized_keys`, and `var_vlan`. For unattended LXC deploys, specify `var_container_storage` and `var_template_storage` to avoid the storage picker. `--yes` runs LXC installers in upstream generated mode without a TTY. Add `--host-defaults` to read an existing `default.vars` instead; explicit overrides take precedence. Omit `--yes` for an interactive install. See the [upstream unattended deployment guide](https://community-scripts.org/docs/guides/unattended_deployments) for script-specific prompts.

The upstream [configuration reference](https://community-scripts.org/docs/guides/configuration_reference) lists variable values, and the [defaults and install modes guide](https://community-scripts.org/docs/guides/defaults_system_guide) explains host versus per-app defaults.

To reuse settings for new Community Scripts LXCs, install and enable the external plugin, then open **Community Scripts Defaults** from the global menu and select a connection profile. Settings are saved in plugin storage. Existing values from the legacy YAML fields below are imported on first use:

```yaml
profiles:
  default:
    community_script_defaults:
      vlan: 10
      bridge: vmbr0
      ipv4: dhcp
      ipv6: auto
      # dns_servers: "192.0.2.53,2001:db8::53"
      # search_domain: example.test
      ssh: true
      ssh_public_key_file: ~/.ssh/id_ed25519.pub
      # template_storage: local
      # container_storage: local-lvm
```

The TUI shows the settings in script details and offers **Install with profile defaults**. This uses upstream Default Install with a terminal so you can choose storage when it is not preset. The ordinary **Install** button still opens the upstream menu. The public key file is for guest root login, not for connecting to the Proxmox node.

CLI `plan` and `install` use the selected node's profile defaults for new LXC installs; explicit `--set` values win. Without `--yes`, configured defaults select upstream Default Install and allow storage prompts. With `--yes`, specify both pools in the profile or via `--set` to avoid prompts. Use `--ignore-profile-defaults` for the old behavior, or `--host-defaults` with `--yes` to use the node's defaults instead. Stacks, VM scripts, and tools for hosts or existing guests are unchanged.

If `ssh_user` is not `root`, Community Scripts installs need privilege escalation because upstream installers create guests and modify node files. pvetui runs the installer through `sudo su - root -c ...` (`sudo -n` when `--yes` is used). To allow unattended installs without a sudo password prompt, add a sudoers drop-in on each Proxmox node, adjusting `youruser` and the `su` path reported by `command -v su`:

```sudoers
Cmnd_Alias PVETUI_COMMUNITY_SCRIPTS = /usr/bin/su - root -c *, /bin/su - root -c *
youruser ALL=(root) NOPASSWD: PVETUI_COMMUNITY_SCRIPTS
```

This grants the configured SSH user broad root command execution through `su - root -c`, which is effectively what Community Scripts installation requires. Use a dedicated automation account and SSH key, or connect as `root` if you do not want to manage sudoers rules.

### Node Overview

`pvetui --profile default nodes overview --output table` compares node CPU utilization, estimated free RAM (reported total minus used), and running/total VM and LXC counts. Use `--sort ram` (default), `--sort cpu`, or `--sort guests`. Offline nodes sort last, templates are excluded, and unavailable values appear as `-` in tables or `null` in JSON. Counts reflect the inventory visible to the API credentials. Check storage and network compatibility separately before deploying.

### Tasks

```bash
# List recent cluster tasks (default: last 20)
pvetui tasks list
pvetui tasks list --recent 50 --output table
```

### Profiles

All subcommands work with `--profile` and aggregate groups:

```bash
# Use a specific profile
pvetui --profile prod guests list

# Fan out across all members of an aggregate group
pvetui --profile all-servers guests list --status running
```

### Shell Completions

`pvetui` provides shell completion scripts for bash, zsh, fish, and PowerShell via Cobra's built-in completion support.

```bash
# Fish
pvetui completion fish | source
# Persist across sessions:
pvetui completion fish > ~/.config/fish/completions/pvetui.fish

# Zsh
pvetui completion zsh > "${fpath[1]}/_pvetui"

# Bash
pvetui completion bash > /etc/bash_completion.d/pvetui
# Or for a single user:
pvetui completion bash >> ~/.bash_completion

# PowerShell
pvetui completion powershell | Out-String | Invoke-Expression
```

Run `pvetui completion <shell> --help` for full installation instructions for your shell.

Guest completion inserts IDs or names, with descriptions showing the guest ID/name, type, node, and profile where applicable. Completion honors target filters and completes migration destination nodes. Initial discovery allows up to 30 seconds; guest suggestions are cached for one minute to speed up repeated Tab presses (`--no-cache` disables this). Actual commands always resolve names against fresh inventory. Reload or regenerate your shell completion script after upgrading if it does not invoke dynamic completion.

## 🎨 Theming

pvetui supports semantic theming with automatic adaptation to your terminal's color scheme.

**📖 For detailed theming options, built-in themes, and color customization, see [docs/CONFIGURATION.md#theming](docs/CONFIGURATION.md#theming) and [docs/THEMING.md](docs/THEMING.md)**

## 📺 VNC Console Access

Built-in noVNC client provides seamless console access:

- **Zero Configuration**: Works out of the box
- **Automatic Authentication**: No separate login required
- **Universal Support**: VMs, containers, and node shells
- **Secure Proxy**: Local WebSocket proxy handles connections

**Note**: Node VNC shells require password authentication (Proxmox limitation).

**Important**: VNC ports must be opened and accessible on the connected Proxmox server. The TUI creates a local WebSocket proxy that connects to the Proxmox VNC endpoint, so ensure your Proxmox server's VNC ports are properly configured and accessible from your client machine.

<!-- Consolidated into Usage → Key Bindings -->

## 🔧 Requirements

- Access to Proxmox VE cluster
- SSH access for shell functionality
- Go 1.24+ (for building from source)

## 💡 Tips

- **Use SSH keys for authentication**: For best security and convenience, set up SSH key-based authentication with your Proxmox hosts. Avoid password-based SSH logins.
- **Passwordless pct access**: Add a sudoers rule on your Proxmox hosts to allow your user to run `pct enter` and `pct exec` without being prompted for a password. Proxmox VE does **not** install `sudo` by default, so either install it (and grant your non-root `ssh_user` rights) or connect as `root` so commands run without `sudo`. Example sudoers line:

  ```
  youruser ALL=(ALL) NOPASSWD: /usr/sbin/pct enter *, /usr/sbin/pct exec *
  ```

- **Passwordless Community Scripts installs**: For non-root `ssh_user` accounts, unattended `pvetui community-scripts deploy --yes ...` runs `sudo -n su - root -c ...`. Add the `PVETUI_COMMUNITY_SCRIPTS` sudoers alias from the Community Scripts CLI section, or connect as `root`.

### 🛠️ Troubleshooting

Check our **[Troubleshooting Guide](docs/TROUBLESHOOTING.md)** for solutions to common problems including:

- 🍎 **macOS Gatekeeper warnings** (`zsh: killed` errors)
- 🪟 **Windows SmartScreen** and antivirus issues
- 🐧 **Linux permission** problems
- 🔧 **General installation** and configuration issues

## 🐳 Container Usage (Dev/Test)

Container-based runs are supported for development and testing workflows.

See [docs/DOCKER.md](docs/DOCKER.md) for Docker/Podman details.

## 🗺️ Features Roadmap

Planned and actively prioritized:

- **Role-aware operation mode**: Compatibility with non-admin Proxmox roles (for example, "operator"-style permissions) with clear capability detection and graceful UI fallback when actions are not allowed.

Recently shipped (may receive further refinements):

- **Template Catalog download**: Browse and download Proxmox appliance templates directly from the storage browser — equivalent to `pveam available` + `pveam download`. Filter by section (system / mail / turnkeylinux) and download to any `vztmpl`-capable storage.
- **LXC improvements**: Nesting toggle (default on) and Swap field in the Edit Configuration modal; privileged container creation fixed; guest creation moved to the node context menu where the target node is already in scope.
- **Expanded guest configuration management**: Edit guest CPU, memory, swap (LXC), name/tags, start-at-boot, network interfaces (bridge, VLAN, MAC, rate limit, firewall, LXC IP config), and storage volume resizing — all from the guest context menu.
- **Guest creation workflows**: Guided creation for both VMs and LXCs with node selection, auto-assigned VMID, storage/ISO/template discovery, network bridge, and safe defaults.
- **Storage management**: Dedicated Storage page (Alt+4) with node–storage tree, content browser with type filtering (ISOs, templates, backups, snippets, disk images), URL download, OCI pull, backup restore, and content deletion.

Under evaluation (higher complexity):

- **SDN management**: Valuable but broad in scope; likely to start with read-only visibility before write operations.
- **Advanced cluster/network workflows**: Additional orchestration features that may require phased rollout to keep UX predictable in TUI.

If a roadmap item is critical for your environment, open an issue with your use case and required Proxmox version.

## 🤝 Contributing

Contributions welcome! Check the [issues page](https://github.com/devnullvoid/pvetui/issues).

## 💜 Support pvetui

pvetui is free, open-source software, and it will stay that way. If it saves you time managing Proxmox, helps run your homelab, or supports work you rely on, please consider sponsoring the project.

Maintaining and testing pvetui depends on real Proxmox hardware. That homelab has ongoing costs, including hardware upkeep and a meaningful monthly power bill. Even a small one-time contribution helps keep development, packaging, testing, and support sustainable.

Ways to support:

- [GitHub Sponsors](https://github.com/sponsors/devnullvoid)
- [Ko-fi](https://ko-fi.com/devnullvoid)
- [Buy Me a Coffee](https://www.buymeacoffee.com/devnullvoid)

Financial support is always optional. Bug reports, documentation improvements, testing feedback, and thoughtful pull requests are also valuable contributions to the project.

## 📝 License

MIT License - see [LICENSE](LICENSE) file for details.

Privacy policy - see [docs/PRIVACY.md](docs/PRIVACY.md).

This repository vendors assets from [noVNC](https://github.com/novnc/noVNC) under MPL-2.0, BSD, SIL OFL, MIT, and CC BY-SA licenses. Refer to [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md) for a full breakdown and include that file plus `internal/vnc/novnc/LICENSE.txt` (and sub-licenses) with any binary release artifacts to satisfy attribution and redistribution requirements.

## ™️ Trademark Notice

**Proxmox®** is a registered trademark of Proxmox Server Solutions GmbH in the EU, the U.S., and other countries. This project is not affiliated with, endorsed by, or sponsored by Proxmox Server Solutions GmbH. "Proxmox" is used solely to describe compatibility with Proxmox Virtual Environment software.

---

### Upgrading Embedded noVNC

This repository includes the noVNC HTML/JS client under `internal/vnc/novnc` via [git subtree](https://www.atlassian.com/git/tutorials/git-subtree). To upgrade to a newer noVNC version, run:

```bash
git subtree pull --prefix=internal/vnc/novnc https://github.com/novnc/noVNC.git <tag-or-commit> --squash
```

Replace `<tag-or-commit>` with the desired version. After updating, prune unnecessary files if you only need the built assets. Commit the results to share the update with all users.
