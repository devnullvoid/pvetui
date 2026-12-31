# Privacy Policy

_Last updated: 2026-12-30_

pvetui is an open-source terminal user interface and command-line tool for managing Proxmox Virtual Environment. This policy explains how the pvetui application and its official release artifacts handle data. It does not cover third-party software, external plugins, package managers, or services you choose to connect to, which are governed by their own policies.

## Summary

- pvetui has no telemetry, analytics, crash reporting, user accounts, or advertising.
- The project operates no backend service. No data is sent to the project maintainer.
- pvetui connects only to services you configure or request, plus the public endpoints used by optional features described below.
- Configuration, credentials, cached server data, and logs stay on your device unless you send them elsewhere.

## Data stored locally

pvetui stores the following data on the device where it runs:

- **Configuration**: connection profiles (server addresses, usernames, authentication realms), passwords, API token IDs and secrets, SSH usernames and key file paths, jump host settings, plugin settings, and interface preferences. Credentials may also come from environment variables or command-line flags.
- **Cache**: node, guest, storage, task, and plugin data read from your configured Proxmox servers, so the interface can display it without querying the server each time.
- **Logs**: operational and, when enabled, debug logs written to `pvetui.log` in the cache directory. Logs can contain server addresses, usernames, node/guest names, task identifiers, and error messages returned by connected services. Configured passwords and API token secrets are not intentionally written to logs.
- **Encryption keys**: if you use the optional age-based field encryption, pvetui creates `.age-identity` and `.age-recipient` files in the configuration directory. If you use a SOPS-encrypted configuration file, decryption keys are supplied by your local SOPS setup.

Default locations:

| Platform | Configuration | Cache and logs |
| --- | --- | --- |
| Windows | `%APPDATA%\pvetui\config.yml` | `%LOCALAPPDATA%\pvetui` |
| macOS / Linux | `~/.config/pvetui/config.yml` or `$XDG_CONFIG_HOME/pvetui/config.yml` | `~/.cache/pvetui` or `$XDG_CACHE_HOME/pvetui` |

`--config`, `cache_dir`, `age_dir`, and their environment-variable equivalents can override these locations.

## Credential handling

- Credentials are read only from your local configuration, environment variables, or command-line flags, and are used only to authenticate to endpoints you configure.
- Passwords and API token secrets can be encrypted at rest with age, or the entire configuration file can be encrypted with SOPS. If you store credentials in plaintext, protecting that file is your responsibility; on Unix-like systems pvetui creates new configuration files with owner-only permissions.
- SSH key files and ssh-agent identities referenced by your configuration are used only for SSH connections you initiate. pvetui does not copy or upload those keys.
- Credentials are never sent to the project maintainer or any pvetui-operated service.

## External processing and sharing

pvetui does not sell, rent, or share data. The project maintainer does not operate any service that receives data from the application and does not use third-party processors on its behalf. pvetui sends data only to:

- **Your Proxmox VE server(s)**: pvetui sends authentication credentials, API requests, and operations you initiate to the addresses in your profiles. Those servers and their operators handle the data under their own policies.
- **SSH, VNC, and guest-agent targets**: when you open a shell, container console, VNC console, or guest command, pvetui connects to hosts you select using your configured credentials or local SSH keys. The embedded noVNC client is served on a local loopback address and connects through your Proxmox server.
- **Optional Community Scripts plugin**: when enabled, this plugin fetches public catalog and script content from `community-scripts.org`, `api.github.com`, and `raw.githubusercontent.com`. Those requests are public lookups and do not include Proxmox credentials. Installing a script connects to your Proxmox node over SSH and downloads the script from the public upstream repository. Opening a script's web page sends a normal browser request to `community-scripts.org`.
- **User-requested downloads and links**: operations such as storage downloads, template or OCI downloads, backup restores, and Community Scripts installs can cause your Proxmox servers or local tools to fetch URLs you supply. Opening documentation or release links opens them in your browser.
- **Optional plugins and local tools**: the Ansible plugin runs `ansible` and `ansible-playbook` locally and connects over SSH to your inventory targets. The command-runner plugin executes configured commands on selected hosts, and commands you configure may contact other endpoints. External plugins are separate software installed by you and can transmit data according to their own behavior and policies.

Those services receive standard connection metadata such as IP addresses, request times, and client headers as part of handling your request. Package managers (Scoop, WinGet, Homebrew, APT/RPM repositories) and GitHub release downloads have their own privacy practices.

## Retention and deletion

pvetui retains local data until you delete it. There is no server-side copy held by the project.

- Delete the configuration directory to remove profiles, credentials, and age keys.
- Delete the cache directory to remove cached server data and `pvetui.log`.
- Uninstalling pvetui removes the application files but does not automatically remove your configuration, cache, logs, encryption keys, or other user data. Remove those files separately if you want to erase them.

If you use custom `--config`, `cache_dir`, or `age_dir` locations, or SOPS-managed keys, delete or rotate those locations and keys according to your own setup.

## Your controls

- Enable only the plugins you need; plugins are disabled by default.
- Use narrowly scoped Proxmox API tokens where possible, and configure only the endpoints and SSH hosts you intend to use.
- Keep TLS certificate verification enabled for Proxmox connections unless you deliberately choose the `insecure` option.
- Configure age or SOPS encryption for credentials at rest.
- Delete local data directories at any time as described above.
- Because pvetui has no telemetry or accounts, there is no telemetry or profile to opt out of.

## Changes and contact

Changes to this policy are published in the pvetui repository. Questions about this policy can be opened in the [pvetui issue tracker](https://github.com/devnullvoid/pvetui/issues).
