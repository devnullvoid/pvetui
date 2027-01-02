# Plugin distribution plan

## Release gate

Hold the public external-plugin rollout until **all four first-party plugins** have been ported and verified. The rollout includes the pvetui release that depends on external packages, the first-party prebuilt packages, and the official registry launch. Development builds and CI artifacts can validate individual ports before the rollout.

| Plugin | Migration status |
| --- | --- |
| Guest Insights | External implementation complete and verified |
| Command Runner | External implementation complete and verified |
| Community Scripts | External implementation complete and verified, including catalog browsing, defaults, CLI commands, and stack installer support |
| Ansible Toolkit | External implementation complete and verified, including inventory, automation forms, settings migration, and access bootstrap |

A port is ready when its independently installed executable covers the existing workflow in the TUI and any existing CLI entry points, with compatible configuration and plugin data. Exercise scoped host operations, errors, and cancellation where applicable. Verify installation and upgrade with the actual packaged artifact before publishing.

## First-party builds

The four plugin sources live in the `pvetui-plugins` repository and build independently of the pvetui host release. Build and verify the executables from a pinned `pvetui-plugins` revision and a recorded plugin version. The pvetui host release and its checksum file exclude plugin ZIPs.

Publish first-party packages from the `pvetui-plugins` repository. Its release workflow checks out the pinned plugin repository revision, runs tests and packaging targets, verifies archive contents and embedded plugin revisions/platform, writes `checksums_<version>.txt` and `release-metadata.json`, and publishes a release tagged `v<version>`. Match the host's supported Linux, macOS, and Windows OS and architecture combinations; the `linux-arm` package targets ARMv6 and also supports the ARMv7 host build.

Provide a bundle for offline installation plus one single-plugin ZIP per plugin for registry installs. Use the installed directory layout from the [plugin API guide](EXTERNAL_PLUGIN_API.md). Each package has its own ID directory, `manifest.json`, and `pvetui-plugin-<id>` executable with an `.exe` suffix on Windows, plus the license notices. Apply the same verification and installation rules to both archive types.

## Registry and package management

Use the separate `pvetui-plugin-registry` repository as the official registry. Maintainers submit PRs with their plugin ID, owner, source repository, version, compatible pvetui versions, and supported OS and architecture pairs. Each supported pair points to a specific release archive with a SHA-256 checksum. Authors can use one repository per plugin or publish several plugin assets from the same monorepo. Community plugins declare the platforms they actually support. First-party entries use `https://github.com/devnullvoid/pvetui-plugins` for both source and release assets; ordinary submissions keep source-repository asset validation, and split hosting can still declare a same-owner `release_repository`.

Validate registry submissions against a schema. Check the release asset, archive layout, manifest ID and protocol, and checksum without executing submitted binaries. Explain what listing review covers. Installed native plugins run with the user's privileges.

Use one package manager behind the TUI plugin manager and the CLI. Keep `pvetui plugin list` for installed packages and add `search`, `install`, `update`, and `remove`. Show publisher, version, source, and compatibility before installation. Verify and stage the archive before activating it. If an update fails verification or installation, preserve the current package. Keep enablement explicit and preserve plugin data on update, removal, and reinstall by default. Command Runner's saved commands live separately from the installed executable and manifest. Registry prereleases require an explicit version selection.

## Native validation

- Test fresh install, discovery, enablement, TUI and CLI invocation, upgrade, removal, and reinstall on Linux, macOS, and Windows.
- Check executable naming, paths with spaces, and upgrade preservation of Command Runner's saved commands. Check artifact availability for every advertised OS and architecture pair.
- Exercise wrong-platform packages, checksum failures, incompatible versions, and failed updates. Verify the previous installation still works after a failed update.
- Verify workflow prerequisites separately from plugin launch. Ansible inventory generation and playbook execution have different requirements. A plugin executable can launch on Windows even when playbook execution requires a configured Ansible runner.
- Before opening public registry submissions, verify the same PR and installation process with an example plugin published from a separate repository. Keep staging repositories private until the release gate is satisfied.

The first release candidate passed native validation for package discovery, CLI and TUI behavior, settings and data retention on upgrade, preview focus behavior, home-relative paths, and Ansible form behavior on Linux, macOS, and Windows.

Automatic upgrades of already-installed plugin versions and dependency resolution are outside the initial rollout; auto-install of missing IDs in `plugins.enabled` is handled by the host as described in the [plugin API guide](EXTERNAL_PLUGIN_API.md#registry-index).
