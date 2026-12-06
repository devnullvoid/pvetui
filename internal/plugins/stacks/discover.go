package stacks

import (
	"sort"
	"strings"

	"github.com/devnullvoid/pvetui/pkg/api"
)

// ObservedStack counts discovered stack members on a single node.
type ObservedStack struct {
	Name    string `json:"name"`
	Node    string `json:"node"`
	Running int    `json:"running"`
	Stopped int    `json:"stopped"`
	Other   int    `json:"other"`
}

// Discover groups visible LXCs whose hostname matches their stack ownership tag.
// It describes inventory only; it does not authorize actions or count missing services.
func Discover(guests []*api.VM) []ObservedStack {
	groups := make(map[[2]string]ObservedStack)
	for _, guest := range guests {
		name := observedStackName(guest)
		if name == "" {
			continue
		}
		key := [2]string{guest.Node, name}
		row := groups[key]
		row.Node, row.Name = guest.Node, name
		switch guest.Status {
		case api.VMStatusRunning:
			row.Running++
		case api.VMStatusStopped:
			row.Stopped++
		default:
			row.Other++
		}
		groups[key] = row
	}
	rows := make([]ObservedStack, 0, len(groups))
	for _, row := range groups {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Name == rows[j].Name {
			return rows[i].Node < rows[j].Node
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

// ObservedContainer describes a visible member of a stack, without config details.
type ObservedContainer struct {
	Service  string `json:"service"`
	Hostname string `json:"hostname"`
	Node     string `json:"node"`
	VMID     int    `json:"vmid"`
	Status   string `json:"status"`
}

// DiscoverContainers lists visible containers for an exact stack name.
func DiscoverContainers(guests []*api.VM, stack string) []ObservedContainer {
	rows := make([]ObservedContainer, 0)
	for _, guest := range guests {
		if name := observedStackName(guest); name == "" || name != stack {
			continue
		}
		rows = append(rows, ObservedContainer{
			Service: strings.TrimPrefix(guest.Name, stack+"-"), Hostname: guest.Name,
			Node: guest.Node, VMID: guest.ID, Status: guest.Status,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Node != rows[j].Node {
			return rows[i].Node < rows[j].Node
		}
		if rows[i].Service != rows[j].Service {
			return rows[i].Service < rows[j].Service
		}
		return rows[i].VMID < rows[j].VMID
	})
	return rows
}

func observedStackName(guest *api.VM) string {
	if guest == nil || guest.Template || guest.Type != api.VMTypeLXC || guest.Node == "" {
		return ""
	}
	return discoverName(guest.Name, strings.Split(guest.Tags, ";"))
}

func discoverName(hostname string, tags []string) string {
	if len(hostname) > 63 || countTags(tags, "pvetui-stack-") != 1 ||
		hasTag(tags, retiredTag) || countTags(tags, "pvetui-trial-") != 0 {
		return ""
	}
	match := ""
	for i, c := range hostname {
		if c != '-' || !slug.MatchString(hostname[:i]) || !slug.MatchString(hostname[i+1:]) {
			continue
		}
		owner, _ := serviceTags(hostname[:i], hostname[i+1:], "")
		if hasTag(tags, owner) {
			if match != "" {
				return ""
			}
			match = hostname[:i]
		}
	}
	return match
}
