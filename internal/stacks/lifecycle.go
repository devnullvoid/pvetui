package stacks

import (
	"context"
	"fmt"

	"github.com/devnullvoid/pvetui/pkg/api"
)

// Status reports live guest states using ownership metadata, independently of
// image drift and storage availability. Missing means absent on the target node.
func Status(manifest Manifest, guests []*api.VM) []Action {
	results := make([]Action, 0, len(manifest.Services))
	for _, name := range serviceNames(manifest) {
		service := manifest.Services[name]
		expected := Action{Service: name, Hostname: manifest.Name + "-" + name, Image: service.Image, Template: service.Template, Script: service.Script, VMID: service.VMID}
		results = append(results, inspectService(manifest.Name, expected, guests))
	}
	return results
}

func inspectService(stack string, expected Action, guests []*api.VM) Action {
	owned, reason := findOwned(stack, expected, guests)
	switch {
	case reason != "":
		expected.Action, expected.Reason = "blocked", reason
	case owned == nil:
		expected.Action, expected.Reason = "missing", "not found on the target node"
	default:
		expected.VMID, expected.Action = owned.ID, owned.Status
		if expected.Action == "" {
			expected.Action = "unknown"
		}
		expected.Reason = ""
	}
	return expected
}

// StopBackend supplies fresh node inventory and waits for graceful shutdown.
type StopBackend interface {
	ListGuests(ctx context.Context) ([]*api.VM, error)
	Shutdown(ctx context.Context, id int) error
}

// Stop shuts down running services without deleting anything. It validates all
// ownership before any shutdown and checks each guest again before acting.
func Stop(ctx context.Context, backend StopBackend, manifest Manifest, guests []*api.VM) ([]Action, error) {
	status := Status(manifest, guests)
	for _, service := range status {
		if manifest.Services[service.Service].VMID == 0 {
			return nil, fmt.Errorf("service %s requires an explicit vmid for stacks stop", service.Service)
		}
		switch service.Action {
		case api.VMStatusRunning, api.VMStatusStopped, "missing":
		default:
			return nil, fmt.Errorf("service %s (VMID %d) cannot be stopped: %s %s", service.Service, service.VMID, service.Action, service.Reason)
		}
	}
	for i, service := range status {
		if err := ctx.Err(); err != nil {
			return status[:i], err
		}
		if service.Action != api.VMStatusRunning {
			continue
		}
		fresh, err := backend.ListGuests(ctx)
		if err != nil {
			return status[:i], fmt.Errorf("recheck service %s: %w", service.Service, err)
		}
		current := inspectService(manifest.Name, service, fresh)
		switch current.Action {
		case api.VMStatusRunning:
			if err := backend.Shutdown(ctx, current.VMID); err != nil {
				return status[:i], fmt.Errorf("shut down service %s (VMID %d): %w", service.Service, current.VMID, err)
			}
			current.Action = api.VMStatusStopped
		case api.VMStatusStopped:
		default:
			return status[:i], fmt.Errorf("service %s (VMID %d) changed before shutdown: %s %s", service.Service, service.VMID, current.Action, current.Reason)
		}
		status[i] = current
	}
	return status, nil
}
