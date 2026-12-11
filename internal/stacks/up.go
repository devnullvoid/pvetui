package stacks

import (
	"context"
	"fmt"

	"github.com/devnullvoid/pvetui/pkg/api"
)

// Backend performs synchronous deployment steps on the manifest's target node.
type Backend interface {
	CheckID(id int) error
	EnsureImage(ctx context.Context, storage, image, filename string) (string, error)
	Create(ctx context.Context, options api.LXCCreateOptions) error
	Configure(ctx context.Context, id int, options api.LXCRuntimeOptions) error
	Start(ctx context.Context, id int) error
}

// ScriptInstaller handles the opt-in installer path for a new stack LXC.
type ScriptInstaller interface {
	InstallStackScript(ctx context.Context, manifest Manifest, action Action, owner, sourceTag string) error
}

// Up applies a fresh plan sequentially. It never replaces or deletes guests.
// If setup fails after creation, the ownership tags allow a later run to resume.
func Up(ctx context.Context, backend Backend, manifest Manifest, plan []Action) ([]Action, error) {
	for _, action := range plan {
		if manifest.Services[action.Service].VMID == 0 {
			return nil, fmt.Errorf("service %s requires an explicit vmid for stacks up", action.Service)
		}
		switch action.Action {
		case "blocked", "replace-required":
			return nil, fmt.Errorf("service %s: %s (%s)", action.Service, action.Action, action.Reason)
		}
	}
	for _, action := range plan {
		if action.Action == "create" {
			if err := backend.CheckID(action.VMID); err != nil {
				return nil, fmt.Errorf("service %s VMID %d is not confirmed available: %w", action.Service, action.VMID, err)
			}
		}
	}

	results := make([]Action, 0, len(plan))
	for _, action := range plan {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		if err := applyService(ctx, backend, manifest, action); err != nil {
			return results, fmt.Errorf("service %s (VMID %d): %w", action.Service, action.VMID, err)
		}
		if action.Action != "unchanged" {
			action.Action = "started"
		}
		results = append(results, action)
	}
	return results, nil
}

func applyService(ctx context.Context, backend Backend, m Manifest, action Action) error {
	service := m.Services[action.Service]
	switch action.Action {
	case "unchanged":
		return nil
	case "create":
		owner, image := serviceTags(m.Name, action.Service, service.source())
		if service.Script != "" {
			installer, ok := backend.(ScriptInstaller)
			if !ok {
				return fmt.Errorf("community script installer is unavailable")
			}
			return installer.InstallStackScript(ctx, m, action, owner, image)
		}
		archive, err := backend.EnsureImage(ctx, service.sourceStorage(m.ImageStorage), service.source(), image)
		if err != nil {
			return fmt.Errorf("resolve container source: %w", err)
		}
		err = backend.Create(ctx, api.LXCCreateOptions{
			VMID: action.VMID, Hostname: action.Hostname, OSTemplate: archive,
			RootFSStorage: m.RootStorage, RootFSSizeGB: positiveOr(service.RootSizeGB, 8),
			Cores: positiveOr(service.Cores, 1), MemoryMB: positiveOr(service.MemoryMB, 512),
			Bridge: service.Bridge, Network: service.Network, Mounts: service.Mounts, Unprivileged: true,
			Tags: []string{owner, image},
		})
		if err != nil {
			return fmt.Errorf("create LXC: %w", err)
		}
	case "start":
	default:
		return fmt.Errorf("unexpected plan action %q", action.Action)
	}
	if len(service.Environment) != 0 || service.Entrypoint != "" {
		if err := backend.Configure(ctx, action.VMID, api.LXCRuntimeOptions{Environment: service.Environment, Entrypoint: service.Entrypoint}); err != nil {
			return fmt.Errorf("configure stopped LXC: %w", err)
		}
	}
	if err := backend.Start(ctx, action.VMID); err != nil {
		return fmt.Errorf("start LXC: %w", err)
	}
	return nil
}

func positiveOr(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}
