package commandrunner

import (
	"slices"
	"testing"
)

func TestValidator_GetAllowedCommands(t *testing.T) {
	config := DefaultConfig()
	validator := NewValidator(config)

	tests := []struct {
		name       string
		targetType TargetType
		wantNil    bool
	}{
		{
			name:       "host commands",
			targetType: TargetHost,
			wantNil:    false,
		},
		{
			name:       "container commands",
			targetType: TargetContainer,
			wantNil:    false,
		},
		{
			name:       "vm commands",
			targetType: TargetVM,
			wantNil:    false,
		},
		{
			name:       "invalid target type",
			targetType: "invalid",
			wantNil:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commands := validator.GetAllowedCommands(tt.targetType)
			if (commands == nil) != tt.wantNil {
				t.Errorf("GetAllowedCommands() nil = %v, wantNil %v", commands == nil, tt.wantNil)
			}
		})
	}
}

func TestValidator_GetAllowedVMCommandsByOSType(t *testing.T) {
	config := DefaultConfig()
	config.AllowedCommands.VMLinux = []string{"linux-cmd"}
	config.AllowedCommands.VMWindows = []string{"Get-Service"}
	config.AllowedCommands.VM = []string{"fallback"}
	validator := NewValidator(config)

	linuxVM := "l26"
	if !slices.Contains(validator.GetAllowedVMCommands(linuxVM), "linux-cmd") {
		t.Fatal("expected linux command to be allowed")
	}

	windowsVM := "win11"
	if !slices.Contains(validator.GetAllowedVMCommands(windowsVM), "Get-Service") {
		t.Fatal("expected windows command to be allowed")
	}

	if slices.Contains(validator.GetAllowedVMCommands(windowsVM), "linux-cmd") {
		t.Fatalf("expected linux command to be rejected on windows VM")
	}

	defaultVM := "unknown"
	allowed := validator.GetAllowedVMCommands(defaultVM)
	if len(allowed) != 1 || allowed[0] != "fallback" {
		t.Fatalf("expected fallback VM commands, got %v", allowed)
	}
}
