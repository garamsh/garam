package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/cowork/internal/api"
	"github.com/garamsh/garam/cowork/internal/collab"
	"github.com/garamsh/garam/cowork/internal/page"
	pagememory "github.com/garamsh/garam/cowork/internal/page/memory"
	"github.com/garamsh/garam/cowork/internal/platform"
	"github.com/garamsh/garam/lib/errorx"
)

// asked is the platform: it allows every check and sends each batch it
// is asked, in order.
type asked chan []platform.Check

func (a asked) Identify(context.Context, platform.Credential) (platform.Caller, error) {
	return platform.Caller{}, nil
}

func (a asked) Organizations(context.Context, platform.Caller) ([]platform.Organization, error) {
	return nil, nil
}

func (a asked) Allowed(ctx context.Context, _ platform.Caller, _ string, checks []platform.Check) ([]bool, error) {
	select {
	case a <- checks:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	out := make([]bool, len(checks))
	for i := range out {
		out[i] = true
	}
	return out, nil
}

// readablePages finds every page and counts each read.
type readablePages struct {
	page.Service
	reads atomic.Int64
}

func (r *readablePages) Get(_ context.Context, _ platform.Caller, _, id string) (page.Page, error) {
	r.reads.Add(1)
	return page.Page{ID: id}, nil
}

// idleRoom holds a connection open until its client leaves.
type idleRoom struct{ collab.Service }

func (idleRoom) Serve(ctx context.Context, _ collab.Room, conn collab.Conn) error {
	for {
		if _, err := conn.Read(ctx); err != nil {
			return err
		}
	}
}

// openSync opens a page's sync connection and answers what the
// platform is asked, batch by batch.
func openSync(t *testing.T) asked {
	t.Helper()
	platformAsked := make(asked, 16)
	openSyncOn(t, platformAsked)
	return platformAsked
}

// openSyncOn opens a page's sync connection against p and answers it.
func openSyncOn(t *testing.T, p platform.Platform) *websocket.Conn {
	t.Helper()
	s := api.NewServer(&readablePages{}, idleRoom{}, nil, nil, nil, p, nil, 5*time.Millisecond)
	mux := http.NewServeMux()
	mux.HandleFunc(api.SyncPath, s.SyncPage)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/orgs/acme/pages/p1/sync", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "") })
	return conn
}

// TestSyncPage_AnIDNoGRNCanNameIsNotFoundBeforeTheUpgrade dials the
// real page service with an id no GRN can name.
func TestSyncPage_AnIDNoGRNCanNameIsNotFoundBeforeTheUpgrade(t *testing.T) {
	platformAsked := make(asked, 16)
	s := api.NewServer(page.NewService(pagememory.New(), platformAsked), idleRoom{}, nil, nil, nil, platformAsked, nil, 5*time.Millisecond)
	mux := http.NewServeMux()
	mux.HandleFunc(api.SyncPath, s.SyncPage)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/orgs/acme/pages/01JAAAAAAAAAAAAAAAAAAAAAAA/sync", nil)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Empty(t, platformAsked, "no decision is asked")
}

func next(t *testing.T, a asked) []platform.Check {
	t.Helper()
	select {
	case checks := <-a:
		return checks
	case <-time.After(10 * time.Second):
		require.FailNow(t, "the platform was not asked")
		return nil
	}
}

func TestSyncPage_StatesItsWriteQuestionAsAProbe(t *testing.T) {
	checks := next(t, openSync(t))

	require.Len(t, checks, 1, "the upgrade asks one question")
	require.Equal(t, platform.ActionPageWrite, checks[0].Action, "it is the write question")
	assert.Equal(t, "p1", checks[0].ID)
	assert.True(t, checks[0].Probe, "it decides whether the connection is writable")
}

// TestSyncPage_RecheckProbesItsWriteAndReadsThroughThePageService
// shows the re-check reading the page through the page service, whose
// reader list narrows the platform's answer, and asking the platform
// one question: whether the connection is still writable.
func TestSyncPage_RecheckProbesItsWriteAndReadsThroughThePageService(t *testing.T) {
	platformAsked := make(asked, 16)
	pages := &readablePages{}
	s := api.NewServer(pages, idleRoom{}, nil, nil, nil, platformAsked, nil, 5*time.Millisecond)
	mux := http.NewServeMux()
	mux.HandleFunc(api.SyncPath, s.SyncPage)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/orgs/acme/pages/p1/sync", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "") })

	next(t, platformAsked) // the upgrade's own question
	checks := next(t, platformAsked)

	require.Len(t, checks, 1, "the re-check asks the write alone; the read is the page service's")
	require.Equal(t, platform.ActionPageWrite, checks[0].Action)
	assert.True(t, checks[0].Probe, "the write decides whether the connection is writable")
	assert.GreaterOrEqual(t, pages.reads.Load(), int64(2), "the upgrade and the re-check each read the page")
}

// signedOut is the platform for a session that ends: it refuses the
// credential once out is set, and allows every check throughout.
type signedOut struct {
	asked
	out atomic.Bool
}

func (p *signedOut) Identify(ctx context.Context, cred platform.Credential) (platform.Caller, error) {
	if p.out.Load() {
		return platform.Caller{}, errorx.New(errorx.KindUnauthenticated, "signed out")
	}
	return p.asked.Identify(ctx, cred)
}

// closeSignedOut is the close code a client reads as signed out.
const closeSignedOut = websocket.StatusCode(4401)

func TestSyncPage_RecheckClosesASessionThePlatformNoLongerAccepts(t *testing.T) {
	p := &signedOut{asked: make(asked, 16)}
	conn := openSyncOn(t, p)
	closed := make(chan websocket.StatusCode, 1)
	go func() {
		_, _, err := conn.Read(context.Background())
		closed <- websocket.CloseStatus(err)
	}()
	next(t, p.asked) // the upgrade's own question
	next(t, p.asked) // a re-check that passed
	select {
	case code := <-closed:
		require.FailNow(t, "the control: while the session stands the connection is open", "closed with %d", code)
	default:
	}

	p.out.Store(true)

	select {
	case code := <-closed:
		assert.Equal(t, closeSignedOut, code)
	case <-time.After(10 * time.Second):
		require.FailNow(t, "the connection stayed open for a session the platform refuses")
	}
}
