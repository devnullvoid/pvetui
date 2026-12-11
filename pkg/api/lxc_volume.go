package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// LXCVolumeConfig contains the current fields needed for guarded volume moves.
type LXCVolumeConfig struct {
	Digest       string
	Hostname     string
	Tags         string
	Unprivileged bool
	RootFS       string
	Locked       bool
	Protected    bool
	Mounts       map[string]string
}

// ReadLXCVolumeConfig reads the current config without caching runtime values.
func (c *Client) ReadLXCVolumeConfig(ctx context.Context, node string, id int) (LXCVolumeConfig, error) {
	ctx, cancel := context.WithTimeout(ctx, DefaultAPITimeout)
	defer cancel()
	endpoint := fmt.Sprintf("/nodes/%s/lxc/%d/config?current=1", url.PathEscape(node), id)
	var response map[string]interface{}
	if err := c.httpClient.Get(ctx, endpoint, &response); err != nil {
		return LXCVolumeConfig{}, fmt.Errorf("could not read LXC %d volume configuration (response omitted)", id)
	}
	data, ok := response["data"].(map[string]interface{})
	if !ok || getString(data, "digest") == "" {
		return LXCVolumeConfig{}, fmt.Errorf("LXC %d configuration did not include a digest", id)
	}
	config := LXCVolumeConfig{
		Digest: getString(data, "digest"), Hostname: getString(data, "hostname"), Tags: getString(data, "tags"),
		Unprivileged: getBool(data, "unprivileged"), Mounts: make(map[string]string),
		RootFS: getString(data, "rootfs"), Locked: getString(data, "lock") != "", Protected: getBool(data, "protection"),
	}
	for key, value := range data {
		if strings.HasPrefix(key, "mp") || strings.HasPrefix(key, "unused") {
			if _, err := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(key, "mp"), "unused")); err == nil {
				config.Mounts[key], _ = value.(string)
			}
		}
	}
	return config, nil
}

// SetLXCTags updates tags only if the supplied guest configuration digest matches.
func (c *Client) SetLXCTags(ctx context.Context, node string, id int, digest, tags string) error {
	return c.updateLXCIdentity(ctx, node, id, digest, map[string]interface{}{"tags": tags})
}

// SetLXCIdentity changes a stopped guest's hostname and tags in one digest-guarded request.
func (c *Client) SetLXCIdentity(ctx context.Context, node string, id int, digest, hostname, tags string) error {
	return c.updateLXCIdentity(ctx, node, id, digest, map[string]interface{}{"hostname": hostname, "tags": tags})
}

func (c *Client) updateLXCIdentity(ctx context.Context, node string, id int, digest string, fields map[string]interface{}) error {
	if digest == "" {
		return fmt.Errorf("LXC tag update requires a config digest")
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultAPITimeout)
	defer cancel()
	endpoint := fmt.Sprintf("/nodes/%s/lxc/%d/config", url.PathEscape(node), id)
	fields["digest"] = digest
	return c.httpClient.Put(ctx, endpoint, fields, nil)
}

// MoveLXCDataMountTask queues a same-node reassignment of an attached data mount.
// Both config digests are required; rootfs and unused volumes are not accepted.
func (c *Client) MoveLXCDataMountTask(ctx context.Context, node string, source, target int, slot, sourceDigest, targetDigest string) (string, error) {
	if !validLXCDiskSlot(slot, "mp") {
		return "", fmt.Errorf("invalid attached data mount slot")
	}
	return c.moveLXCDataMountTask(ctx, node, source, target, slot, slot, sourceDigest, targetDigest)
}

// ParkLXCDataMountTask reassigns an attached mount to an unused carrier slot.
func (c *Client) ParkLXCDataMountTask(ctx context.Context, node string, source, target int, slot, unused, sourceDigest, targetDigest string) (string, error) {
	if !validLXCDiskSlot(slot, "mp") || !validLXCDiskSlot(unused, "unused") {
		return "", fmt.Errorf("retention requires an unused carrier slot")
	}
	return c.moveLXCDataMountTask(ctx, node, source, target, slot, unused, sourceDigest, targetDigest)
}

// TransferLXCUnusedVolumeTask reassigns an unused volume to an unused destination slot.
func (c *Client) TransferLXCUnusedVolumeTask(ctx context.Context, node string, source, target int, slot, destination, sourceDigest, targetDigest string) (string, error) {
	if !validLXCDiskSlot(slot, "unused") || !validLXCDiskSlot(destination, "unused") {
		return "", fmt.Errorf("retained volume transfer requires unused slots")
	}
	return c.moveLXCDataMountTask(ctx, node, source, target, slot, destination, sourceDigest, targetDigest)
}

// AttachLXCDataMount configures an existing volume at a data mount slot.
func (c *Client) AttachLXCDataMount(ctx context.Context, node string, id int, digest, slot, value string) error {
	if !validLXCDiskSlot(slot, "mp") || value == "" {
		return fmt.Errorf("invalid LXC data mount")
	}
	return c.updateLXCIdentity(ctx, node, id, digest, map[string]interface{}{slot: value})
}

func validLXCDiskSlot(slot, prefix string) bool {
	index, err := strconv.Atoi(strings.TrimPrefix(slot, prefix))
	return err == nil && index >= 0 && index < 256 && slot == prefix+strconv.Itoa(index)
}

func (c *Client) moveLXCDataMountTask(ctx context.Context, node string, source, target int, slot, targetSlot, sourceDigest, targetDigest string) (string, error) {
	if (!validLXCDiskSlot(slot, "mp") && !validLXCDiskSlot(slot, "unused")) ||
		source <= 0 || target <= 0 || source == target || sourceDigest == "" || targetDigest == "" {
		return "", fmt.Errorf("volume move requires distinct VMIDs, a data mount slot, and both config digests")
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultAPITimeout)
	defer cancel()
	endpoint := fmt.Sprintf("/nodes/%s/lxc/%d/move_volume", url.PathEscape(node), source)
	payload := map[string]interface{}{
		"volume": slot, "target-vmid": target, "target-volume": targetSlot, "digest": sourceDigest, "target-digest": targetDigest,
	}
	var response map[string]interface{}
	if err := c.httpClient.Post(ctx, endpoint, payload, &response); err != nil {
		return "", fmt.Errorf("queue LXC data mount move: %w", err)
	}
	return c.extractUPID(response)
}

// ListLXCOwnedVolumes reads uncached rootdir volume IDs for a guest on one storage.
func (c *Client) ListLXCOwnedVolumes(ctx context.Context, node, storage string, id int) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, DefaultAPITimeout)
	defer cancel()
	endpoint := fmt.Sprintf("/nodes/%s/storage/%s/content?content=rootdir&vmid=%d", url.PathEscape(node), url.PathEscape(storage), id)
	var response map[string]interface{}
	if err := c.httpClient.Get(ctx, endpoint, &response); err != nil {
		return nil, fmt.Errorf("list volumes on %s for VMID %d: %w", storage, id, err)
	}
	items, ok := response["data"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected volume inventory on %s", storage)
	}
	volumes := make([]string, 0, len(items))
	for _, item := range items {
		row, ok := item.(map[string]interface{})
		if !ok || getInt(row, "vmid") != id || !strings.HasPrefix(getString(row, "volid"), storage+":") {
			return nil, fmt.Errorf("could not confirm ownership in storage %s for VMID %d", storage, id)
		}
		volumes = append(volumes, getString(row, "volid"))
	}
	return volumes, nil
}
