# Plugin Guide

This guide explains how to work with the pvetui plugin system, including enabling existing extensions and authoring new ones.

## Overview

- pvetui discovers separately installed plugin packages from their manifests. See the [External plugin API](EXTERNAL_PLUGIN_API.md) to build and install one.
- At startup pvetui loads the plugin identifiers listed under `plugins.enabled` in your configuration file. Missing enabled packages are auto-installed from the configured registry by default (see below).
- When `plugins.enabled` is omitted or empty, no optional functionality is activated.

## Installing and upgrading plugins

The four first-party packages are Ansible Toolkit, Community Scripts, Command Runner, and Guest Insights. Keep the existing `plugins.enabled` entries and configuration when upgrading; pvetui auto-installs missing enabled packages from the configured registry on startup by default. Install them explicitly for offline use or pin a specific registry version. The plugins reuse saved Command Runner commands and import legacy Ansible and Community Scripts settings on first use. First-party plugin source, packages, and checksums live in [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins), separately from the pvetui host release.

- **First-party ZIP bundle**. Download the bundle for your platform and get its SHA-256 from the matching `checksums_<version>.txt` in the [pvetui-plugins release](https://github.com/devnullvoid/pvetui-plugins/releases). Run `pvetui plugin install-bundle BUNDLE.zip --sha256 DIGEST`. If some packages are already installed, use the individual ZIPs for the missing packages.
- **Individual ZIP**. Run `pvetui plugin install ID --file PACKAGE.zip --sha256 DIGEST` with the publisher's checksum. For a ZIP upgrade, keep the replacement ZIP and checksum ready, remove the old package with `pvetui plugin remove ID`, then install its replacement. Removal preserves plugin data and enablement.
- **Registry**. In **Global Actions → Manage Plugins → Browse Registry**, enter a trusted HTTPS index URL. Select a result to review and install it. For updates, select an installed package and choose **Check for Update**. The CLI equivalents are `pvetui plugin search`, `pvetui plugin install ID --yes`, and `pvetui plugin update ID --yes`. Set `PVETUI_PLUGIN_REGISTRY` or pass `--registry URL` in the CLI to select an index. Preview an install or update by omitting `--yes`.
- **Source checkout**. Clone [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins) and run `make install-plugins` there to build and install all four packages locally.

Run `pvetui plugin list` to check the installed packages. Restart any open TUI session after changing its packages. See the [package layout and registry reference](EXTERNAL_PLUGIN_API.md#building-and-installing-local-packages).

## Enabling plugins

Use **Global Actions → Manage Plugins → Enable or Disable Plugins**, toggle the desired packages with `Space`, and press `s` to save. You can also enable package IDs in `plugins.enabled`.

```yaml
plugins:
  enabled:
    - "ansible"
    - "community-scripts"
    - "command-runner"
    - "guest-insights"
```

Restart pvetui after editing the configuration to apply the change. If an unknown or incompatible plugin ID remains unavailable (for example when auto-install is disabled or the registry is unreachable), the application prints a warning similar to `⚠️ Unavailable plugins: my-plugin` during startup.

Auto-install uses the HTTPS registry URL resolved in this order: `--registry` where supported, `PVETUI_PLUGIN_REGISTRY`, `plugins.registry`, then the official index at `https://raw.githubusercontent.com/devnullvoid/pvetui-plugin-registry/main/index.json`. It only installs IDs listed in `plugins.enabled` that are not already installed, verifies the archive checksum and package metadata, preserves plugin data, and warns on stderr without blocking startup on failure. Disable it with `plugins.auto_install: false`.

## Ansible Toolkit Plugin

The `ansible` package adds **Ansible Toolkit** (`A`) to Global Actions when installed and enabled.

### Features

- **Inventory generation**: Builds inventory from currently loaded Proxmox nodes and guests in YAML (default) or INI format.
- **Inventory style modes**:
  - `compact`: shared ansible vars are lifted to `all:vars` / `all.vars`.
  - `expanded`: host-level vars are kept per-host.
- **Inventory export**: Preview and save generated inventory to a user-selected path.
- **Ad-hoc commands**: Run `ansible` modules against the generated inventory with configurable module, module args, scope, limit, target picker, extra args, and timeout.
- **Connectivity tests**: `Run Ping` remains available as a dedicated preset for `ansible -m ping`.
- **Playbook execution**: Run `ansible-playbook` with configurable scope, limit, target picker, `--check`, extra args, and timeout.
- **Limit UX**: Ping/Playbook/Bootstrap forms include:
  - `Scope` (`all`, `nodes`, `guests`)
  - `Limit` (manual/custom)
  - `Target` picker (inventory groups and host aliases) that fills `Limit`.
- **Bootstrap Access workflow**:
  - **Direct mode**: bootstraps via SSH / `pct exec` / QEMU guest agent (transport chosen by host type).
  - **Ansible mode**: runs a generated bootstrap playbook.
  - Supports dry-run and streamed output.
- **Bootstrap diagnostics**:
  - dry-run plan markers (`would_*`, `plan_*`)
  - apply markers (`applied_*`)
  - per-target transport and status
- **SSH Setup Guide**: Shows practical key-based setup examples.
- **Settings UI**: General settings and bootstrap-specific settings are editable from the toolkit.
- **Safe defaults**: Commands run without shell interpolation; temporary files are created with `0600` permissions.

### Requirements

- `ansible` and `ansible-playbook` must be available in your `PATH`.
- SSH access must be configured for targets for Ping/Playbook and for direct bootstrap node access.
- Direct bootstrap uses pvetui SSH users (`ssh_user` / `vm_ssh_user`) and system SSH defaults.

### Configuration

Use **General Settings** and **Bootstrap Settings** from the toolkit. The
plugin stores those settings in `plugin-data/ansible/settings.yml` inside
the pvetui configuration directory. Passwords and mappings entered in the
settings editors are protected in storage. Existing `plugins.ansible`
settings are imported into an encrypted snapshot on first use. Entries
in the plugin’s settings file override the imported defaults.

The CLI can run the same inventory and automation workflows through
`pvetui plugin run ansible toolkit`. See the
[external plugin API](EXTERNAL_PLUGIN_API.md#cluster-inventory) for modes and
options.

### Notes

- The plugin uses nodes/guests currently loaded in the UI to build inventory.
- Canceling stops the local wait. A remote command already dispatched may finish.
- Direct bootstrap prepares user/key/sudo access; it does not guarantee SSH daemon/network reachability on guest targets.

## Command Runner Plugin

Install and enable `command-runner` to add **Run Command** (`C`) to supported node and guest context menus. [Installation instructions](#installing-and-upgrading-plugins)

### Features

- **Approved and custom commands**: Select an approved template or enter a custom command explicitly
- **Template support**: Commands can include parameters (e.g., `systemctl status {service}`)
- **Input validation**: Parameters are sanitized to prevent shell injection
- **Output display**: Command results shown in scrollable modal with timing info
- **Timeout protection**: Commands respect configurable timeout (default: 30s)
- **OS-aware guest commands**: The VM menu automatically switches between Linux shell and Windows PowerShell snippets based on the guest OS reported by Proxmox.
- **Size limits**: Output truncated if exceeds max size (default: 1MB)

### Configuration

The plugin uses SSH key-based authentication by default. Ensure SSH keys are configured in `~/.ssh/` for passwordless authentication to your Proxmox hosts.

SSH username is taken from the `ssh_user` field in your pvetui config, falling back to the Proxmox API username if not specified:

```yaml
ssh_user: root  # SSH username for command execution
```

> **Note:** Stock Proxmox VE installs do not include `sudo`. If you configure `ssh_user` to a non-root account, install `sudo` on each host and grant that account permission to run `pct exec`/`pct enter`. When connecting as `root`, the plugin skips `sudo` entirely. If your VM logins differ from the host user, set `vm_ssh_user` in your config to point VM shells at the right account.

### Default Whitelisted Commands

**For Proxmox hosts, containers, and Linux VMs:**
- `uptime` / `df -Th` / `lsblk` / `free -h` - System, disk, and memory snapshots
- `ps aux`, `top -bn1 | head -20`, `ps -eo pid,ppid,cmd,%cpu,%mem --sort=-%cpu | head -20`, `ps -eo pid,ppid,cmd,%cpu,%mem --sort=-%mem | head -20` - Process and resource hotspots
- `systemctl list-units --type=service --state=running`, `systemctl list-unit-files --state=enabled`, `systemctl status {service}` - Service visibility (parameterized)
- `journalctl -u {service} -n 50`, `journalctl -n 100` - Targeted vs general logs
- `dpkg -l | grep {package}` - Quick package presence check (parameterized)
- `ip addr show`, `ip route show`, `ip link show` - Interface & routing state
- `ss -tulpn`, `ss -s`, `netstat -tulpn` - Socket listeners and summaries
- `cat /etc/resolv.conf`, `resolvectl status 2>/dev/null || systemd-resolve --status 2>/dev/null` - DNS configuration / systemd resolver status
- `who`, `last -n 20` - Active and historical sessions

**Host-only extras:**
- `pveversion -v` - Proxmox build details
- `iostat -x 1 5` - Block device performance stats

**For Windows guests:**
- `Get-ComputerInfo`, `Get-Volume`, `Get-NetAdapter`, `Get-NetIPAddress`, `Get-NetIPConfiguration` - System, disk, adapter, and address inventory
- `Get-Process | Sort-Object CPU/PM -Descending` - CPU vs memory burners
- `Get-Service | Sort-Object Status, DisplayName` - Service inventory
- `Get-EventLog -LogName System -Newest 50` - Recent system log entries
- `Get-NetRoute` - Routing table snapshot
- `Get-DnsClientServerAddress`, `ipconfig /all` - DNS servers and general interface info
- `netstat -ano | findstr LISTEN` - Listening ports
- `Test-NetConnection -ComputerName {hostname} -InformationLevel Detailed`, `Resolve-DnsName {hostname} -Type A` - Connectivity & DNS resolution probes (parameterized)

### Security Considerations

- pvetui validates catalog selections against the allowlist and runs custom commands only when explicitly selected
- Parameters cannot contain shell metacharacters (`;`, `|`, `$`, `` ` ``, etc.)
- SSH uses `InsecureIgnoreHostKey` in the initial implementation (TODO: implement proper known_hosts verification)
- All output is size-limited to prevent memory exhaustion

### Usage

1. Install and enable the plugin
2. Restart pvetui
3. Navigate to a node or guest
4. Open the context menu and press `C` or choose **Run Command**
5. Choose from the list of whitelisted commands
6. If the command has parameters (e.g., `{service}`), fill in the form
7. View the output in the scrollable result modal; closing it drops you back into the command list so you can run another command immediately.

## Guest Insights Plugin

Install and enable `guest-insights` to use the report. [Installation instructions](#installing-and-upgrading-plugins)

When enabled, Guest Insights adds an `I` shortcut (and node context menu entry) to launch a modal that shows live metrics for every guest on the selected node. The table supports filtering (`/`), sorting (`n/c/m/u/i`), toggling stopped guests (`a`), and jump-to-guest navigation (`enter`/`g`). Refresh with `r` to pull fresh CPU/memory stats, and press `enter` or `g` on a row to close the modal, switch to the Guests page, and focus the highlighted VM.

## Developing Plugins

Use the shared [external plugin API](EXTERNAL_PLUGIN_API.md) to declare
actions, request host operations, and return output. Install the package in
a test plugin directory and verify its declared actions from the CLI and TUI.
