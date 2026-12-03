# OCI LXC Stack Planning

Planning is CLI-only. It does not pull images, allocate volumes,
or start, stop, or replace guests.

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

Select a single connection profile explicitly. The planner checks that the node
is online and that image storage supports `vztmpl` and managed disk storage
supports `rootdir`. It does not contact registries or verify reachability,
bridge availability, registry credentials, or free capacity. Optional service
`environment` and `entrypoint` fields are validated but not echoed. Do not
put secrets in the stack file.

Proposed hostnames are `<stack>-<service>`. A matching name alone never grants
ownership: an untagged collision or ambiguous ownership is `blocked`. The plan
can propose `create`, `start`, or `unchanged`; a change to an owned guest's
recorded image reference is `replace-required`. The planner compares recorded
references, not registry digests behind mutable tags, and does not compare
existing runtime settings or disks for drift. Guests outside the declared
services are not pruned.

## Deploy

Choose unused, cluster-wide VMIDs and preview the plan before applying it:

```bash
pvetui --profile pve2 stacks up stack.yaml --yes
```

`up` requires a unique explicit VMID per service, checks all blockers and
unused IDs before making changes, then works in service-name order. It pulls
missing image archives into the selected storage and reuses archives named by
the image reference. A mutable tag is not automatically refreshed. Guests are
created unprivileged, with DHCP and nesting disabled. Bridge defaults to
`vmbr0`; omitted CPU, RAM, and root disk default to 1 core, 512 MiB, and 8 GiB.
Redis in the example listens only on a local Unix socket.

If a step fails, inspect the reported service and VMID, then run a new plan and
retry. A stopped, owned guest is configured before it starts; an already running
guest is left alone. Don't run concurrent deployments against the same stack.
There is no automatic rollback, service readiness check, or deletion. Managed
mounts are not automatically reattached to replacement guests.

## Inspect and Stop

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
