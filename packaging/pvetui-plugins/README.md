# pvetui-plugins release repository

The first-party plugin packages are published from a separate `pvetui-plugins`
repository. The pvetui host release does not build or attach plugin ZIPs and
its checksum file lists host assets only.

Seed the separate repository with the workflow from this directory:

```
.github/workflows/release.yml
```

The plugin release workflow takes two pinned inputs:

- `version`: the plugin release version without a leading `v` (for example
  `1.4.8`).
- `pvetui_revision`: the full 40-character pvetui commit SHA that supplies the
  plugin sources and Makefile targets. The workflow refuses branch names and
  short revisions.

It checks out that exact pvetui revision, runs
`make -C pvetui release-plugins VERSION="$VERSION"`, and runs
`scripts/verify-plugin-release.py` against the staged matrix. Verification
checks the 45 expected archives (four single-plugin ZIPs and one offline bundle
for each of nine targets), confirms bundle and per-plugin contents match,
checks that every executable embeds the pinned pvetui `vcs.revision` and target
platform, and writes:

- `checksums_<version>.txt` with SHA-256 digests for every ZIP and
  `release-metadata.json`.
- `release-metadata.json` recording the plugin version and pinned pvetui
  revision.

The workflow publishes a GitHub release tagged `v<version>` containing the
complete ZIP matrix, checksum file, and metadata file. Versions with a
prerelease suffix such as `1.4.8-rc.1` publish a GitHub prerelease. The
`linux-arm` archive targets ARMv6 and also supports the ARMv7 host build.

The official registry entries for first-party packages keep
`https://github.com/devnullvoid/pvetui` as the source `repository` and declare
`release_repository` as this repository. Archive URLs use the GitHub release
assets from this repository. See [the plugin API guide](../../docs/EXTERNAL_PLUGIN_API.md#building-and-installing-local-packages)
for the installed package layout and registry validation rules.

## Local rehearsal

Build and verify the same matrix locally from a pvetui checkout:

```sh
make release-plugins VERSION=1.4.8
python3 scripts/verify-plugin-release.py \
  --version 1.4.8 \
  --revision "$(git rev-parse HEAD)" \
  --staging "bin/release-plugins/1.4.8" \
  --output "dist/plugin-release/1.4.8"
```

Use the pinned revision that the workflow will pass, not a dirty development
checkout, for the final archives.
