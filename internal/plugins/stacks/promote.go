package stacks

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/devnullvoid/pvetui/pkg/api"
)

const retiredTag = "pvetui-replacement-retired"

func retiredOwnerTag(owner string) string {
	return tag("pvetui-retired-", owner)
}

// PromotionBackend provides digest-guarded guest identity changes.
type PromotionBackend interface {
	ReadVolumeConfig(ctx context.Context, id int) (api.LXCVolumeConfig, error)
	SetIdentity(ctx context.Context, id int, digest, hostname, tags string) error
}

// PromoteReplacement assigns the stack identity to a verified stopped candidate.
// The original is renamed and retained. A retry can finish an interrupted handoff.
func PromoteReplacement(ctx context.Context, b PromotionBackend, m Manifest, guests []*api.VM, name string, candidate int, apply bool) (Replacement, error) {
	service, ok := m.Services[name]
	result := Replacement{Service: name, Source: service.VMID, Candidate: candidate, State: "promotion-planned"}
	if !ok || service.VMID < 100 || candidate < 100 || candidate > 999999999 || candidate == service.VMID || len(service.Mounts) != 1 {
		return result, fmt.Errorf("promotion requires a declared source VMID, one data mount, and a distinct candidate VMID")
	}
	for _, other := range m.Services {
		if other.VMID == candidate {
			return result, fmt.Errorf("candidate VMID is reserved by the stack")
		}
	}
	hostname := m.Name + "-" + name
	candidateHost := fmt.Sprintf("pvetui-replacement-%d", candidate)
	retiredHost := fmt.Sprintf("pvetui-retired-%d", service.VMID)
	owner, image := serviceTags(m.Name, name, service.source())
	pair := replacementTag(m.Name, name, service.VMID, candidate)
	seenSource, seenCandidate := false, false
	for _, guest := range guests {
		if guest == nil {
			continue
		}
		switch guest.ID {
		case service.VMID, candidate:
			if guest.Type != api.VMTypeLXC || guest.Template || guest.Status != api.VMStatusStopped {
				return result, fmt.Errorf("source and candidate must both be stopped LXCs")
			}
			if guest.ID == service.VMID {
				seenSource = true
			} else {
				seenCandidate = true
			}
		default:
			if strings.EqualFold(guest.Name, hostname) || strings.EqualFold(guest.Name, retiredHost) ||
				hasTag(strings.Split(guest.Tags, ";"), owner) {
				return result, fmt.Errorf("another guest conflicts with the promotion")
			}
		}
	}
	if !seenSource || !seenCandidate {
		return result, fmt.Errorf("source or candidate is missing from the target node")
	}
	source, err := b.ReadVolumeConfig(ctx, service.VMID)
	if err != nil {
		return result, err
	}
	target, err := b.ReadVolumeConfig(ctx, candidate)
	if err != nil {
		return result, err
	}
	sourceTags, targetTags := strings.Split(source.Tags, ";"), strings.Split(target.Tags, ";")
	if !source.Unprivileged || !target.Unprivileged || len(source.Mounts) != 0 ||
		!hasTag(sourceTags, pair) || !hasTag(sourceTags, parkedTag) || countTags(sourceTags, "pvetui-trial-") != 1 ||
		countTags(targetTags, "pvetui-image-") != 1 || !hasTag(targetTags, image) {
		return result, fmt.Errorf("guest configurations do not match the expected trial and image")
	}
	retired := source.Hostname == retiredHost && hasTag(sourceTags, retiredTag) &&
		hasTag(sourceTags, retiredOwnerTag(owner)) && countTags(sourceTags, "pvetui-stack-") == 0
	if !retired && (source.Hostname != hostname || !hasTag(sourceTags, owner) || countTags(sourceTags, "pvetui-stack-") != 1 ||
		hasTag(sourceTags, retiredTag)) {
		return result, fmt.Errorf("source does not match the expected parked or retired LXC")
	}
	result.Mount, result.Volume, err = matchingDataMount(target, candidate, service.Mounts[0])
	if err != nil {
		return result, err
	}
	if retired && target.Hostname == hostname && hasTag(targetTags, owner) && countTags(targetTags, "pvetui-stack-") == 1 &&
		countTags(targetTags, "pvetui-trial-") == 0 && !hasTag(targetTags, parkedTag) {
		result.State = "promoted"
		return result, nil
	}
	if target.Hostname != candidateHost || !hasTag(targetTags, pair) || countTags(targetTags, "pvetui-trial-") != 1 ||
		countTags(targetTags, "pvetui-stack-") != 0 || hasTag(targetTags, parkedTag) || hasTag(targetTags, retiredTag) {
		return result, fmt.Errorf("candidate does not match the expected trial LXC")
	}
	if !apply {
		return result, nil
	}
	if !retired {
		sourceTags = slices.DeleteFunc(sourceTags, func(value string) bool { return value == owner })
		if err := b.SetIdentity(ctx, service.VMID, source.Digest, retiredHost, strings.Join(append(sourceTags, retiredTag, retiredOwnerTag(owner)), ";")); err != nil {
			return result, fmt.Errorf("retire source: %w", err)
		}
	}
	targetTags = slices.DeleteFunc(targetTags, func(value string) bool { return value == pair })
	if err := b.SetIdentity(ctx, candidate, target.Digest, hostname, strings.Join(append(targetTags, owner), ";")); err != nil {
		return result, fmt.Errorf("assign stack identity to candidate: %w", err)
	}
	result.State = "promoted"
	return result, nil
}
