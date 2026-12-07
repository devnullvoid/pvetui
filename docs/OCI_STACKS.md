# LXC Stacks

Stacks are a built-in CLI workflow for managing unprivileged LXCs on one
Proxmox node. A manifest can mix OCI images, native Proxmox templates, and
supported Community Scripts installers. It is not a Docker Compose file:
it does not provide Compose service discovery, port publishing, or
dependency scheduling.

## Quickstart

```yaml
version: 1
name: demo
node: pve2
image_storage: local
rootfs_storage: local-lvm
services:
  nginx:
    vmid: 2106
    image: nginx:latest
    bridge: vmbr0
    memory_mb: 256
  redis:
    vmid: 2107
    image: redis:7-alpine
    cores: 1
    memory_mb: 256
    rootfs_size_gib: 2
    entrypoint: /usr/local/bin/redis-server --port 0 --unixsocket /tmp/redis.sock --dir /data
    mounts:
      - storage: local-lvm
        size_gib: 1
        target: /data
        backup: true
```

```bash
pvetui --profile pve2 stacks plan stack.yaml
pvetui --profile pve2 stacks plan stack.yaml --output table
```

Planning is read-only: it does not pull images, allocate volumes, or change
guests. Select a single connection profile explicitly. The planner checks that the node
is online and that image storage supports `vztmpl` and managed disk storage
supports `rootdir`. It does not contact registries or verify reachability,
bridge availability, registry credentials, or free capacity. Optional service
`environment` and `entrypoint` fields are validated but not echoed. Do not
put secrets in the stack file.

Proposed hostnames are `<stack>-<service>`. A matching name alone never grants
ownership: an untagged collision or ambiguous ownership is `blocked`. The plan
can propose `create`, `start`, or `unchanged`; a change to an owned guest's
recorded source reference is `replace-required`. Explicit network settings
are checked against existing guests. Other settings such as environment,
entrypoint, and disks are not reconciled; mutable tags are not checked for
registry digest changes. Guests outside the manifest are not pruned.

More manifests: [native template](../examples/stacks/native-template.yaml),
[Community Script](../examples/stacks/community-script.yaml),
[Docker installer options](../examples/stacks/community-docker.yaml), and
[WordPress with MariaDB](../examples/stacks/wordpress.yaml). Replace example
node, storage, VMID, and network values to match your environment.

## Deploy

### Native Proxmox Templates

Each service declares exactly one of `image` (an OCI reference) or `template`
(a Proxmox volume ID, for example
`local:vztmpl/debian-template.tar.zst`). A stack can mix both. For a
template-only stack, omit `image_storage`; the template volume ID names
its storage. If the archive is missing, `stacks plan` checks the node's catalog
for an exact filename match and reports the required download. `stacks up --yes`
downloads it and verifies the expected volume before creating the guest.
For archives not listed in the catalog, place them on the selected storage first.
Native guests boot the template's init system; `environment` and
`entrypoint` are OCI-only. Guest application provisioning is separate.

### Community Script Services

With `community-scripts` enabled in `plugins.enabled`, a stack service can
use `community_script: <slug>` instead of `image` or `template`. Only
published, unprivileged LXC installers are eligible, and the script must
support unattended operation. Each service requires an explicit VMID, `image_storage` for template
downloads, `rootfs_storage` for the guest disk, and node SSH credentials.
Review the plan before applying: the installer runs upstream code on the
Proxmox host, using the same SSH and privilege requirements as the standalone
Community Scripts deployment command.

The installer receives the VMID, hostname, storage, and supported CPU,
memory, disk, and network settings. The stack assigns ownership only after a
successful install and verification of the pending tag and expected guest.
A pending guest blocks reruns; inspect it before any manual recovery.
Use `script_vars` for supported installer options, for example:

```yaml
script_vars:
  var_ssh: "yes"
  var_vlan: "10"
```

`var_ssh_authorized_keys` is accepted as an alias for upstream's
`var_ssh_authorized_key`, which accepts one public-key line. Identity, storage, and resource settings continue to
come from the manifest. `var_vlan` is an alias for the service's `vlan` field.
Stack installers always run without a TTY. They use upstream generated mode
by default; set `script_host_defaults: true` to use an existing nonempty
`default.vars` on the node, overridden by configured service values. This
does not load per-app defaults. See the upstream
[configuration reference](https://community-scripts.org/docs/guides/configuration_reference)
and [defaults and install modes guide](https://community-scripts.org/docs/guides/defaults_system_guide).
Script services do not support data mounts, replacement trials, or journaled restore.
See [the Docker example](../examples/stacks/community-docker.yaml) for
installer-specific variables that answer Docker's optional setup prompts.
Installer variables apply at creation; changing them does not rerun an
installer on an existing stack guest.

### Apply a Plan

Choose unused, cluster-wide VMIDs and preview the plan before applying it:

```bash
pvetui --profile pve2 stacks up stack.yaml --yes
```

`up` requires a unique explicit VMID per service, checks all blockers and
unused IDs before making changes, then works in service-name order. It pulls
missing image archives into the selected storage and reuses archives named by
the image reference. A mutable tag is not automatically refreshed. Guests are
created unprivileged. OCI and native-template guests default to DHCP on
`vmbr0` with nesting disabled, 1 core, 512 MiB RAM, and an 8 GiB root disk.
Community Scripts may use different installer defaults.
Redis in the example listens only on a local Unix socket.

If a step fails, inspect the reported service and VMID, then run a new plan and
retry. A stopped, owned guest is configured before it starts; an already running
guest is left alone. Don't run concurrent deployments against the same stack.
There is no automatic rollback, service readiness check, or deletion. Managed
mounts are not automatically reattached to replacement guests.

### Per-Service Networking

Add these keys under a service to configure its primary interface:

```yaml
bridge: vmbr0
vlan: 42
ipv4: 192.0.2.10/24
gateway: 192.0.2.1
```

Omitting these keys uses untagged DHCP on `vmbr0`. Set `ipv4: dhcp`
for tagged DHCP, without a gateway override. For static IPv4, choose an
unused address and a bridge that carries the requested VLAN. Planning does
not verify VLAN connectivity or detect addresses already in use outside
the manifest. The requested interface appears in the plan; if an existing
guest's primary interface differs, `stacks up` blocks instead of changing it.

## Inspect and Stop

`pvetui --profile pve2 stacks ls --node pve2` lists observed stacks without a
manifest. Omit `--node` for cluster inventory. Counts are per node and include
only visible LXCs whose hostname matches their stack ownership tag; missing
services and removed stacks cannot be discovered this way. Use `stacks status`
with a manifest to check the expected services.
Pass an exact stack name, for example `stacks ls wp-test`, to list each
observed service's hostname, node, VMID, and status.

```bash
pvetui --profile pve2 stacks status stack.yaml --output table
pvetui --profile pve2 stacks stop stack.yaml --yes
```

`status` reports the observed state of declared services without querying
storage. The image column shows the requested reference, not the running
image. A missing service is not visible on the selected node; this is not a
cluster-wide absence check. JSON reports the state in each row's `action` field.

`stop` requires explicit VMIDs and skips missing or already stopped services.
It rejects ambiguous ownership before changing anything, then rechecks each
running guest before requesting graceful shutdown. A failed shutdown stops the
run; there is no forced stop, deletion, or volume removal.

## Managed Volume Reassignment

A same-node test on Proxmox VE 9.3.1 moved a managed LVM-thin data mount
between two stopped, unprivileged OCI LXCs using Proxmox's native volume move.
The target inherited the mount path and backup flag, and Redis loaded the
saved data on the replacement. Proxmox renamed the volume for the target VMID
and removed the source mount entry; it did not create a second copy.

Detaching a disk is not a backup. Teardown verifies ownership on both sides
and uses configuration digests when moving volumes. After an interruption,
inspect actual disk ownership and the journal before retrying. Retention
only supports same-node moves on LVM-thin storage.

### Retention After Source Deletion

A separate disposable test on Proxmox VE 9.3.1 reassigned an LVM-thin data
mount to a second stopped LXC's `unused0` slot. Proxmox renamed the volume
for the retention LXC's VMID. Before deleting the source, both its config
and the storage inventory showed that it owned only its disposable rootfs.
Deleting the source removed that rootfs and left the retained volume's LVM
UUID unchanged. Attaching the retained volume at `/data` on the second LXC
let Redis read the original saved key.

The retention LXC owns the volume; it is not independent of that LXC or a
backup. An unused slot records the volume ID but not the guest mount path or
backup flag. The teardown journal records those mount options and the new
volume ID. Do not delete the retention LXC while it owns retained data.

### Preview Teardown

```bash
pvetui --profile pve2 stacks down stack.yaml --output table
```

`down` previews by default. It checks current guest
configuration and reports each source root disk and any data mount. Add
`--retain-on` to preview a free `unusedN` slot on the stopped retention LXC. Each declared
service must be owned by the stack, have an explicit VMID, and have at most
one matching managed data mount. Direct removal supports LVM-thin and raw
LXC volumes on NFS. Retention still requires LVM-thin for both disks.
Unexpected mounts, unused volumes, and active replacement
trials are rejected.

The preview does not enumerate orphaned volumes or authorize deletion.
For a root-only stack, run `stacks down stack.yaml --yes` without a carrier
or journal. To delete declared managed data volumes too, add
`--delete-volumes`. Without that flag or retention, a data volume blocks
teardown before shutdown. Confirmed teardown checks disk ownership and
snapshots, gracefully stops the stack, then rechecks disks before removal.
It never forces a shutdown.

To remove the stack while retaining managed data, run:

```bash
pvetui --profile pve2 stacks down stack.yaml --retain-on 2114 --yes
```

This creates a private journal under `$XDG_STATE_HOME/pvetui/retention`
(or `~/.local/state/pvetui/retention`) and prints its path before stopping
guests. The command retains and verifies data, then deletes the verified
source containers and their root disks. Use `--journal <new-path>` to
override the location. Keep the carrier and use the printed journal path
with `stacks restore`. If interrupted, inspect the journal and current
state before retrying; do not overwrite the journal.

To retain data without deleting any guests, use the staged workflow:

```bash
pvetui --profile pve2 stacks stop stack.yaml --yes
pvetui --profile pve2 stacks down stack.yaml --retain-on 2114 \
  --retain --journal retention.jsonl
```

Retention compares each source's disks against uncached storage inventory,
uses config digests for the move, and verifies the new volume on the carrier.
The private, newly created journal records the plan and original mount
options before a transfer and its new volume ID after verification.
Sources with moved data are parked so normal `stacks up` will not start them.
A transfer-pending record without a retained result means the operation
may have been interrupted. Inspect both configs and storage inventory
before recovery; do not retry blindly or clear the parked marker before
restoring the source mount. Concurrent apply operations are unsupported.

#### Delete Emptied Sources

```bash
pvetui --profile pve2 stacks down stack.yaml --retain-on 2114 \
  --delete --journal retention.jsonl
```

This irreversibly removes the source root disks. Use the original manifest
and a completed version 2 journal from `--retain`. Older journals lack
config digests and are rejected. All guests must be stopped. The command
checks the sealed configs, carrier slots, storage inventory, and absence of
source snapshots before deleting anything. It rechecks each source and the
carrier before deletion. It does not use force or purge, delete unreferenced
disks, or touch the carrier, retained volumes, image archives, or journal.

Do not modify these guests or their storage concurrently: the Proxmox
delete endpoint does not accept a config digest. On failure, inspect the
reported confirmed deletions and current state; automatic resume of partial
deletion is not implemented.

#### Restore a Retained Service

```bash
pvetui --profile pve2 stacks restore stack.yaml redis --journal retention.jsonl \
  --destination-vmid 2120
pvetui --profile pve2 stacks restore stack.yaml redis --journal retention.jsonl \
  --destination-vmid 2120 --yes
```

Keep the original service VMID and one declared mount in the manifest. The
original VMID must be free and the journaled data must still be in its unused
carrier slot. Restore is same-node and LVM-thin only. It creates a stopped
destination without allocating a fresh data disk, moves the retained volume
and reattaches it with the original mount options. The journal remains intact.

After success, update the manifest's service VMID to the destination and
run `stacks up` to start it. If restore stops partway through, inspect both
guests, then rerun with the same original manifest, journal and destination.
The command resumes only a matching stopped, staged guest with unambiguous
volume ownership; it does not overwrite existing mounts, start guests, or
delete anything. Do not change either guest or the volume concurrently.

## Replacement Trial

```bash
pvetui --profile pve2 stacks replace stack.yaml redis --candidate-vmid 2109
pvetui --profile pve2 stacks replace stack.yaml redis --candidate-vmid 2109 --yes
```

Keep the original service VMID in the manifest and set the desired candidate
image and runtime settings there. Shut down the source first. The trial
requires one owned managed data mount on LVM-thin and a free candidate VMID.
Without `--yes` it only previews. With confirmation it creates an unprivileged
candidate on the same node with a distinct hostname, parks the source,
reassigns the mount with both config digests, and starts the candidate.
Only the candidate's running state and mount are checked, not app readiness
or data compatibility. Take a verified backup before testing software that
could modify the data format.

This moves the only live volume, not a clone. It does not carry over an IP
address, promote the candidate, or delete either LXC. The parked source is
blocked from `stacks up`. After an error, inspect both VMIDs and the native
move task before attempting recovery. Do not run concurrent apply operations
during a trial or recovery.

### Roll Back a Trial

```bash
pvetui --profile pve2 stacks rollback stack.yaml redis --candidate-vmid 2109
pvetui --profile pve2 stacks rollback stack.yaml redis --candidate-vmid 2109 --yes
```

Use the same manifest with the original service VMID and mount path. Rollback
requires matching trial tags on both guests, an empty source data-mount
configuration, and the expected volume on the candidate. Apply gracefully
shuts down the candidate if it is running, moves the mount back using both
config digests, and verifies both configs before clearing the source's parked
and trial tags. Neither guest is deleted or started. Start the original with
`stacks up` after restoring its original image reference in the manifest.

Rollback returns the existing volume, not a snapshot; it does not undo data
format changes made by the candidate. Older trials without paired tags and
interrupted moves with ambiguous ownership require manual inspection.

### Promote a Verified Candidate

Verify the application and its data, then shut down the candidate gracefully.
Keep the original VMID in the manifest and use the candidate's image reference:

```bash
pvetui --profile pve2 stacks promote stack.yaml redis --candidate-vmid 2109
pvetui --profile pve2 stacks promote stack.yaml redis --candidate-vmid 2109 --yes
```

Promotion verifies the paired trial, data mount, and image reference. It renames
the stopped source to `pvetui-retired-<vmid>` and assigns the service hostname
and ownership tags to the stopped candidate. It does not move data, change
network configuration, start a guest, or delete the retired source. If the
candidate identity update fails after retirement, fix the reported error and
retry with the original manifest and the same candidate VMID.

After success, update that service's manifest VMID to the candidate ID before
running `stacks status` or `stacks up`. Trial rollback no longer applies after
promotion. DNS, address continuity, and application readiness are operator checks.
