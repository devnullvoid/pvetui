package extensions

import (
	"testing"

	"github.com/devnullvoid/pvetui/internal/config"
)

func TestProfileConnectionReturnsOnlyRequestedActiveAuth(t *testing.T) {
	cfg := &config.Config{
		DefaultProfile: "default", ActiveProfile: "selected",
		Profiles: map[string]config.ProfileConfig{
			"default":  {Addr: "https://default", User: "default", Password: "default-password"},
			"selected": {Addr: "https://selected", User: "selected", TokenID: "tool", TokenSecret: "selected-token", Password: "unused"},
		},
	}
	for _, credentials := range []bool{false, true} {
		got, err := profileConnection(cfg, credentials)
		if err != nil || got.Address != "https://selected" || got.User != "selected" || got.TokenID != "tool" || got.Password != "" {
			t.Fatalf("unexpected connection data for include_credentials=%v: %v", credentials, err)
		}
		if (got.TokenSecret == "selected-token") != credentials {
			t.Fatalf("unexpected token projection for include_credentials=%v", credentials)
		}
	}
}
