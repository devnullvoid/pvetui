package communityscripts

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/devnullvoid/pvetui/internal/config"
)

func TestProfileInstallNetworkDefaults(t *testing.T) {
	defaults := config.CommunityScriptDefaults{
		Bridge: "vmbr0", IPv4: "dhcp", IPv6: "auto",
		DNSServers: "192.0.2.53,2001:db8::53", SearchDomain: "example.test",
	}
	env, configured, err := ProfileInstallEnv(defaults, []EnvOverride{{Name: "var_ipv6_method", Value: "none"}})
	require.NoError(t, err)
	require.True(t, configured)
	require.Equal(t, []EnvOverride{
		{Name: "var_brg", Value: "vmbr0"},
		{Name: "var_net", Value: "dhcp"},
		{Name: "var_ns", Value: defaults.DNSServers},
		{Name: "var_searchdomain", Value: "example.test"},
		{Name: "var_ipv6_method", Value: "none"},
	}, env)
	defaults.DNSServers = "not-an-ip"
	_, _, err = ProfileInstallEnv(defaults, nil)
	require.ErrorContains(t, err, "DNS servers must contain IP addresses")
}

func TestProfileInstallPublicKey(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	key, err := ssh.NewPublicKey(public)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "id_ed25519.pub")
	require.NoError(t, os.WriteFile(path, ssh.MarshalAuthorizedKey(key), 0o600))
	defaults := config.CommunityScriptDefaults{SSHPublicKeyFile: path}
	env, configured, err := ProfileInstallEnv(defaults, nil)
	require.NoError(t, err)
	require.True(t, configured)
	require.Len(t, env, 1)
	require.Equal(t, "var_ssh_authorized_key", env[0].Name)
	require.Equal(t, "[redacted]", RedactEnvOverrides(env)[0].Value)

	require.NoError(t, os.Remove(path))
	explicit := []EnvOverride{{Name: "var_ssh_authorized_keys", Value: "explicit key"}}
	env, _, err = ProfileInstallEnv(defaults, explicit)
	require.NoError(t, err)
	require.Equal(t, explicit, env)

	require.NoError(t, os.WriteFile(path, []byte("not a public key"), 0o600))
	_, _, err = ProfileInstallEnv(defaults, nil)
	require.ErrorContains(t, err, "one plain public key")
}
