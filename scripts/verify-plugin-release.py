#!/usr/bin/env python3
"""Verify staged first-party plugin archives and write release checksums."""

import argparse
import hashlib
import json
import re
import subprocess
import tempfile
import zipfile
from pathlib import Path

TARGETS = (
    "linux-386",
    "linux-amd64",
    "linux-arm",
    "linux-arm64",
    "darwin-amd64",
    "darwin-arm64",
    "windows-386",
    "windows-amd64",
    "windows-arm64",
)
PLUGIN_IDS = ("ansible", "command-runner", "community-scripts", "guest-insights")
VERSION_PATTERN = re.compile(
    r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)"
    r"(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$"
)
REVISION_PATTERN = re.compile(r"^[0-9a-f]{40}$")


def package_entries(plugin_id, target):
    executable = "pvetui-plugin-" + plugin_id + (".exe" if target.startswith("windows") else "")
    return {
        f"{plugin_id}/manifest.json",
        f"{plugin_id}/{executable}",
        f"{plugin_id}/LICENSE",
        f"{plugin_id}/THIRD_PARTY_LICENSES.md",
    }


def verify_archives(staging, version, revision):
    expected = set()
    for target in TARGETS:
        expected.add(f"pvetui-plugins-{version}-{target}.zip")
        expected.update(f"pvetui-plugin-{plugin_id}-{version}-{target}.zip" for plugin_id in PLUGIN_IDS)
    actual = {path.name for path in staging.glob("*.zip")}
    if actual != expected:
        missing = sorted(expected - actual)
        extra = sorted(actual - expected)
        raise SystemExit(f"unexpected staged archives: missing={missing} extra={extra}")

    with tempfile.TemporaryDirectory(prefix="pvetui-plugin-release-") as tmp:
        executable_path = Path(tmp) / "executable"
        for target in TARGETS:
            goos, goarch = target.split("-", 1)
            expected_bundle = set()
            for plugin_id in PLUGIN_IDS:
                expected_bundle.update(package_entries(plugin_id, target))
            bundle_path = staging / f"pvetui-plugins-{version}-{target}.zip"
            with zipfile.ZipFile(bundle_path) as bundle_zip:
                if bundle_zip.testzip() is not None:
                    raise SystemExit(f"corrupt bundle archive: {bundle_path.name}")
                if set(bundle_zip.namelist()) != expected_bundle:
                    raise SystemExit(f"unexpected bundle entries: {bundle_path.name}")
                for plugin_id in PLUGIN_IDS:
                    name = f"pvetui-plugin-{plugin_id}-{version}-{target}.zip"
                    entries = package_entries(plugin_id, target)
                    with zipfile.ZipFile(staging / name) as package_zip:
                        if package_zip.testzip() is not None:
                            raise SystemExit(f"corrupt plugin archive: {name}")
                        if set(package_zip.namelist()) != entries:
                            raise SystemExit(f"unexpected plugin entries: {name}")
                        for entry in entries:
                            if package_zip.getinfo(entry).CRC != bundle_zip.getinfo(entry).CRC:
                                raise SystemExit(f"bundle and package differ: {name} {entry}")
                        executable = next(entry for entry in entries if "/pvetui-plugin-" in entry)
                        executable_path.write_bytes(package_zip.read(executable))
                    build = subprocess.run(
                        ["go", "version", "-m", str(executable_path)],
                        check=True,
                        text=True,
                        capture_output=True,
                    ).stdout
                    required = [f"vcs.revision={revision}", f"GOOS={goos}", f"GOARCH={goarch}"]
                    if target == "linux-arm":
                        required.append("GOARM=6")
                    if any(value not in build for value in required):
                        raise SystemExit(f"{name} was not built from the pinned pvetui revision")
                    executable_path.unlink()


def write_outputs(staging, output, version, revision):
    output.mkdir(parents=True, exist_ok=True)
    metadata = {
        "plugin_version": version,
        "pvetui_revision": revision,
        "source_repository": "https://github.com/devnullvoid/pvetui",
    }
    metadata_path = output / "release-metadata.json"
    metadata_path.write_text(json.dumps(metadata, indent=2) + "\n")
    assets = sorted(staging.glob("*.zip")) + [metadata_path]
    lines = []
    for asset in assets:
        digest = hashlib.sha256(asset.read_bytes()).hexdigest()
        lines.append(f"{digest}  {asset.name}\n")
    checksums = output / f"checksums_{version}.txt"
    checksums.write_text("".join(lines))
    return checksums


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--staging", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args()
    if not VERSION_PATTERN.fullmatch(args.version):
        raise SystemExit(f"invalid plugin version: {args.version}")
    if not REVISION_PATTERN.fullmatch(args.revision):
        raise SystemExit("pinned pvetui revision must be a 40-character commit SHA")
    if not args.staging.is_dir():
        raise SystemExit(f"staging directory not found: {args.staging}")
    verify_archives(args.staging, args.version, args.revision)
    checksums = write_outputs(args.staging, args.output, args.version, args.revision)
    print(f"Verified {len(TARGETS) * (len(PLUGIN_IDS) + 1)} plugin archives from pvetui {args.revision}.")
    print(f"Wrote {checksums}.")


if __name__ == "__main__":
    main()
