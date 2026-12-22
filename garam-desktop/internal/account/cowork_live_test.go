package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// liveAPI is the platform's live routes of page "p" of acme: its state
// at revision 4, an update kept at revision 5 (one the platform cannot
// read, "bad", and one that leaves a body too long, "big", are refused
// 400), what a state vector lacks, and a stream of two
// updates, a comment line between them.
type liveAPI struct {
	signIn shopAPI
	pushed []string
}

func (l *liveAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	base := "/v1/orgs/acme/cowork/nodes/p/live"
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path):
		l.signIn.ServeHTTP(w, r)
	case r.Method == http.MethodGet && path == base:
		_ = json.NewEncoder(w).Encode(map[string]any{"update": "AQID", "revision": 4})
	case r.Method == http.MethodPost && path == base+"/updates":
		body, _ := io.ReadAll(r.Body)
		l.pushed = append(l.pushed, string(body))
		if strings.Contains(string(body), "YmFk") {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "invalid_argument", "detail": "the update does not apply to this node's content: join again from its state"})
			return
		}
		if strings.Contains(string(body), "Ymln") {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "invalid_argument", "detail": "a document's content is too long"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"revision": 5, "node": node("p", "Notes", "", "Notes", "page")})
	case r.Method == http.MethodPost && path == base+"/since":
		_ = json.NewEncoder(w).Encode(map[string]any{"update": "BAUG", "revision": 7})
	case r.Method == http.MethodGet && path == base+"/stream":
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, ": keep-alive\n\nid: 5\nevent: update\ndata: {\"update\":\"AQ==\",\"revision\":5}\n\n: keep-alive\n\nid: 6\nevent: update\ndata: {\"update\":\"Ag==\",\"revision\":6}\n\n")
	default:
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "refused", "detail": "refused here"})
	}
}

func (l *liveAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(l)
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	signIn(t, client, srv)
	return client
}

func TestJoinOrgCoworkLive_ReadsTheStateAndItsRevision(t *testing.T) {
	c := (&liveAPI{}).client(t)

	sync, err := c.JoinOrgCoworkLive(t.Context(), "acme", "p")

	require.NoError(t, err)
	assert.Equal(t, document.LiveSync{Update: []byte{1, 2, 3}, Revision: 4}, sync)
}

func TestPushOrgCoworkLive_AnswersTheRevisionAndCodesARefusedUpdate(t *testing.T) {
	api := &liveAPI{}
	c := api.client(t)

	revision, err := c.PushOrgCoworkLive(t.Context(), "acme", "p", []byte{1})
	require.NoError(t, err)
	assert.EqualValues(t, 5, revision)
	assert.JSONEq(t, `{"update":"AQ=="}`, api.pushed[0])

	_, err = c.PushOrgCoworkLive(t.Context(), "acme", "p", []byte("bad"))
	code, _, ok := errorx.CodeOf(err)
	assert.True(t, ok)
	assert.Equal(t, account.CodeLiveUpdate, code)

	_, err = c.PushOrgCoworkLive(t.Context(), "acme", "p", []byte("big"))
	require.Error(t, err)
	_, _, ok = errorx.CodeOf(err)
	assert.False(t, ok, "joining again answers no body the node may not keep")
}

func TestCatchUpOrgCoworkLive_AnswersWhatTheVectorLacks(t *testing.T) {
	c := (&liveAPI{}).client(t)

	sync, err := c.CatchUpOrgCoworkLive(t.Context(), "acme", "p", []byte{9})

	require.NoError(t, err)
	assert.Equal(t, document.LiveSync{Update: []byte{4, 5, 6}, Revision: 7}, sync)
}

func TestFollowOrgCoworkLive_HandsOnEachUpdateAndEndsWithTheStream(t *testing.T) {
	c := (&liveAPI{}).client(t)
	var got []document.LiveSync
	opened := false

	err := c.FollowOrgCoworkLive(t.Context(), "acme", "p", func() { opened = true }, func(u document.LiveSync) {
		assert.True(t, opened, "the stream is open before an update")
		got = append(got, u)
	})

	require.NoError(t, err)
	assert.Equal(t, []document.LiveSync{{Update: []byte{1}, Revision: 5}, {Update: []byte{2}, Revision: 6}}, got)
}

func TestFollowOrgCoworkLive_ReadsARefusalBeforeItOpens(t *testing.T) {
	c := (&liveAPI{}).client(t)

	err := c.FollowOrgCoworkLive(t.Context(), "acme", "other", func() { t.Fatal("opened") }, func(document.LiveSync) {})

	assert.Equal(t, errorx.KindPermissionDenied, errorx.KindOf(err))
}
