package account_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// remoteAPI answers the routes of a person's devices: answers by method
// and path, each with its status, and records what was sent.
type remoteAPI struct {
	signIn  shopAPI
	mu      sync.Mutex
	answers map[string]remoteAnswer
	sent    map[string]string
}

type remoteAnswer struct {
	status int
	body   string
}

func (a *remoteAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	if strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path) {
		w.Header().Set("Content-Type", "application/json")
		a.signIn.ServeHTTP(w, r)
		return
	}
	route := r.Method + " " + path
	if token := r.URL.Query().Get("pageToken"); token != "" {
		route += " " + token
	}
	body, _ := io.ReadAll(r.Body)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sent[route] = string(body)
	if after := r.URL.Query().Get("after"); after != "" {
		a.sent[route] = "after " + after
	}
	answer, ok := a.answers[route]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if !strings.HasPrefix(answer.body, "{") {
		w.Header().Set("Content-Type", "text/plain")
	}
	if strings.HasSuffix(path, "/stream") {
		w.Header().Set("Content-Type", "text/event-stream")
	}
	w.WriteHeader(answer.status)
	_, _ = io.WriteString(w, answer.body)
}

func newRemote(t *testing.T, answers map[string]remoteAnswer) (account.Remote, *remoteAPI) {
	t.Helper()
	api := &remoteAPI{answers: answers, sent: map[string]string{}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	client := account.New(newSession(t, srv.URL, srv.Client()))
	signIn(t, client, srv)
	return account.Remote{Client: client}, api
}

func hashOf(b byte) format.Hash { return format.Hash{b, 1} }

func signedText(document string) (format.Signed, string) {
	s := format.Signed{Document: []byte(document), Signature: make([]byte, 64)}
	text, _ := json.Marshal(s)
	return s, string(text)
}

func placeText(p remote.Place) string {
	text, _ := json.Marshal(map[string]any{"id": p.ID, "hash": p.Hash, "sequence": p.Sequence})
	return string(text)
}

func TestRemote_CarriesTheListAndTheKeys(t *testing.T) {
	list, device := hashOf(1), hashOf(2)
	at := remote.Place{ID: list, Hash: hashOf(3), Sequence: 2}
	one, oneText := signedText(`{"one":1}`)
	two, twoText := signedText(`{"two":2}`)
	entries := "/v1/me/remote/lists/" + list.String() + "/entries"
	own := "/v1/me/remote/devices/" + device.String()
	r, api := newRemote(t, map[string]remoteAnswer{
		"GET /v1/me/remote":            {200, `{"account":"grn:a","session":"s-1","now":"2027-01-15T08:00:00Z","list":` + placeText(at) + `}`},
		"POST /v1/me/remote/lists":     {201, placeText(at)},
		"GET " + entries:               {200, `{"entries":[` + oneText + `],"nextPageToken":"more"}`},
		"GET " + entries + " more":     {200, `{"entries":[` + twoText + `]}`},
		"POST " + entries:              {201, placeText(at)},
		"GET /v1/me/remote/devices":    {200, `{"devices":[{"device":"` + device.String() + `","connected":true,"keyDocument":` + oneText + `,"leaving":` + twoText + `}]}`},
		"PUT " + own + "/key-document": {204, ""},
		"PUT " + own + "/session":      {204, ""},
	})
	ctx := t.Context()

	standing, err := r.Standing(ctx)
	require.NoError(t, err)
	assert.Equal(t, "grn:a", standing.Account)
	assert.Equal(t, "s-1", standing.Session)
	assert.Equal(t, &at, standing.List)

	last := hashOf(9)
	require.NoError(t, r.Begin(ctx, one, &last))
	assert.JSONEq(t, `{"entry":`+oneText+`,"replaces":"`+last.String()+`"}`, api.sent["POST /v1/me/remote/lists"])
	got, err := r.Entries(ctx, list, 7)
	require.NoError(t, err)
	assert.Equal(t, []format.Signed{one, two}, got)
	assert.Equal(t, "after 7", api.sent["GET "+entries])
	require.NoError(t, r.Append(ctx, list, two))
	assert.JSONEq(t, twoText, api.sent["POST "+entries])
	known, err := r.Known(ctx)
	require.NoError(t, err)
	assert.Equal(t, []remote.Known{{Device: device, Document: one, Connected: true}}, known)
	require.NoError(t, r.Publish(ctx, device, one))
	assert.JSONEq(t, oneText, api.sent["PUT "+own+"/key-document"])
	require.NoError(t, r.Claim(ctx, device, two))
	assert.JSONEq(t, twoText, api.sent["PUT "+own+"/session"])
}

func TestRemote_CarriesAnApproval(t *testing.T) {
	id := format.NewRandomID()
	text, err := id.MarshalText()
	require.NoError(t, err)
	offer, offerText := signedText(`{"offer":1}`)
	hash := hashOf(4)
	open := `{"approval":"` + string(text) + `","way":"numbers","adds":"pc","endsAt":"2027-01-15T08:00:00Z","commitment":"` + hash.String() + `","listedOffer":` + offerText + `}`
	one := "/v1/me/remote/approvals/" + string(text)
	r, api := newRemote(t, map[string]remoteAnswer{
		"POST /v1/me/remote/approvals":     {201, open},
		"GET /v1/me/remote/approvals":      {200, open},
		"PUT " + one + "/parts/commitment": {200, open},
		"PUT " + one + "/parts/new-offer":  {200, open},
		"DELETE " + one:                    {204, ""},
	})
	ctx := t.Context()

	require.NoError(t, r.BeginApproval(ctx, id, format.KindPhone, format.WayNumbers, ""))
	assert.JSONEq(t, `{"approval":"`+string(text)+`","way":"numbers","adds":"phone"}`, api.sent["POST /v1/me/remote/approvals"])
	got, err := r.OpenApproval(ctx)
	require.NoError(t, err)
	assert.Equal(t, remote.Carried{ID: id, Way: format.WayNumbers, Adds: format.KindPC, Commitment: &hash, ListedOffer: &offer}, got)
	require.NoError(t, r.GiveHash(ctx, id, remote.PartCommitment, hash))
	assert.JSONEq(t, `{"value":"`+hash.String()+`"}`, api.sent["PUT "+one+"/parts/commitment"])
	require.NoError(t, r.GiveOffer(ctx, id, remote.PartNewOffer, offer))
	assert.JSONEq(t, `{"document":`+offerText+`}`, api.sent["PUT "+one+"/parts/new-offer"])
	require.NoError(t, r.EndApproval(ctx, id))
	assert.Contains(t, api.sent, "DELETE "+one)
}

func TestRemote_NamesWhatADeviceActsBy(t *testing.T) {
	problem := func(status int, reason string) remoteAnswer {
		return remoteAnswer{status, `{"kind":"refused","detail":"no","reason":"` + reason + `"}`}
	}
	for _, c := range []struct {
		answer remoteAnswer
		want   error
	}{
		{problem(409, "remote.list_moved"), remote.ErrListMoved},
		{problem(404, "remote.other_list"), remote.ErrOtherList},
		{problem(404, "remote.no_approval"), remote.ErrNoApproval},
		{problem(409, "remote.sequence"), remote.ErrSequence},
		{problem(403, "sign_in_again"), remote.ErrSignInAgain},
		{remoteAnswer{404, "not found"}, remote.ErrUnserved},
		{remoteAnswer{404, `{"kind":"not_found","detail":"no"}`}, remote.ErrUnserved},
	} {
		r, _ := newRemote(t, map[string]remoteAnswer{"GET /v1/me/remote": c.answer})
		_, err := r.Standing(t.Context())
		assert.ErrorIs(t, err, c.want)
	}
	r, _ := newRemote(t, map[string]remoteAnswer{"GET /v1/me/remote": problem(403, "remote.other_device")})
	_, err := r.Standing(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied))

	// An answer that is not in its form is none.
	r, _ = newRemote(t, map[string]remoteAnswer{"GET /v1/me/remote": {200, `{}`}})
	_, err = r.Standing(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindUnavailable), "an answer that names nobody is read as none: %v", err)

	r, _ = newRemote(t, map[string]remoteAnswer{"GET /v1/me/remote": {200, `{"account":"a","session":"s","now":"2027-01-15T08:00:00Z","list":{"id":"x","hash":"y","sequence":1}}`}})
	_, err = r.Standing(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindUnavailable))
}

func TestRemote_FollowsTheStream(t *testing.T) {
	device := hashOf(2)
	at := remote.Place{ID: hashOf(1), Hash: hashOf(3), Sequence: 2}
	_, leavingText := signedText(`{"leaving":1}`)
	now, leaver := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC), hashOf(5)
	stream := "GET /v1/me/remote/devices/" + device.String() + "/stream"
	r, _ := newRemote(t, map[string]remoteAnswer{stream: {200, "event: list\ndata: " + placeText(at) + "\n\n: still here\n\n" +
		"event: later\ndata: a kind of event this app does not know\n\n" +
		"event: ready\ndata: {\"now\":\"2027-01-15T08:00:00Z\",\"kept\":[{\"from\":\"" + leaver.String() + "\",\"number\":4}]}\n\n" +
		"event: keys\ndata: {\"device\":\"" + device.String() + "\"}\n\nevent: leaving\ndata: " + leavingText + "\n\n"}})
	var got []remote.Event
	require.NoError(t, r.Follow(t.Context(), device, func(e remote.Event) error {
		got = append(got, e)
		return nil
	}))
	assert.Equal(t, []remote.Event{{Moved: &at}, {Ready: &remote.Ready{Now: now, Kept: map[format.Hash]int64{leaver: 4}}}, {Keys: true}}, got, "a browser that signs out is no event here")

	stop := errorx.New(errorx.KindAborted, "stop")
	assert.ErrorIs(t, r.Follow(t.Context(), device, func(remote.Event) error { return stop }), stop)

	for name, body := range map[string]string{
		"not a place":        "event: list\ndata: {\"id\":\"x\"}\n\n",
		"a line without end": "event: list\ndata: " + strings.Repeat("a", 2<<20),
		"data without end":   "event: list\n" + strings.Repeat("data: "+strings.Repeat("a", 1000)+"\n", 2000),
	} {
		r, _ := newRemote(t, map[string]remoteAnswer{stream: {200, body}})
		assert.True(t, errorx.IsKind(r.Follow(t.Context(), device, func(remote.Event) error { return nil }), errorx.KindUnavailable), name)
	}
	r, _ = newRemote(t, map[string]remoteAnswer{stream: {403, `{"kind":"permission_denied","detail":"no","reason":"remote.other_device"}`}})
	assert.True(t, errorx.IsKind(r.Follow(t.Context(), device, nil), errorx.KindPermissionDenied))
}

// The browser is asked for a sign-in of now, and a page that cannot be
// opened is no sign-in.
func TestRemote_SignsInAgain(t *testing.T) {
	srv := httptest.NewServer(newFake())
	t.Cleanup(srv.Close)
	c := account.New(newSession(t, srv.URL, srv.Client()))
	var opened []string
	r := account.Remote{Client: c, Finish: c.FinishSignInAs, Open: func(page string) error {
		opened = append(opened, page)
		_, err := issuertest.Approve(srv.Client(), page)
		return err
	}}
	require.NoError(t, r.SignInAgain(t.Context(), issuertest.Subject))
	require.Len(t, opened, 1)
	page, err := url.Parse(opened[0])
	require.NoError(t, err)
	assert.Equal(t, []string{"login"}, page.Query()["prompt"])
	assert.True(t, c.SignedIn(t.Context()))
	assert.ErrorIs(t, r.SignInAgain(t.Context(), "grn:user/eve"), remote.ErrOtherAccount)
	assert.True(t, c.SignedIn(t.Context()), "whoever was signed in still is")
	shown, err := c.StartSignIn(t.Context())
	require.NoError(t, err)
	assert.NotContains(t, shown.URL, "prompt")

	r.Open = func(string) error { return errors.New("no browser") }
	assert.True(t, errorx.IsKind(r.SignInAgain(t.Context(), issuertest.Subject), errorx.KindUnavailable))
}

func TestRemote_CarriesEnvelopes(t *testing.T) {
	me, from := hashOf(2), hashOf(5)
	envelope := format.Envelope{Head: []byte(`{"class":"kept"}`), Signature: make([]byte, 64), Ciphertext: []byte("sealed")}
	raw, err := json.Marshal(envelope)
	require.NoError(t, err)
	head := envelope
	head.Ciphertext = nil
	rawHead, err := json.Marshal(map[string]any{"head": envelope.Head, "signature": envelope.Signature})
	require.NoError(t, err)
	own := "/v1/me/remote/devices/" + me.String()
	r, api := newRemote(t, map[string]remoteAnswer{
		"POST /v1/me/remote/envelopes": {201, "{}"},
		"POST " + own + "/taken":       {204, ""},
		"GET " + own + "/stream": {200, "event: envelope\ndata: " + string(raw) + "\n\n" +
			"event: ended\ndata: " + string(rawHead) + "\n\n"},
	})

	require.NoError(t, r.Send(t.Context(), envelope, false))
	assert.JSONEq(t, `{"envelope":`+string(raw)+`}`, api.sent["POST /v1/me/remote/envelopes"])
	require.NoError(t, r.Send(t.Context(), envelope, true))
	assert.JSONEq(t, `{"envelope":`+string(raw)+`,"wake":true}`, api.sent["POST /v1/me/remote/envelopes"])
	require.NoError(t, r.Taken(t.Context(), me, []remote.Name{{From: from, Class: format.ClassKept, Number: 7, CiphertextHash: hashOf(6)}}))
	assert.JSONEq(t, `{"envelopes":[{"from":"`+from.String()+`","class":"kept","number":7,"ciphertextHash":"`+hashOf(6).String()+`"}]}`,
		api.sent["POST "+own+"/taken"])
	var got []remote.Event
	require.NoError(t, r.Follow(t.Context(), me, func(e remote.Event) error { got = append(got, e); return nil }))
	require.Len(t, got, 2)
	assert.Equal(t, envelope, *got[0].Envelope)
	assert.Equal(t, head.Head, got[1].Ended.Head)
	assert.Empty(t, got[1].Ended.Ciphertext)

	r, _ = newRemote(t, map[string]remoteAnswer{"POST /v1/me/remote/envelopes": {429, `{"kind":"resource_exhausted","detail":"no","reason":"remote.box_full"}`}})
	assert.ErrorIs(t, r.Send(t.Context(), envelope, false), remote.ErrBoxFull)
	for _, data := range []string{"event: envelope\ndata: {\"head\":\"=\"}\n\n", "event: ready\ndata: {\"kept\":[{\"from\":\"x\"}]}\n\n", "event: ended\ndata: x\n\n"} {
		r, _ := newRemote(t, map[string]remoteAnswer{"GET " + own + "/stream": {200, data}})
		assert.True(t, errorx.IsKind(r.Follow(t.Context(), me, func(remote.Event) error { return nil }), errorx.KindUnavailable), data)
	}
}

func TestRemote_ReadsNoEndlessAnswer(t *testing.T) {
	list := hashOf(1)
	_, entry := signedText(`{"one":1}`)
	entries := "GET /v1/me/remote/lists/" + list.String() + "/entries"
	page := remoteAnswer{200, `{"entries":[` + entry + `],"nextPageToken":"more"}`}
	devices := remoteAnswer{200, `{"devices":[],"nextPageToken":"more"}`}
	r, _ := newRemote(t, map[string]remoteAnswer{
		entries: page, entries + " more": page,
		"GET /v1/me/remote/devices": devices, "GET /v1/me/remote/devices more": devices,
	})
	_, err := r.Entries(t.Context(), list, 0)
	assert.True(t, errorx.IsKind(err, errorx.KindResourceExhausted), "%v", err)
	_, err = r.Known(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindResourceExhausted), "%v", err)

	// 100 entries of the longest document fit in one answer, and little
	// more does.
	_, longest := signedText(`"` + strings.Repeat("a", 16382) + `"`)
	full := func(entries int) string {
		return `{"entries":[` + strings.TrimSuffix(strings.Repeat(longest+",", entries), ",") + `]}`
	}
	r, _ = newRemote(t, map[string]remoteAnswer{entries: {200, full(200)}})
	got, err := r.Entries(t.Context(), list, 0)
	require.NoError(t, err)
	assert.Len(t, got, 200)
	r, _ = newRemote(t, map[string]remoteAnswer{entries: {200, full(300)}})
	_, err = r.Entries(t.Context(), list, 0)
	assert.True(t, errorx.IsKind(err, errorx.KindUnavailable), "%v", err)
}

// A stream that stays open and says nothing has ended.
func TestRemote_LeavesASilentStream(t *testing.T) {
	for lines, events := range map[int]int{0: 0, 5: 2} {
		said := make(chan struct{})
		api := &remoteAPI{answers: map[string]remoteAnswer{}, sent: map[string]string{}}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/stream") {
				api.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_ = http.NewResponseController(w).Flush()
			for range lines {
				_, _ = io.WriteString(w, ": here\n")
				_ = http.NewResponseController(w).Flush()
				time.Sleep(50 * time.Millisecond)
			}
			for range events {
				_, _ = io.WriteString(w, "event: keys\ndata: {}\n\n")
				_ = http.NewResponseController(w).Flush()
				time.Sleep(400 * time.Millisecond)
			}
			close(said)
			<-r.Context().Done()
		}))
		t.Cleanup(srv.Close)
		client := account.New(newSession(t, srv.URL, srv.Client()))
		signIn(t, client, srv)

		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		r := account.Quiet(account.Remote{Client: client}, 200*time.Millisecond)
		got := 0
		assert.Error(t, r.Follow(ctx, hashOf(2), func(remote.Event) error {
			got++
			time.Sleep(500 * time.Millisecond)
			return nil
		}))
		assert.NoError(t, ctx.Err(), "it ended by itself")
		assert.Equal(t, events, got, "what an event has the PC do is no silence")
		select {
		case <-said:
		default:
			t.Error("garam's comment lines are no silence")
		}
	}
}

// The stream for requests gives requests alone, and the PC sends nothing
// on it or with its answer but what it did (ADR-0514).
func TestRemote_FollowsRequestsAndSendsOnlyTheAnswer(t *testing.T) {
	stream, answer := "GET /v1/me/remote/requests/stream", "POST /v1/me/remote/asks/AAAAAAAAAAAAAAAAAAAAAA/answer"
	r, api := newRemote(t, map[string]remoteAnswer{
		stream: {200, "event: keys\ndata: {}\n\n" +
			"event: ask\ndata: {\"ask\":\"BBBBBBBBBBBBBBBBBBBBBB\",\"way\":\"later\",\"session\":\"s\"}\n\n" +
			"event: ask\ndata: {\"ask\":\"AAAAAAAAAAAAAAAAAAAAAA\",\"way\":\"qr\",\"session\":\"s\",\"name\":\"phone\"}\n\n"},
		answer: {204, ""},
	})

	var got []remote.Asked
	require.NoError(t, r.FollowAsks(t.Context(), func(a remote.Asked) error {
		got = append(got, a)
		return nil
	}))
	require.NoError(t, r.Answer(t.Context(), "AAAAAAAAAAAAAAAAAAAAAA", remote.AnswerOpened))

	assert.Equal(t, []remote.Asked{{ID: "AAAAAAAAAAAAAAAAAAAAAA", Session: "s", Name: "phone"}}, got)
	assert.Empty(t, api.sent[stream])
	assert.JSONEq(t, `{"answer":"opened"}`, api.sent[answer])
	assert.Len(t, api.sent, 2)
}

func TestRemote_BeginsAnApprovalForTheSessionThatAsked(t *testing.T) {
	r, api := newRemote(t, map[string]remoteAnswer{"POST /v1/me/remote/approvals": {201, `{}`}})
	id := format.NewRandomID()

	require.NoError(t, r.BeginApproval(t.Context(), id, format.KindPhone, format.WayQR, "session of the phone"))

	assert.Contains(t, api.sent["POST /v1/me/remote/approvals"], `"for":"session of the phone"`)
}
