package commandrunner

// TargetType represents where the command will be executed
type TargetType string

const (
	TargetHost      TargetType = "host"
	TargetContainer TargetType = "container"
	TargetVM        TargetType = "vm"
)

// Validator handles command whitelist validation
type Validator struct {
	config Config
}

// NewValidator creates a new command validator
func NewValidator(config Config) *Validator {
	return &Validator{
		config: config,
	}
}

// GetAllowedCommands returns the list of allowed commands for a target type
func (v *Validator) GetAllowedCommands(targetType TargetType) []string {
	switch targetType {
	case TargetHost:
		return v.config.AllowedCommands.Host
	case TargetContainer:
		return v.config.AllowedCommands.Container
	case TargetVM:
		return v.config.AllowedCommands.VM
	default:
		return nil
	}
}

// GetAllowedVMCommands returns the whitelist for a VM after considering its OS.
func (v *Validator) GetAllowedVMCommands(osType string) []string {
	return append([]string{}, v.allowedCommandsForVM(osType)...)
}

func (v *Validator) allowedCommandsForVM(osType string) []string {
	switch detectOSFamily(osType) {
	case OSFamilyWindows:
		if len(v.config.AllowedCommands.VMWindows) > 0 {
			return v.config.AllowedCommands.VMWindows
		}
	case OSFamilyLinux:
		if len(v.config.AllowedCommands.VMLinux) > 0 {
			return v.config.AllowedCommands.VMLinux
		}
	}
	return v.config.AllowedCommands.VM
}
