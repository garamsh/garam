package bot_test

import (
	"context"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/bot"
)

// Of two Bots with a controller token, the one of a controller binding reports its presence and the one
// given its messages by an inbox reports nothing.
func TestRun_ReportsThePresenceOfABoundBotAndOfNoBotWithAnInboxAlone(t *testing.T) {
	for _, tc := range []struct {
		name  string
		bound bool
	}{{"bound", true}, {"an inbox alone", false}} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var reports []string
			garam := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				mu.Lock()
				defer mu.Unlock()
				reports = append(reports, r.Method+" "+r.URL.Path+" "+string(body))
				w.WriteHeader(http.StatusNoContent)
			}))
			t.Cleanup(garam.Close)
			reported := func() []string {
				mu.Lock()
				defer mu.Unlock()
				return append([]string(nil), reports...)
			}
			place := newConnector(t)
			f := newFiles(t)
			root := f.status + ".crt"
			writeFile(t, root, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: garam.Certificate().Raw})))
			bound(`"messageSourceUrl": "`+garam.URL+`", "messageOrigin": "https://garam.test", "trustFile": "`+root+`"`)(t, f)
			o := options(f)
			o.ConnectorURL, o.ConnectorTrustFile, o.CredentialFile = place.server.URL, place.trust, place.credential
			if tc.bound {
				o.ControllerBindingFile = bindingFile(f)
			} else {
				o.InboxDir = t.TempDir()
			}
			o.Sleep = func(ctx context.Context, d time.Duration) error {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(min(d, 10*time.Millisecond)):
					return nil
				}
			}
			stop := runInBackground(t, o)
			defer func() { require.NoError(t, stop()) }()
			require.Eventually(t, func() bool {
				credentials, _ := place.presented()
				return bot.Probe(f.status, time.Now()) == nil && len(credentials) > 0
			}, 5*time.Second, 10*time.Millisecond)

			if !tc.bound {
				assert.Never(t, func() bool { return len(reported()) > 0 }, 500*time.Millisecond, 10*time.Millisecond)
				return
			}
			require.Eventually(t, func() bool { return len(reported()) > 0 }, 5*time.Second, 10*time.Millisecond)
			assert.Equal(t, `PUT /bots/grn:acme/iam/bot/d1/presence {"status":"online"}`, reported()[0])
		})
	}
}
