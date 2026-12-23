package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGuestAgentStatus(t *testing.T) {
	for _, tc := range []struct {
		name, config, want string
		running, responds  bool
	}{
		{"disabled", `{"data":{}}`, "disabled", true, false},
		{"unknown", "", "unknown", true, false},
		{"stopped and enabled", `{"data":{"agent":1}}`, "enabled", false, false},
		{"running and enabled", `{"data":{"agent":1}}`, "enabled", true, false},
		{"responds", `{"data":{"agent":"enabled=1,type=virtio"}}`, "running", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case testAPITicketPath:
					_, _ = w.Write([]byte(`{"data":{"ticket":"ticket","CSRFPreventionToken":"token","username":"user@pam"}}`))
				case "/api2/json/nodes/pve1/qemu/100/config":
					if tc.config == "" {
						w.WriteHeader(http.StatusForbidden)
						return
					}
					_, _ = w.Write([]byte(tc.config))
				case "/api2/json/nodes/pve1/qemu/100/agent/network-get-interfaces":
					if !tc.running {
						t.Error("queried agent on a stopped VM")
					}
					if !tc.responds {
						w.WriteHeader(http.StatusForbidden)
						return
					}
					_, _ = w.Write([]byte(`{"data":{"result":[]}}`))
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			client, err := NewClient(&MockConfig{Addr: server.URL, User: "user", Password: "password", Realm: "pam", Insecure: true})
			require.NoError(t, err)
			require.Equal(t, tc.want, client.GuestAgentStatus(t.Context(), "pve1", 100, tc.running))
		})
	}
}
