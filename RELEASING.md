# Release Process

This document outlines how to create releases with changelog content included in GitHub releases.

## Prerequisites

- [GitHub CLI](https://cli.github.com/) installed and authenticated
- Write access to the repository
- Updated `CHANGELOG.md` with the new version
- Release announcement secrets configured in GitHub:
  - `MASTODON_SERVER`, `MASTODON_CLIENT_ID`, `MASTODON_CLIENT_SECRET`, `MASTODON_ACCESS_TOKEN`
  - `BLUESKY_USERNAME`, `BLUESKY_APP_PASSWORD`

## Testing Workflows Locally

Before creating releases, you can test the GitHub Actions workflows locally using [act](https://github.com/nektos/act):

### Prerequisites
- [act](https://github.com/nektos/act) installed
- Either Docker or Podman installed and running
- The script automatically detects which container runtime you have

### Quick Testing
```bash
# Interactive menu for testing workflows
./scripts/test-workflows.sh

# Test CI workflow
./scripts/test-workflows.sh ci

# Test specific CI jobs
./scripts/test-workflows.sh ci lint
./scripts/test-workflows.sh ci test

# Test release workflow (creates temporary tag)
./scripts/test-workflows.sh release

# List available workflows and jobs
./scripts/test-workflows.sh list
```

The script automatically handles Podman configuration and provides colored output for easy debugging.

## Release Process

### 1. Update the Changelog

Before creating a release, update `CHANGELOG.md`:

1. Move items from `[Unreleased]` section to a new version section
2. Use format: `## [X.Y.Z] - YYYY-MM-DD`
3. Add a new empty `[Unreleased]` section at the top

Example:
```markdown
## [Unreleased]

## [0.5.0] - 2025-01-20

### Added
- Auto-refresh functionality with 'A' hotkey toggle
- Guest data loading indicator on app startup

### Fixed
- VM selection preservation during operations
```

### 2. Create Release (Option A: Manual Script)

Use the provided script for manual releases:

```bash
# Create a draft release with changelog content
./scripts/create-release.sh v0.5.0

# Review the draft release in GitHub
# Publish when ready:
gh release edit v0.5.0 --draft=false
```

### 3. Create Release (Option B: Git Tag)

Push a git tag to trigger automated release:

```bash
# Create and push tag
git tag v0.5.0
git push origin v0.5.0

# The GitHub Actions workflow will:
# - Build binaries for all platforms
# - Extract changelog content for the version
# - Create GitHub release with changelog as description
# - Upload binaries and checksums
```

## Release Candidates

Use a semantic prerelease tag such as `v1.4.8-rc.1` for release candidates. Add
the matching `## [1.4.8-rc.1] - YYYY-MM-DD` section to `CHANGELOG.md` (or let
`create-release.sh` promote the current `[Unreleased]` entries), then run from
`develop`:

```bash
make release-dry-run VERSION=v1.4.8-rc.1
make release VERSION=v1.4.8-rc.1
```

`create-release.sh` detects hyphenated versions as prereleases (or accepts
`--prerelease`). Prereleases update the changelog and fallback version
constants, commit on `develop`, tag that commit, and push `develop` plus the
tag without merging or pushing `master`. Package-manager publishing is skipped
via GoReleaser `skip_upload: auto`; Cloudsmith publishing and release
announcements are skipped by the release workflow. The host GitHub release is
marked prerelease automatically and contains host assets and checksums only.

Publish the matching first-party plugin packages from the separate
[pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins/releases)
repository by running its release workflow with `version=1.4.8-rc.1` and
`pvetui_revision=<pvetui RC tag commit SHA>`. Update the official registry
entries with the resulting archive digests and `min_pvetui` bounds. Registry
prereleases require an explicit version selection during installation.
Promote to a stable release later with the normal `make release
VERSION=v1.4.8` flow from `develop`.

## First-party Plugin Releases

The pvetui host release does not build or attach first-party plugin ZIPs and its
checksum file lists host assets only. First-party plugin packages are published
from the separate [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins/releases)
repository. Its release workflow takes a plugin version and a pinned full pvetui
commit SHA, runs `make release-plugins` from that checkout, verifies the complete
matrix with `scripts/verify-plugin-release.py`, and publishes the ZIPs with
`checksums_<version>.txt` and `release-metadata.json`. The workflow template and
local rehearsal commands live in
[packaging/pvetui-plugins](packaging/pvetui-plugins/README.md).

## Release Checklist

- [ ] Update `CHANGELOG.md` with new version
- [ ] Commit changelog changes
- [ ] Create release (script or tag)
- [ ] Verify release notes include changelog content
- [ ] Test download links work
- [ ] Announce release if needed

## Troubleshooting

### Changelog Not Found
If you get "Version not found in CHANGELOG.md":
- Ensure the version format matches exactly: `## [X.Y.Z] - YYYY-MM-DD`
- Check there are no extra spaces or formatting issues

### Empty Release Notes
If release notes are empty:
- Verify the changelog section has content between version headers
- Check the sed command works: `sed -n "/## \[0.4.0\]/,/^## \[/p" CHANGELOG.md | sed '/^## \[/d' | tail -n +2`

### GitHub CLI Issues
If `gh` commands fail:
- Authenticate: `gh auth login`
- Check repository access: `gh repo view`
