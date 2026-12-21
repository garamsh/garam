package account_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
)

// personalHost answers the personal bots routes and keeps what it was
// asked, as garam keeps the person's bots.
type personalHost struct {
	seen []string
	off  bool
}

func (h *personalHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.seen = append(h.seen, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api"))
	w.Header().Set("Content-Type", "application/json")
	bot := map[string]any{"grn": "grn:root/iam/bot/b1", "name": "ada", "createdAt": time.Unix(0, 0).UTC()}
	if h.off {
		bot["switchedOffAt"] = time.Unix(1, 0).UTC()
	}
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/me/bots"):
		_ = json.NewEncoder(w).Encode(map[string]any{"bots": []any{bot}})
	case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/switch-off"):
		h.off = true
		bot["switchedOffAt"] = time.Unix(1, 0).UTC()
		_ = json.NewEncoder(w).Encode(bot)
	case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/switch-off"):
		h.off = false
		delete(bot, "switchedOffAt")
		_ = json.NewEncoder(w).Encode(bot)
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// personalAPI is a fake garam whose personal bots routes are host's.
func personalAPI(t *testing.T, host *personalHost) (account.RegisteredBots, *httptest.Server) {
	t.Helper()
	garam := newFake()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/me/bots") {
			host.ServeHTTP(w, r)
			return
		}
		garam.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	return account.RegisteredBots{Client: client}, srv
}

func TestPersonalBots_AreReadSwitchedAndDeletedByTheIDOfTheirGRN(t *testing.T) {
	host := &personalHost{}
	bots, srv := personalAPI(t, host)

	_, err := bots.PersonalBots(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated), "signed out: nothing is asked of garam")
	assert.Empty(t, host.seen)

	signIn(t, bots.Client, srv)
	listed, err := bots.PersonalBots(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []account.PersonalBot{{Name: "ada", GRN: "grn:root/iam/bot/b1"}}, listed)

	off, err := bots.SwitchPersonalBot(t.Context(), "grn:root/iam/bot/b1", false)
	require.NoError(t, err)
	assert.True(t, off.Off)
	on, err := bots.SwitchPersonalBot(t.Context(), "grn:root/iam/bot/b1", true)
	require.NoError(t, err)
	assert.False(t, on.Off)

	require.NoError(t, bots.DeletePersonalBot(t.Context(), "grn:root/iam/bot/b1"))
	assert.Equal(t, []string{
		"GET /v1/me/bots",
		"PUT /v1/me/bots/b1/switch-off",
		"DELETE /v1/me/bots/b1/switch-off",
		"DELETE /v1/me/bots/b1",
	}, host.seen)
}

func TestPersonalBots_RefuseAGRNThatIsNoPersonalBots(t *testing.T) {
	host := &personalHost{}
	bots, srv := personalAPI(t, host)
	signIn(t, bots.Client, srv)

	for _, grn := range []string{"grn:acme/iam/bot/b1", "grn:root/iam/bot/", "grn:root/iam/bot/b1/x", "b1"} {
		err := bots.DeletePersonalBot(t.Context(), grn)
		assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), grn)
	}
	assert.Empty(t, host.seen, "nothing reached garam")
}
