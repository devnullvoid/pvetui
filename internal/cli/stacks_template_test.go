package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStageStackTemplate(t *testing.T) {
	const filename = "debian-test.tar.zst"
	const volume = "local:vztmpl/" + filename
	const upid = "UPID:pve:00001234:00000000:test:download:local:user@pam:"
	for _, tt := range []struct {
		name                     string
		existing, apply, appears bool
		matches                  int
		wantDownload, wantNeeded bool
		wantError                string
	}{
		{name: "existing", existing: true, apply: true},
		{name: "preview", matches: 1, wantNeeded: true},
		{name: "download", matches: 1, apply: true, appears: true, wantDownload: true, wantNeeded: true},
		{name: "missing", apply: true, wantError: "0 exact catalog matches"},
		{name: "ambiguous", apply: true, matches: 2, wantError: "2 exact catalog matches"},
		{name: "not visible after download", matches: 1, apply: true, wantDownload: true, wantError: "was not listed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var downloaded atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api2/json/access/ticket":
					_, _ = fmt.Fprint(w, authResponse)
				case "/api2/json/nodes/pve/storage/local/content":
					if tt.existing || (tt.appears && downloaded.Load()) {
						_, _ = fmt.Fprintf(w, `{"data":[{"volid":%q,"content":"vztmpl"}]}`, volume)
					} else {
						_, _ = fmt.Fprint(w, `{"data":[]}`)
					}
				case "/api2/json/nodes/pve/aplinfo":
					if r.Method == http.MethodPost {
						downloaded.Store(true)
						_, _ = fmt.Fprintf(w, `{"data":%q}`, upid)
						return
					}
					_, _ = fmt.Fprint(w, `{"data":[{"location":"system/other.tar.zst"}`)
					for range tt.matches {
						_, _ = fmt.Fprintf(w, `,{"location":%q}`, "system/"+filename)
					}
					_, _ = fmt.Fprint(w, `]}`)
				case "/api2/json/cluster/tasks":
					_, _ = fmt.Fprintf(w, `{"data":[{"upid":%q,"status":"OK","endtime":1700000060}]}`, upid)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			b := stackBackend{client: newTestClient(t, server.URL), node: "pve"}
			needed, err := b.stageStackTemplate(t.Context(), volume, tt.apply)
			if tt.wantError == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.wantError)
			}
			require.Equal(t, tt.wantDownload, downloaded.Load())
			require.Equal(t, tt.wantNeeded, needed)
		})
	}
}
