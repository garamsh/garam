package account_test

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/session"
)

// newSession is a session kept as the app keeps one, in a vault. The
// credentials file session.New names is refused on Windows, whose files
// keep no mode that closes them to others, and the app reads none.
func newSession(t *testing.T, endpoint string, h *http.Client) *session.Session {
	t.Helper()
	s := session.New(account.App, endpoint, filepath.Join(t.TempDir(), "credentials"), h)
	s.Store.Vault = session.NewMemoryVault()
	return s
}
