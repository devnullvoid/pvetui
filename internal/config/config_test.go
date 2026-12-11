package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const testDefaultProfile = "default"

func TestTUIPreferences(t *testing.T) {
	cfg := NewConfig()
	cfg.SetDefaults()
	assert.True(t, cfg.ConfirmQuit)
	assert.Equal(t, "nodes", cfg.StartupPage)
	assert.False(t, cfg.QuietStartup)
	assert.Equal(t, AutoRefreshConfig{Interval: 10}, cfg.AutoRefresh)

	path := filepath.Join(t.TempDir(), "preferences.yaml")
	require.NoError(t, os.WriteFile(path, []byte("confirm_quit: false\nstartup_page: guests\nquiet_startup: true\nauto_refresh:\n  enabled: true\n  interval: 30\n"), 0o600))
	require.NoError(t, cfg.MergeWithFile(path))
	cfg.SetDefaults()
	assert.False(t, cfg.ConfirmQuit)
	assert.Equal(t, "guests", cfg.StartupPage)
	assert.True(t, cfg.QuietStartup)
	assert.Equal(t, AutoRefreshConfig{Enabled: true, Interval: 30}, cfg.AutoRefresh)

	data, err := yaml.Marshal(cfg)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	reloaded := NewConfig()
	require.NoError(t, reloaded.MergeWithFile(path))
	assert.Equal(t, cfg.ConfirmQuit, reloaded.ConfirmQuit)
	assert.Equal(t, cfg.StartupPage, reloaded.StartupPage)
	assert.Equal(t, cfg.QuietStartup, reloaded.QuietStartup)
	assert.Equal(t, cfg.AutoRefresh, reloaded.AutoRefresh)

	for _, interval := range []string{"0", "-1", "4"} {
		require.NoError(t, os.WriteFile(path, []byte("auto_refresh:\n  interval: "+interval+"\n"), 0o600))
		require.ErrorContains(t, reloaded.MergeWithFile(path), "at least 5 seconds")
	}
	for _, page := range []string{"nodes", "guests", "tasks", "storage", "invalid"} {
		t.Run(page, func(t *testing.T) {
			c := NewConfig()
			c.Addr, c.User, c.Password = "https://example.com:8006", "root", "test"
			c.StartupPage = page
			if page == "invalid" {
				require.ErrorContains(t, c.Validate(), "invalid startup_page")
			} else {
				require.NoError(t, c.Validate())
			}
		})
	}
}

func TestNewConfig(t *testing.T) {
	tests := []struct {
		name     string
		envVars  map[string]string
		expected *Config
	}{
		{
			name:    "empty environment",
			envVars: map[string]string{},
			expected: &Config{
				Realm:   "pam",
				ApiPath: "/api2/json",
			},
		},
		{
			name: "all environment variables set",
			envVars: map[string]string{
				"PVETUI_ADDR":                 "https://proxmox.example.com:8006",
				"PVETUI_USER":                 "testuser",
				"PVETUI_PASSWORD":             "testpass",
				"PVETUI_TOKEN_ID":             "testtoken",
				"PVETUI_TOKEN_SECRET":         "testsecret",
				"PVETUI_REALM":                "ldap",
				"PVETUI_API_PATH":             "/api2/json/custom",
				"PVETUI_INSECURE":             "true",
				"PVETUI_SSH_USER":             "sshuser",
				"PVETUI_SSH_JUMPHOST_ADDR":    "jump.example.com",
				"PVETUI_SSH_JUMPHOST_USER":    "jumpuser",
				"PVETUI_SSH_JUMPHOST_KEYFILE": "/tmp/jump.key",
				"PVETUI_SSH_JUMPHOST_PORT":    "2222",
				"PVETUI_DEBUG":                "true",
				"PVETUI_CACHE_DIR":            "/tmp/cache",
				"PVETUI_AGE_DIR":              "/tmp/age",
				"PVETUI_CLI_DEFAULT_OUTPUT":   "table",
			},
			expected: &Config{
				Addr:        "https://proxmox.example.com:8006",
				User:        "testuser",
				Password:    "testpass",
				TokenID:     "testtoken",
				TokenSecret: "testsecret",
				Realm:       "ldap",
				ApiPath:     "/api2/json/custom",
				Insecure:    true,
				SSHUser:     "sshuser",
				SSHJumpHost: SSHJumpHost{
					Addr:    "jump.example.com",
					User:    "jumpuser",
					Keyfile: "/tmp/jump.key",
					Port:    2222,
				},
				Debug:    true,
				CacheDir: "/tmp/cache",
				AgeDir:   "/tmp/age",
				CLI: CLIConfig{
					DefaultOutput: "table",
				},
			},
		},
		{
			name: "boolean environment variables with different cases",
			envVars: map[string]string{
				"PVETUI_INSECURE": "TRUE",
				"PVETUI_DEBUG":    "True",
			},
			expected: &Config{
				Realm:    "pam",
				ApiPath:  "/api2/json",
				Insecure: true,
				Debug:    true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear environment
			clearProxmoxEnvVars()

			// Set test environment variables
			for key, value := range tt.envVars {
				os.Setenv(key, value)
			}

			// Create config
			config := NewConfig()

			// Verify results
			assert.Equal(t, tt.expected.Addr, config.Addr)
			assert.Equal(t, tt.expected.User, config.User)
			assert.Equal(t, tt.expected.Password, config.Password)
			assert.Equal(t, tt.expected.TokenID, config.TokenID)
			assert.Equal(t, tt.expected.TokenSecret, config.TokenSecret)
			assert.Equal(t, tt.expected.Realm, config.Realm)
			assert.Equal(t, tt.expected.ApiPath, config.ApiPath)
			assert.Equal(t, tt.expected.Insecure, config.Insecure)
			assert.Equal(t, tt.expected.SSHUser, config.SSHUser)
			assert.Equal(t, tt.expected.SSHJumpHost, config.SSHJumpHost)
			assert.Equal(t, tt.expected.Debug, config.Debug)
			assert.Equal(t, tt.expected.CacheDir, config.CacheDir)
			assert.Equal(t, tt.expected.CLI, config.CLI)

			// Clean up
			clearProxmoxEnvVars()
		})
	}
}

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name        string
		config      *Config
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid config with password auth",
			config: &Config{
				Addr:     "https://proxmox.example.com:8006",
				User:     "testuser",
				Password: "testpass",
			},
			expectError: false,
		},
		{
			name: "valid config with token auth",
			config: &Config{
				Addr:        "https://proxmox.example.com:8006",
				User:        "testuser",
				TokenID:     "testtoken",
				TokenSecret: "testsecret",
			},
			expectError: false,
		},
		{
			name: "missing address",
			config: &Config{
				User:     "testuser",
				Password: "testpass",
			},
			expectError: true,
			errorMsg:    "proxmox address required",
		},
		{
			name: "missing user",
			config: &Config{
				Addr:     "https://proxmox.example.com:8006",
				Password: "testpass",
			},
			expectError: true,
			errorMsg:    "proxmox username required",
		},
		{
			name: "missing authentication",
			config: &Config{
				Addr: "https://proxmox.example.com:8006",
				User: "testuser",
			},
			expectError: true,
			errorMsg:    "authentication required",
		},
		{
			name: "conflicting authentication methods",
			config: &Config{
				Addr:        "https://proxmox.example.com:8006",
				User:        "testuser",
				Password:    "testpass",
				TokenID:     "testtoken",
				TokenSecret: "testsecret",
			},
			expectError: true,
			errorMsg:    "conflicting authentication methods",
		},
		{
			name: "incomplete token auth - missing secret",
			config: &Config{
				Addr:    "https://proxmox.example.com:8006",
				User:    "testuser",
				TokenID: "testtoken",
			},
			expectError: true,
			errorMsg:    "authentication required",
		},
		{
			name: "incomplete token auth - missing ID",
			config: &Config{
				Addr:        "https://proxmox.example.com:8006",
				User:        "testuser",
				TokenSecret: "testsecret",
			},
			expectError: true,
			errorMsg:    "authentication required",
		},
		{
			name: "invalid cli default output",
			config: &Config{
				Addr:     "https://proxmox.example.com:8006",
				User:     "testuser",
				Password: "testpass",
				CLI: CLIConfig{
					DefaultOutput: "yaml",
				},
			},
			expectError: true,
			errorMsg:    "invalid cli.default_output",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.expectError {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errorMsg)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestConfig_MergeWithFile_CLI(t *testing.T) {
	tempFile, err := os.CreateTemp(t.TempDir(), "config-cli-*.yaml")
	require.NoError(t, err)
	defer os.Remove(tempFile.Name())

	content := `
cli:
  default_output: table
`

	_, err = tempFile.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, tempFile.Close())

	cfg := &Config{}
	require.NoError(t, cfg.MergeWithFile(tempFile.Name()))
	assert.Equal(t, "table", cfg.CLI.DefaultOutput)

	cfg.SetDefaults()
	assert.Equal(t, "table", cfg.CLI.DefaultOutput)
}

func TestExpandHomePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("home directory not available")
	}

	t.Run("tilde only", func(t *testing.T) {
		if got := ExpandHomePath("~"); got != home {
			t.Fatalf("expected %q, got %q", home, got)
		}
	})

	t.Run("tilde slash", func(t *testing.T) {
		expected := filepath.Join(home, "pvetui")
		if got := ExpandHomePath("~/pvetui"); got != expected {
			t.Fatalf("expected %q, got %q", expected, got)
		}
	})

	t.Run("tilde backslash", func(t *testing.T) {
		expected := filepath.Join(home, "pvetui")
		if got := ExpandHomePath("~\\pvetui"); got != expected {
			t.Fatalf("expected %q, got %q", expected, got)
		}
	})

	t.Run("no expansion", func(t *testing.T) {
		path := "/tmp/pvetui"
		if got := ExpandHomePath(path); got != path {
			t.Fatalf("expected %q, got %q", path, got)
		}
	})
}

func TestConfig_FindGroupProfileNameConflicts(t *testing.T) {
	tests := []struct {
		name     string
		config   *Config
		expected []string
	}{
		{
			name: "no conflicts",
			config: &Config{
				Profiles: map[string]ProfileConfig{
					"alpha": {Groups: []string{"group-a"}},
					"beta":  {Groups: []string{"group-b"}},
				},
			},
			expected: []string{},
		},
		{
			name: "single conflict",
			config: &Config{
				Profiles: map[string]ProfileConfig{
					"alpha": {Groups: []string{"alpha", "group-a"}},
					"beta":  {Groups: []string{"group-b"}},
				},
			},
			expected: []string{"alpha"},
		},
		{
			name: "multiple conflicts are sorted",
			config: &Config{
				Profiles: map[string]ProfileConfig{
					"zeta":  {Groups: []string{"zeta"}},
					"alpha": {Groups: []string{"alpha"}},
					"gamma": {Groups: []string{"zeta", "alpha"}},
				},
			},
			expected: []string{"alpha", "zeta"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conflicts := tt.config.FindGroupProfileNameConflicts()
			assert.Equal(t, tt.expected, conflicts)
		})
	}
}

func TestConfig_IsUsingTokenAuth(t *testing.T) {
	tests := []struct {
		name     string
		config   *Config
		expected bool
	}{
		{
			name: "using token auth",
			config: &Config{
				TokenID:     "testtoken",
				TokenSecret: "testsecret",
			},
			expected: true,
		},
		{
			name: "using password auth",
			config: &Config{
				Password: "testpass",
			},
			expected: false,
		},
		{
			name: "incomplete token auth - missing secret",
			config: &Config{
				TokenID: "testtoken",
			},
			expected: false,
		},
		{
			name: "incomplete token auth - missing ID",
			config: &Config{
				TokenSecret: "testsecret",
			},
			expected: false,
		},
		{
			name:     "empty config",
			config:   &Config{},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.config.IsUsingTokenAuth()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestConfig_GetAPIToken(t *testing.T) {
	config := &Config{
		User:        "testuser",
		Realm:       "pam",
		TokenID:     "testtoken",
		TokenSecret: "testsecret",
	}

	expected := "PVEAPIToken=testuser@pam!testtoken=testsecret"
	result := config.GetAPIToken()
	assert.Equal(t, expected, result)
}

func TestConfig_MergeWithFile(t *testing.T) {
	// Create a temporary directory for test files
	tempDir := t.TempDir()

	tests := []struct {
		name           string
		initialConfig  *Config
		fileContent    string
		expectedConfig *Config
		expectError    bool
	}{
		{
			name: "merge with valid YAML file",
			initialConfig: &Config{
				Addr: "https://initial.example.com:8006",
				User: "initialuser",
			},
			fileContent: `
addr: "https://merged.example.com:8006"
password: "mergedpass"
debug: true
insecure: true
`,
			expectedConfig: &Config{
				Addr:     "https://merged.example.com:8006",
				User:     "initialuser", // Should keep initial value
				Password: "mergedpass",
				Debug:    true,
				Insecure: true,
			},
			expectError: false,
		},
		{
			name: "merge with empty file path",
			initialConfig: &Config{
				Addr: "https://initial.example.com:8006",
				User: "initialuser",
			},
			fileContent: "",
			expectedConfig: &Config{
				Addr: "https://initial.example.com:8006",
				User: "initialuser",
			},
			expectError: false,
		},
		{
			name: "merge with invalid YAML",
			initialConfig: &Config{
				Addr: "https://initial.example.com:8006",
			},
			fileContent: `
invalid: yaml: content:
  - malformed
`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var filePath string

			if tt.fileContent != "" {
				// Create temporary file
				file, err := os.CreateTemp(tempDir, "config-*.yml")
				require.NoError(t, err)
				defer os.Remove(file.Name())

				_, err = file.WriteString(tt.fileContent)
				require.NoError(t, err)
				file.Close()

				filePath = file.Name()
			}

			// Test merge
			err := tt.initialConfig.MergeWithFile(filePath)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)

				if tt.expectedConfig != nil {
					// After migration, check profile-based values instead of legacy fields
					if len(tt.initialConfig.Profiles) > 0 {
						// Check profile-based configuration
						defaultProfile, exists := tt.initialConfig.Profiles["default"]
						assert.True(t, exists, "Default profile should exist after migration")
						assert.Equal(t, tt.expectedConfig.Addr, defaultProfile.Addr)
						assert.Equal(t, tt.expectedConfig.User, defaultProfile.User)
						assert.Equal(t, tt.expectedConfig.Password, defaultProfile.Password)
						assert.Equal(t, tt.expectedConfig.Insecure, defaultProfile.Insecure)
					} else {
						// Check legacy fields (if no migration occurred)
						assert.Equal(t, tt.expectedConfig.Addr, tt.initialConfig.Addr)
						assert.Equal(t, tt.expectedConfig.User, tt.initialConfig.User)
						assert.Equal(t, tt.expectedConfig.Password, tt.initialConfig.Password)
						assert.Equal(t, tt.expectedConfig.Insecure, tt.initialConfig.Insecure)
					}
					assert.Equal(t, tt.expectedConfig.Debug, tt.initialConfig.Debug)
				}
			}
		})
	}
}

func TestConfig_MergeWithFile_Plugins(t *testing.T) {
	tempFile, err := os.CreateTemp(t.TempDir(), "config-*.yaml")
	require.NoError(t, err)
	defer os.Remove(tempFile.Name())

	content := `
plugins:
  enabled:
    - alpha
    - beta
`

	_, err = tempFile.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, tempFile.Close())

	cfg := &Config{}
	require.NoError(t, cfg.MergeWithFile(tempFile.Name()))

	assert.Equal(t, []string{"alpha", "beta"}, cfg.Plugins.Enabled)

	cfg.SetDefaults()
	assert.Equal(t, []string{"alpha", "beta"}, cfg.Plugins.Enabled)
}

func TestConfig_MergeWithFile_PluginsEmpty(t *testing.T) {
	tempFile, err := os.CreateTemp(t.TempDir(), "config-empty-*.yaml")
	require.NoError(t, err)
	defer os.Remove(tempFile.Name())

	content := `
plugins:
  enabled: []
`

	_, err = tempFile.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, tempFile.Close())

	cfg := &Config{}
	require.NoError(t, cfg.MergeWithFile(tempFile.Name()))

	assert.Empty(t, cfg.Plugins.Enabled)

	cfg.SetDefaults()
	assert.Empty(t, cfg.Plugins.Enabled)
}

func TestConfig_MergeWithFile_PluginsAnsible(t *testing.T) {
	tempFile, err := os.CreateTemp(t.TempDir(), "config-ansible-*.yaml")
	require.NoError(t, err)
	defer os.Remove(tempFile.Name())

	content := `
plugins:
  enabled:
    - ansible
  ansible:
    inventory_format: ini
    inventory_style: expanded
    inventory_vars:
      ansible_python_interpreter: /usr/bin/python3
      ansible_become: "true"
    default_user: automation
    default_password: secret123
    ssh_private_key_file: ~/.ssh/id_ed25519
    default_limit_mode: all
    ask_pass: true
    ask_become_pass: true
    extra_args:
      - --forks
      - "20"
    bootstrap:
      enabled: true
      username: ansible
      uid: 1001
      shell: /bin/bash
      create_home: true
      exclude_windows_guests: true
      ssh_public_key_file: ~/.ssh/id_ed25519.pub
      install_authorized_key: true
      set_password: true
      password: bootstrap-secret
      grant_sudo_nopasswd: true
      sudoers_file_mode: "0440"
      dry_run_default: true
      parallelism: 12
      timeout: 3m
      fail_fast: false
`

	_, err = tempFile.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, tempFile.Close())

	cfg := &Config{}
	require.NoError(t, cfg.MergeWithFile(tempFile.Name()))
	cfg.SetDefaults()

	assert.Equal(t, []string{"ansible"}, cfg.Plugins.Enabled)
	assert.Equal(t, "ini", cfg.Plugins.Ansible.InventoryFormat)
	assert.Equal(t, "expanded", cfg.Plugins.Ansible.InventoryStyle)
	assert.Equal(t, "/usr/bin/python3", cfg.Plugins.Ansible.InventoryVars["ansible_python_interpreter"])
	assert.Equal(t, "true", cfg.Plugins.Ansible.InventoryVars["ansible_become"])
	assert.Equal(t, "automation", cfg.Plugins.Ansible.DefaultUser)
	assert.Equal(t, "secret123", cfg.Plugins.Ansible.DefaultPassword)
	assert.Contains(t, cfg.Plugins.Ansible.SSHPrivateKeyFile, ".ssh")
	assert.Equal(t, "all", cfg.Plugins.Ansible.DefaultLimitMode)
	assert.True(t, cfg.Plugins.Ansible.AskPass)
	assert.True(t, cfg.Plugins.Ansible.AskBecomePass)
	assert.Equal(t, []string{"--forks", "20"}, cfg.Plugins.Ansible.ExtraArgs)
	assert.True(t, cfg.Plugins.Ansible.Bootstrap.Enabled)
	assert.Equal(t, "ansible", cfg.Plugins.Ansible.Bootstrap.Username)
	assert.Equal(t, 1001, cfg.Plugins.Ansible.Bootstrap.UID)
	assert.Equal(t, "/bin/bash", cfg.Plugins.Ansible.Bootstrap.Shell)
	assert.True(t, cfg.Plugins.Ansible.Bootstrap.CreateHome)
	assert.True(t, cfg.Plugins.Ansible.Bootstrap.ExcludeWindowsGuests)
	assert.Contains(t, cfg.Plugins.Ansible.Bootstrap.SSHPublicKeyFile, ".ssh")
	assert.True(t, cfg.Plugins.Ansible.Bootstrap.InstallAuthorizedKey)
	assert.True(t, cfg.Plugins.Ansible.Bootstrap.SetPassword)
	assert.Equal(t, "bootstrap-secret", cfg.Plugins.Ansible.Bootstrap.Password)
	assert.True(t, cfg.Plugins.Ansible.Bootstrap.GrantSudoNOPASSWD)
	assert.Equal(t, "0440", cfg.Plugins.Ansible.Bootstrap.SudoersFileMode)
	assert.True(t, cfg.Plugins.Ansible.Bootstrap.DryRunDefault)
	assert.Equal(t, 12, cfg.Plugins.Ansible.Bootstrap.Parallelism)
	assert.Equal(t, "3m", cfg.Plugins.Ansible.Bootstrap.Timeout)
	assert.False(t, cfg.Plugins.Ansible.Bootstrap.FailFast)
}

func TestConfig_MergeWithFile_AnsibleBootstrapExcludeWindowsGuestsFalse(t *testing.T) {
	tempFile, err := os.CreateTemp("", "config-ansible-bootstrap-windows-*.yaml")
	require.NoError(t, err)
	defer os.Remove(tempFile.Name())

	content := `
plugins:
  ansible:
    bootstrap:
      exclude_windows_guests: false
`

	_, err = tempFile.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, tempFile.Close())

	cfg := NewConfig()
	require.True(t, cfg.Plugins.Ansible.Bootstrap.ExcludeWindowsGuests)

	require.NoError(t, cfg.MergeWithFile(tempFile.Name()))
	cfg.SetDefaults()

	assert.False(t, cfg.Plugins.Ansible.Bootstrap.ExcludeWindowsGuests)
}

func TestConfig_MergeWithEncryptedFile(t *testing.T) {
	if _, err := exec.LookPath("sops"); err != nil {
		t.Skip("sops binary not available")
	}

	if os.Getenv("CI") != "" {
		t.Skip("Skipping encrypted file test in CI environment")
	}

	tempDir := t.TempDir()

	id, err := age.GenerateX25519Identity() //nolint:staticcheck // SA1019: Exercise compatibility with a legacy SOPS key.
	require.NoError(t, err)

	keyPath := filepath.Join(tempDir, "key.txt")
	require.NoError(t, os.WriteFile(keyPath, []byte(id.String()), 0o600))

	plainPath := filepath.Join(tempDir, "plain.yaml")
	require.NoError(t, os.WriteFile(plainPath, []byte("addr: https://enc.example.com\nuser: encuser\n"), 0o600))

	// nolint:gosec // This is test code with controlled input
	cmd := exec.Command("sops", "--encrypt", "--input-type", "yaml", "--output-type", "yaml", "--age", id.Recipient().String(), plainPath)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Skipf("sops encryption failed: %v\nstderr: %s", err, string(out))
	}

	encPath := filepath.Join(tempDir, "config.enc.yaml")
	require.NoError(t, os.WriteFile(encPath, out, 0o600))

	cfg := &Config{}
	err = cfg.MergeWithFile(encPath)
	require.NoError(t, err)
	assert.Equal(t, "https://enc.example.com", cfg.Addr)
	assert.Equal(t, "encuser", cfg.User)
}

func TestConfig_SetDefaults(t *testing.T) {
	config := &Config{}
	config.SetDefaults()

	// Test that cache directory is set to XDG-compliant path
	assert.NotEmpty(t, config.CacheDir)
	assert.Contains(t, config.CacheDir, "pvetui")
	assert.Empty(t, config.Plugins.Enabled)
	assert.Equal(t, "yaml", config.Plugins.Ansible.InventoryFormat)
	assert.Equal(t, "compact", config.Plugins.Ansible.InventoryStyle)
	assert.Equal(t, "selection", config.Plugins.Ansible.DefaultLimitMode)
	assert.Equal(t, "ansible", config.Plugins.Ansible.Bootstrap.Username)
	assert.Equal(t, "/bin/bash", config.Plugins.Ansible.Bootstrap.Shell)
	assert.Equal(t, "0440", config.Plugins.Ansible.Bootstrap.SudoersFileMode)
	assert.Equal(t, "2m", config.Plugins.Ansible.Bootstrap.Timeout)
	assert.Equal(t, 10, config.Plugins.Ansible.Bootstrap.Parallelism)
	assert.Equal(t, "Ctrl+f", config.KeyBindings.AdvancedGuestFilter)
	assert.Equal(t, "json", config.CLI.DefaultOutput)
}

func TestNewConfigDoesNotSeedDefaultProfile(t *testing.T) {
	cfg := NewConfig()

	assert.Empty(t, cfg.DefaultProfile)
}

func TestConfig_MergeWithFile_AdvancedGuestFilterBinding(t *testing.T) {
	tempFile, err := os.CreateTemp("", "config-advanced-filter-key-*.yaml")
	require.NoError(t, err)
	defer os.Remove(tempFile.Name())

	yamlContent := `
key_bindings:
  advanced_guest_filter: "Alt+f"
`
	_, err = tempFile.WriteString(yamlContent)
	require.NoError(t, err)
	require.NoError(t, tempFile.Close())

	cfg := NewConfig()
	require.NoError(t, cfg.MergeWithFile(tempFile.Name()))
	cfg.SetDefaults()

	assert.Equal(t, "Alt+f", cfg.KeyBindings.AdvancedGuestFilter)
}

func TestConfig_MergeWithFile_GlobalMenuExplicitEmptyDisablesShortcut(t *testing.T) {
	tempFile, err := os.CreateTemp("", "config-global-menu-*.yaml")
	require.NoError(t, err)
	defer os.Remove(tempFile.Name())

	yamlContent := `
key_bindings:
  global_menu: ""
`
	_, err = tempFile.WriteString(yamlContent)
	require.NoError(t, err)
	require.NoError(t, tempFile.Close())

	cfg := NewConfig()
	require.Equal(t, "Ctrl+g", cfg.KeyBindings.GlobalMenu)

	require.NoError(t, cfg.MergeWithFile(tempFile.Name()))
	cfg.SetDefaults()

	assert.Equal(t, "", cfg.KeyBindings.GlobalMenu)
}

// testXDGPathHelper runs tests for XDG path functions with common setup and teardown.
func testXDGPathHelper(t *testing.T, envVar string, testFunc func() string, expectedSuffix string) {
	// Save original environment
	originalEnv := os.Getenv(envVar)
	originalHome := os.Getenv("HOME")

	defer func() {
		os.Setenv(envVar, originalEnv)
		os.Setenv("HOME", originalHome)
	}()

	tests := []struct {
		name           string
		envValue       string
		home           string
		expectedSuffix string
	}{
		{
			name:           envVar + " set",
			envValue:       "/custom/path",
			home:           "/home/user",
			expectedSuffix: "/custom/path/pvetui",
		},
		{
			name:           "HOME set, no " + envVar,
			envValue:       "",
			home:           "/home/user",
			expectedSuffix: expectedSuffix,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv(envVar, tt.envValue)
			os.Setenv("HOME", tt.home)

			result := testFunc()
			assert.Equal(t, tt.expectedSuffix, result)
		})
	}
}

func TestGetXDGCacheDir(t *testing.T) {
	testXDGPathHelper(t, "XDG_CACHE_HOME", getXDGCacheDir, "/home/user/.cache/pvetui")
}

func TestGetXDGConfigDir(t *testing.T) {
	testXDGPathHelper(t, "XDG_CONFIG_HOME", getXDGConfigDir, "/home/user/.config/pvetui")
}

func TestGetCacheDir(t *testing.T) {
	testXDGPathHelper(t, "XDG_CACHE_HOME", getCacheDir, "/home/user/.cache/pvetui")
}

func TestGetConfigDir(t *testing.T) {
	testXDGPathHelper(t, "XDG_CONFIG_HOME", getConfigDir, "/home/user/.config/pvetui")
}

func TestValidateKeyBindings(t *testing.T) {
	t.Run("duplicate", func(t *testing.T) {
		kb := KeyBindings{SwitchView: "F1", NodesPage: "F1"}
		err := ValidateKeyBindings(kb)
		assert.Error(t, err)
	})

	t.Run("reserved", func(t *testing.T) {
		kb := KeyBindings{Menu: "h"}
		err := ValidateKeyBindings(kb)
		assert.Error(t, err)
	})

	t.Run("system reserved", func(t *testing.T) {
		kb := KeyBindings{Quit: "Ctrl+C"}
		err := ValidateKeyBindings(kb)
		assert.Error(t, err)
	})

	t.Run("valid", func(t *testing.T) {
		kb := KeyBindings{SwitchView: "Ctrl+A", NodesPage: "F1"}
		err := ValidateKeyBindings(kb)
		assert.NoError(t, err)
	})
}

func TestConfig_ProfileBasedConfiguration(t *testing.T) {
	tests := []struct {
		name        string
		config      *Config
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid profile-based config with password auth",
			config: &Config{
				Profiles: map[string]ProfileConfig{
					"default": {
						Addr:     "https://proxmox.example.com:8006",
						User:     "testuser",
						Password: "testpass",
					},
				},
				DefaultProfile: "default",
			},
			expectError: false,
		},
		{
			name: "valid profile-based config with token auth",
			config: &Config{
				Profiles: map[string]ProfileConfig{
					"default": {
						Addr:        "https://proxmox.example.com:8006",
						User:        "testuser",
						TokenID:     "testtoken",
						TokenSecret: "testsecret",
					},
				},
				DefaultProfile: "default",
			},
			expectError: false,
		},
		{
			name: "valid default group",
			config: &Config{
				Profiles: map[string]ProfileConfig{
					"p1": {
						Addr:     "https://p1.example.com:8006",
						User:     "testuser",
						Password: "testpass",
						Groups:   []string{"group1"},
					},
					"p2": {
						Addr:     "https://p2.example.com:8006",
						User:     "testuser",
						Password: "testpass",
						Groups:   []string{"group1"},
					},
				},
				DefaultProfile: "group1",
			},
			expectError: false,
		},
		{
			name: "missing default profile",
			config: &Config{
				Profiles: map[string]ProfileConfig{
					"profile1": {
						Addr:     "https://proxmox.example.com:8006",
						User:     "testuser",
						Password: "testpass",
					},
				},
				DefaultProfile: "nonexistent",
			},
			expectError: true,
			errorMsg:    "default profile 'nonexistent' not found",
		},
		{
			name: "default group member missing address",
			config: &Config{
				Profiles: map[string]ProfileConfig{
					"p1": {
						Addr:   "",
						User:   "testuser",
						Groups: []string{"group1"},
						// Missing auth too, but address error should surface first.
					},
					"p2": {
						Addr:     "https://p2.example.com:8006",
						User:     "testuser",
						Password: "testpass",
						Groups:   []string{"group1"},
					},
				},
				DefaultProfile: "group1",
			},
			expectError: true,
			errorMsg:    "proxmox address required in default profile group 'group1' (profile 'p1')",
		},
		{
			name: "empty profiles map",
			config: &Config{
				Profiles:       map[string]ProfileConfig{},
				DefaultProfile: "default",
			},
			expectError: true,
			errorMsg:    "proxmox address required: set via -addr flag, PVETUI_ADDR env var, or config file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.expectError {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errorMsg)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestConfig_MergeWithFile_ProfileBased(t *testing.T) {
	// Create a temporary directory for test files
	tempDir := t.TempDir()

	// Test merging with profile-based configuration
	initialConfig := &Config{
		Profiles: map[string]ProfileConfig{
			"default": {
				Addr: "https://initial.example.com:8006",
				User: "initialuser",
				SSHJumpHost: SSHJumpHost{
					Addr: "initial-jump.example.com",
				},
			},
		},
		DefaultProfile: "default",
	}

	fileContent := `
profiles:
  default:
    addr: "https://merged.example.com:8006"
    password: "mergedpass"
    ssh_jump_host:
      addr: "jump.example.com"
      user: "jumpuser"
      port: 2222
  secondary:
    addr: "https://secondary.example.com:8006"
    user: "secondaryuser"
    password: "secondarypass"
default_profile: "default"
debug: true
`

	// Create temporary file
	file, err := os.CreateTemp(tempDir, "config-*.yml")
	require.NoError(t, err)
	defer os.Remove(file.Name())

	_, err = file.WriteString(fileContent)
	require.NoError(t, err)
	file.Close()

	// Test merge
	err = initialConfig.MergeWithFile(file.Name())
	assert.NoError(t, err)

	// Verify profiles were merged correctly
	assert.Len(t, initialConfig.Profiles, 2)

	// Check default profile
	defaultProfile, exists := initialConfig.Profiles["default"]
	assert.True(t, exists)
	assert.Equal(t, "https://merged.example.com:8006", defaultProfile.Addr)
	assert.Equal(t, "initialuser", defaultProfile.User) // Should keep initial value
	assert.Equal(t, "mergedpass", defaultProfile.Password)
	assert.Equal(t, "jump.example.com", defaultProfile.SSHJumpHost.Addr)
	assert.Equal(t, "jumpuser", defaultProfile.SSHJumpHost.User)
	assert.Equal(t, 2222, defaultProfile.SSHJumpHost.Port)

	// Check secondary profile
	secondaryProfile, exists := initialConfig.Profiles["secondary"]
	assert.True(t, exists)
	assert.Equal(t, "https://secondary.example.com:8006", secondaryProfile.Addr)
	assert.Equal(t, "secondaryuser", secondaryProfile.User)
	assert.Equal(t, "secondarypass", secondaryProfile.Password)

	// Check global settings
	assert.True(t, initialConfig.Debug)
}

func TestConfig_MigrateLegacyToProfiles(t *testing.T) {
	// Test that legacy configuration gets migrated to profile-based
	cfg := &Config{
		Addr:      "https://test.example.com:8006",
		User:      "testuser",
		Password:  "testpass",
		Realm:     "pam",
		Insecure:  true,
		SSHUser:   "sshuser",
		VMSSHUser: "vmuser",
		SSHJumpHost: SSHJumpHost{
			Addr:    "jump.example.com",
			User:    "jumpuser",
			Keyfile: "/tmp/jump.key",
			Port:    2222,
		},
	}

	// Initially should have no profiles
	assert.Equal(t, 0, len(cfg.Profiles))
	assert.Equal(t, "", cfg.DefaultProfile)

	// Migrate should succeed
	migrated := cfg.MigrateLegacyToProfiles()
	assert.True(t, migrated)

	// Should now have a default profile
	assert.Equal(t, "default", cfg.DefaultProfile)
	assert.Equal(t, 1, len(cfg.Profiles))

	// Check that the default profile has the legacy values
	defaultProfile, exists := cfg.Profiles["default"]
	assert.True(t, exists)
	assert.Equal(t, "https://test.example.com:8006", defaultProfile.Addr)
	assert.Equal(t, "testuser", defaultProfile.User)
	assert.Equal(t, "testpass", defaultProfile.Password)
	assert.Equal(t, "pam", defaultProfile.Realm)
	assert.True(t, defaultProfile.Insecure)
	assert.Equal(t, "sshuser", defaultProfile.SSHUser)
	assert.Equal(t, "vmuser", defaultProfile.VMSSHUser)
	assert.Equal(t, "jump.example.com", defaultProfile.SSHJumpHost.Addr)
	assert.Equal(t, "jumpuser", defaultProfile.SSHJumpHost.User)
	assert.Equal(t, "/tmp/jump.key", defaultProfile.SSHJumpHost.Keyfile)
	assert.Equal(t, 2222, defaultProfile.SSHJumpHost.Port)

	// Legacy fields should be cleared
	assert.Equal(t, "", cfg.Addr)
	assert.Equal(t, "", cfg.User)
	assert.Equal(t, "", cfg.Password)
	assert.Equal(t, "", cfg.Realm)
	assert.False(t, cfg.Insecure)
	assert.Equal(t, "", cfg.SSHUser)
	assert.Equal(t, "", cfg.VMSSHUser)
	assert.Equal(t, SSHJumpHost{}, cfg.SSHJumpHost)
}

func TestConfig_MigrateLegacyToProfiles_NoLegacyFields(t *testing.T) {
	// Test that migration doesn't happen when no legacy fields are present
	cfg := &Config{
		Profiles:       make(map[string]ProfileConfig),
		DefaultProfile: "existing",
	}

	// Should not migrate when no legacy fields
	migrated := cfg.MigrateLegacyToProfiles()
	assert.False(t, migrated)

	// Should not have changed
	assert.Equal(t, "existing", cfg.DefaultProfile)
	assert.Equal(t, 0, len(cfg.Profiles))
}

func TestConfig_MigrateLegacyToProfiles_AlreadyHasProfiles(t *testing.T) {
	// Test that migration doesn't happen when profiles already exist
	cfg := &Config{
		Addr:     "https://legacy.example.com:8006",
		User:     "legacyuser",
		Password: "legacypass",
		Profiles: map[string]ProfileConfig{
			"existing": {
				Addr: "https://existing.example.com:8006",
				User: "existinguser",
			},
		},
		DefaultProfile: "existing",
	}

	// Should not migrate when profiles already exist
	migrated := cfg.MigrateLegacyToProfiles()
	assert.False(t, migrated)

	// Should not have changed
	assert.Equal(t, "existing", cfg.DefaultProfile)
	assert.Equal(t, 1, len(cfg.Profiles))
	assert.Equal(t, "https://legacy.example.com:8006", cfg.Addr) // Legacy fields preserved
}

func TestConfig_MergeWithFile_MigratesLegacyConfig(t *testing.T) {
	// Test that loading a legacy config file automatically migrates it
	legacyConfigContent := `
addr: "https://legacy.example.com:8006"
user: "legacyuser"
password: "legacypass"
realm: "pam"
insecure: true
ssh_user: "sshuser"
vm_ssh_user: "vmuser"
ssh_jump_host:
  addr: "jump.example.com"
  user: "jumpuser"
  keyfile: "/tmp/jump.key"
  port: 2222
debug: true
cache_dir: "/tmp/test-cache"
`

	// Create temporary config file
	tempDir := t.TempDir()
	configFile := filepath.Join(tempDir, "legacy-config.yml")
	err := os.WriteFile(configFile, []byte(legacyConfigContent), 0o644)
	require.NoError(t, err)

	// Load the legacy config
	cfg := NewConfig()
	err = cfg.MergeWithFile(configFile)
	require.NoError(t, err)

	// Should now have a default profile with the legacy values
	assert.Equal(t, "default", cfg.DefaultProfile)
	assert.Equal(t, 1, len(cfg.Profiles))

	defaultProfile, exists := cfg.Profiles["default"]
	assert.True(t, exists)
	assert.Equal(t, "https://legacy.example.com:8006", defaultProfile.Addr)
	assert.Equal(t, "legacyuser", defaultProfile.User)
	assert.Equal(t, "legacypass", defaultProfile.Password)
	assert.Equal(t, "pam", defaultProfile.Realm)
	assert.True(t, defaultProfile.Insecure)
	assert.Equal(t, "sshuser", defaultProfile.SSHUser)
	assert.Equal(t, "vmuser", defaultProfile.VMSSHUser)
	assert.Equal(t, "jump.example.com", defaultProfile.SSHJumpHost.Addr)
	assert.Equal(t, "jumpuser", defaultProfile.SSHJumpHost.User)
	assert.Equal(t, "/tmp/jump.key", defaultProfile.SSHJumpHost.Keyfile)
	assert.Equal(t, 2222, defaultProfile.SSHJumpHost.Port)

	// Legacy fields should be cleared
	assert.Equal(t, "", cfg.Addr)
	assert.Equal(t, "", cfg.User)
	assert.Equal(t, "", cfg.Password)
	assert.Equal(t, "", cfg.Realm)
	assert.False(t, cfg.Insecure)
	assert.Equal(t, "", cfg.SSHUser)
	assert.Equal(t, "", cfg.VMSSHUser)
	assert.Equal(t, SSHJumpHost{}, cfg.SSHJumpHost)

	// Global settings should be preserved
	assert.True(t, cfg.Debug)
	assert.Equal(t, "/tmp/test-cache", cfg.CacheDir)

	// Should validate successfully
	err = cfg.Validate()
	assert.NoError(t, err)
}

func TestConfigMarshalYAMLOmitsLegacyFieldsForProfiles(t *testing.T) {
	cfg := &Config{
		Profiles: map[string]ProfileConfig{
			"default": {
				Addr:     "https://example.test",
				User:     "root",
				Password: "secret",
			},
		},
		DefaultProfile: "default",
		ShowIcons:      true,
		Addr:           "https://legacy",
		User:           "legacy",
		Password:       "legacy-pass",
	}

	data, err := yaml.Marshal(cfg)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, yaml.Unmarshal(data, &decoded))

	if _, ok := decoded["addr"]; ok {
		t.Fatalf("expected legacy addr field to be omitted when profiles exist")
	}
	if _, ok := decoded["user"]; ok {
		t.Fatalf("expected legacy user field to be omitted when profiles exist")
	}
	assert.Equal(t, true, decoded["show_icons"])

	profiles, ok := decoded["profiles"].(map[string]any)
	require.True(t, ok, "profiles map should be present")
	defaultProfile, ok := profiles["default"].(map[string]any)
	require.True(t, ok, "default profile should exist")
	if _, ok := defaultProfile["addr"]; !ok {
		t.Fatalf("expected profile addr to remain serialized")
	}
}

func TestConfigMarshalYAMLIncludesLegacyFieldsWithoutProfiles(t *testing.T) {
	cfg := &Config{
		Addr:         "https://legacy",
		User:         "legacy",
		Password:     "legacy-pass",
		SSHKeyfile:   "~/.ssh/id_ed25519",
		VMSSHKeyfile: "~/.ssh/id_vm",
		SSHJumpHost: SSHJumpHost{
			Addr: "jump.example.com",
		},
	}

	data, err := yaml.Marshal(cfg)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, yaml.Unmarshal(data, &decoded))

	if _, ok := decoded["addr"]; !ok {
		t.Fatalf("expected legacy addr field to be serialized when no profiles exist")
	}
	assert.Equal(t, "~/.ssh/id_ed25519", decoded["ssh_keyfile"])
	assert.Equal(t, "~/.ssh/id_vm", decoded["vm_ssh_keyfile"])
	if _, ok := decoded["user"]; !ok {
		t.Fatalf("expected legacy user field to be serialized when no profiles exist")
	}
	if _, ok := decoded["ssh_jump_host"]; !ok {
		t.Fatalf("expected legacy ssh_jump_host field to be serialized when no profiles exist")
	}
}

// Helper function to clear all Proxmox environment variables.
func clearProxmoxEnvVars() {
	envVars := []string{
		"PVETUI_ADDR",
		"PVETUI_USER",
		"PVETUI_PASSWORD",
		"PVETUI_TOKEN_ID",
		"PVETUI_TOKEN_SECRET",
		"PVETUI_REALM",
		"PVETUI_API_PATH",
		"PVETUI_INSECURE",
		"PVETUI_SSH_USER",
		"PVETUI_SSH_JUMPHOST_ADDR",
		"PVETUI_SSH_JUMPHOST_USER",
		"PVETUI_SSH_JUMPHOST_KEYFILE",
		"PVETUI_SSH_JUMPHOST_PORT",
		"PVETUI_AGE_DIR",
		"PVETUI_DEBUG",
		"PVETUI_CACHE_DIR",
		"PVETUI_CLI_DEFAULT_OUTPUT",
	}

	for _, envVar := range envVars {
		os.Unsetenv(envVar)
	}
}

func TestMergeWithFileMarksCleartextSensitive(t *testing.T) {
	cfg := NewConfig()
	cfg.Profiles = make(map[string]ProfileConfig)
	cfg.DefaultProfile = testDefaultProfile

	content := `profiles:
    default:
        addr: https://local
        user: root
        password: secret
        token_id: id
        token_secret: secret
`
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	require.NoError(t, cfg.MergeWithFile(path))
	require.True(t, cfg.HasCleartextSensitiveData(), "expected cleartext detection when passwords are unencrypted")
}

func TestMergeWithFileMarksCleartextSensitiveForBootstrapPassword(t *testing.T) {
	cfg := NewConfig()
	cfg.Profiles = make(map[string]ProfileConfig)
	cfg.DefaultProfile = testDefaultProfile

	content := `plugins:
  ansible:
    bootstrap:
      set_password: true
      password: plain-bootstrap-secret
`
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	require.NoError(t, cfg.MergeWithFile(path))
	require.True(t, cfg.HasCleartextSensitiveData(), "expected cleartext detection for bootstrap password")
}

func TestMergeWithFileSkipsEncryptedSensitive(t *testing.T) {
	cfg := NewConfig()
	cfg.Profiles = make(map[string]ProfileConfig)
	cfg.DefaultProfile = testDefaultProfile

	content := `profiles:
    default:
        addr: https://local
        user: root
        password: age1:abc
        token_id: id
        token_secret: age1:def
`
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	require.NoError(t, cfg.MergeWithFile(path))
	require.False(t, cfg.HasCleartextSensitiveData(), "encrypted values should not trigger auto-encrypt")
}
