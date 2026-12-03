package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/devnullvoid/pvetui/pkg/api/interfaces"
)

func TestConfigureLXCRuntime(t *testing.T) {
	for _, reject := range []bool{false, true} {
		requests := make(chan map[string]interface{}, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/nodes/pve2/lxc/104/config" {
				http.NotFound(w, r)
				return
			}
			switch r.Method {
			case http.MethodGet:
				_, _ = w.Write([]byte(`{"data":{"digest":"config-digest","env":"PATH=/bin\u0000VERSION=original\u0000KEEP=a=b"}}`))
			case http.MethodPut:
				var payload map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					http.Error(w, "bad JSON", http.StatusBadRequest)
					return
				}
				requests <- payload
				if reject {
					http.Error(w, "SET_ME=private-value", http.StatusBadRequest)
				}
			default:
				http.NotFound(w, r)
			}
		}))
		logger := &interfaces.NoOpLogger{}
		c := &Client{httpClient: NewHTTPClient(server.Client(), server.URL, logger), logger: logger, cache: &interfaces.NoOpCache{}}
		err := c.ConfigureLXCRuntime(t.Context(), "pve2", 104, LXCRuntimeOptions{
			Environment: map[string]string{"VERSION": "changed", "SET_ME": "private-value"},
			Entrypoint:  "/bin/echo ready",
		})
		server.Close()
		if reject {
			require.Error(t, err)
			require.NotContains(t, err.Error(), "private-value")
		} else {
			require.NoError(t, err)
		}
		select {
		case payload := <-requests:
			require.Equal(t, "KEEP=a=b\x00PATH=/bin\x00SET_ME=private-value\x00VERSION=changed", payload["env"])
			require.Equal(t, "config-digest", payload["digest"])
			require.Equal(t, "/bin/echo ready", payload["entrypoint"])
		default:
			t.Fatal("missing config update")
		}
	}
}

func TestAddLXCMounts(t *testing.T) {
	payload := make(map[string]interface{})
	mount := LXCMount{Storage: "local-lvm", SizeGB: 1, Target: "/data", Backup: true}
	require.NoError(t, addLXCMounts(payload, []LXCMount{mount}))
	require.Equal(t, "local-lvm:1,mp=/data,backup=1", payload["mp0"])
	require.Error(t, addLXCMounts(payload, []LXCMount{mount, mount}))
	mount.Target = "/data,ro=1"
	require.Error(t, addLXCMounts(payload, []LXCMount{mount}))
}
