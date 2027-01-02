package extensions

import (
	"context"
	"fmt"
)

// ActionCall describes a same-package, local action invoked by an explicit UI gesture.
type ActionCall struct {
	Action string            `json:"action"`
	Values map[string]string `json:"values,omitempty"`
}

func (call ActionCall) bind(ctx context.Context, dir string, manifest Manifest) (func() error, error) {
	action, err := manifest.FindAction(call.Action)
	if err != nil {
		return nil, err
	}
	if !action.StructuredResult || action.Scope != "global" || len(action.HostOperations) != 0 || action.LocalTools || action.Profiles || action.LegacyProfileKey != "" {
		return nil, fmt.Errorf("UI action %q must be a local structured action", call.Action)
	}
	if err := action.ValidateValues(call.Values); err != nil {
		return nil, err
	}
	return func() error {
		var ok bool
		if err := Run(ctx, dir, action, Input{Values: call.Values}, &ok); err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("UI action %q did not acknowledge success", call.Action)
		}
		return nil
	}, nil
}
