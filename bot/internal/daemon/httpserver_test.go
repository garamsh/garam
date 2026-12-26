package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// failing is a place whose Place panics and whose Object answers err.
type failing struct {
	daemon.Service
	err error
}

func (failing) Place() v1alpha1.Place { panic("the place broke") }

func (f failing) Object(string, string) (v1alpha1.Entry, error) { return v1alpha1.Entry{}, f.err }

// peerContext is a request context whose connection's peer is this process, read from the kernel
// as T-4 reads one.
func peerContext(t *testing.T) context.Context {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	require.NoError(t, err)
	var conns []net.Conn
	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), fmt.Sprintf("peer-%d", i))
		conn, err := net.FileConn(file)
		require.NoError(t, err)
		require.NoError(t, file.Close())
		conns = append(conns, conn)
	}
	t.Cleanup(func() {
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return v1alpha1.ConnContext(context.Background(), conns[0])
}

type answered struct {
	status int
	header http.Header
	body   v1alpha1.Error
	raw    string
}

func serve(t *testing.T, h http.Handler, method, path string, body []byte) answered {
	t.Helper()
	r := httptest.NewRequestWithContext(peerContext(t), method, path, bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	a := answered{status: w.Code, header: w.Header(), raw: w.Body.String()}
	_ = json.Unmarshal(w.Body.Bytes(), &a.body)
	return a
}

func TestAPanicIsAnswered500(t *testing.T) {
	f := newFixture(t)
	h := daemon.NewHandler(failing{Service: f.start(t)}, ownUID, nil, f.opts.Logger)
	a := serve(t, h, http.MethodGet, v1alpha1.Prefix+"/place", nil)
	assert.Equal(t, http.StatusInternalServerError, a.status, a.raw)
	assert.Equal(t, v1alpha1.ErrTemporarilyUnavailable, a.body.Error, "T-8 gives the server one code")
	assert.Contains(t, f.logs.String(), `"panic":"the place broke"`, "the panic is logged")
	// Control: the same place's own Place is answered.
	h = daemon.NewHandler(f.start(t), ownUID, nil, f.opts.Logger)
	assert.Equal(t, http.StatusOK, serve(t, h, http.MethodGet, v1alpha1.Prefix+"/place", nil).status)
}

func TestAFailureIsAnsweredByItsSentinel(t *testing.T) {
	f := newFixture(t)
	answer := func(err error) answered {
		h := daemon.NewHandler(failing{Service: f.start(t), err: err}, ownUID, nil, f.opts.Logger)
		return serve(t, h, http.MethodGet, v1alpha1.Prefix+"/objects/Bot/mira", nil)
	}

	notKept := answer(fmt.Errorf("%w: the disk is full", daemon.ErrNotKept))
	assert.Equal(t, http.StatusServiceUnavailable, notKept.status, notKept.raw)
	assert.Equal(t, v1alpha1.ErrTemporarilyUnavailable, notKept.body.Error)
	assert.Equal(t, "1", notKept.header.Get("Retry-After"), "a 503 carries a Retry-After (T-9)")
	assert.NotContains(t, notKept.raw, "the disk is full", "a failure of the daemon's own is logged, not answered")

	unknown := answer(errors.New("an error no sentinel wraps"))
	assert.Equal(t, http.StatusInternalServerError, unknown.status, unknown.raw)
	assert.Equal(t, v1alpha1.ErrTemporarilyUnavailable, unknown.body.Error)
	assert.Contains(t, f.logs.String(), "an error no sentinel wraps", "the translator logs what it does not answer")

	// Control: a refusal is answered with its own status, code and message.
	missing := answer(fmt.Errorf("%w: no Bot mira", daemon.ErrNotFound))
	assert.Equal(t, http.StatusNotFound, missing.status)
	assert.Equal(t, v1alpha1.ErrNotFound, missing.body.Error)
	assert.Contains(t, missing.body.Message, "no Bot mira")
	assert.Empty(t, missing.header.Get("Retry-After"))
}

func TestARequestIsLoggedWithoutItsBody(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	h := daemon.NewHandler(svc, ownUID, nil, f.opts.Logger)
	const role = "a-role-no-log-may-hold"
	a := serve(t, h, http.MethodPut, v1alpha1.Prefix+"/objects/Bot/mira", bot("mira", "", role))
	require.Equal(t, http.StatusCreated, a.status, a.raw)
	require.Contains(t, string(getBot(t, svc, "mira").Object), role, "the body reached the place")

	var line struct {
		Msg     string `json:"msg"`
		TraceID string `json:"trace_id"`
		Method  string `json:"method"`
		Route   string `json:"route"`
		Status  int    `json:"status"`
	}
	require.NoError(t, json.Unmarshal(bytes.TrimSpace([]byte(f.logs.String())), &line), f.logs.String())
	assert.Equal(t, http.MethodPut, line.Method, "DMN-6")
	assert.Equal(t, v1alpha1.Prefix+"/objects/{kind}/{name}", line.Route, "the route, not the path, is logged (DMN-6)")
	assert.Equal(t, http.StatusCreated, line.Status, "DMN-6")
	assert.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, line.TraceID)
	assert.NotContains(t, f.logs.String(), role, "no body is logged (DMN-6)")
}

// ownUID admits the test's own account.
func ownUID() []int { return []int{os.Geteuid()} }

// slowGive is a place whose GiveMessage waits for release.
type slowGive struct {
	daemon.Service
	entered chan struct{}
	release chan struct{}
}

func (s slowGive) GiveMessage(string, string, string, map[string]string, []v1alpha1.MessageFile, bool) (v1alpha1.Message, error) {
	s.entered <- struct{}{}
	<-s.release
	return v1alpha1.Message{}, nil
}

func TestHandler_ReadsFewLargeMessageBodiesAtOnceAndAsksTheRestToRepeat(t *testing.T) {
	f := newFixture(t)
	svc := slowGive{Service: f.start(t), entered: make(chan struct{}, 4), release: make(chan struct{})}
	h := daemon.NewHandler(svc, ownUID, nil, f.opts.Logger)
	put := func(id string) answered {
		return serve(t, h, http.MethodPut, v1alpha1.Prefix+"/objects/Bot/mira/messages/"+id, []byte(`{"content":"look"}`))
	}
	done := make(chan answered, 2)
	for _, id := range []string{"m1", "m2"} {
		go func() { done <- put(id) }()
	}
	<-svc.entered
	<-svc.entered

	third := put("m3")

	assert.Equal(t, http.StatusServiceUnavailable, third.status)
	assert.Equal(t, v1alpha1.ErrTemporarilyUnavailable, third.body.Error)
	assert.Equal(t, "1", third.header.Get("Retry-After"))
	close(svc.release)
	assert.Equal(t, http.StatusCreated, (<-done).status)
	assert.Equal(t, http.StatusCreated, (<-done).status)
	assert.Equal(t, http.StatusCreated, put("m4").status, "control: a slot freed is taken again")
}

func TestHandler_AnswersTooLargeNamingTheLimitTheRequestHas(t *testing.T) {
	f := newFixture(t)
	h := daemon.NewHandler(f.start(t), ownUID, nil, f.opts.Logger)

	other := serve(t, h, http.MethodPut, v1alpha1.Prefix+"/objects/Bot/mira", bytes.Repeat([]byte("x"), v1alpha1.MaxBody+1))
	message := serve(t, h, http.MethodPut, v1alpha1.Prefix+"/objects/Bot/mira/messages/m1", bytes.Repeat([]byte("x"), v1alpha1.MaxMessageBody+1))

	assert.Equal(t, http.StatusRequestEntityTooLarge, other.status)
	assert.Contains(t, other.raw, fmt.Sprint(v1alpha1.MaxBody, " bytes"))
	assert.Equal(t, http.StatusRequestEntityTooLarge, message.status)
	assert.Contains(t, message.raw, fmt.Sprint(v1alpha1.MaxMessageBody, " bytes"))
}

func TestAPeerOfAnotherUIDIsRefused(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	// A person's own daemon admits its own uid alone (ADR 0100): a peer of any other uid is refused
	// before any route is read, and the connection is closed.
	refused := serve(t, daemon.NewHandler(svc, func() []int { return []int{os.Geteuid() + 1} }, nil, f.opts.Logger), http.MethodGet, v1alpha1.Prefix+"/place", nil)
	assert.Equal(t, http.StatusForbidden, refused.status)
	assert.Equal(t, v1alpha1.ErrForbiddenPeer, refused.body.Error)
	assert.Equal(t, "close", refused.header.Get("Connection"))

	// The control: the daemon's own uid is answered.
	assert.Equal(t, http.StatusOK, serve(t, daemon.NewHandler(svc, ownUID, nil, f.opts.Logger), http.MethodGet, v1alpha1.Prefix+"/place", nil).status)
}

// movedMessage answers one message, whose Bot moved to an account named by an email.
type movedMessage struct{ daemon.Service }

func (movedMessage) Message(string, string) (v1alpha1.Message, error) {
	return v1alpha1.Message{ID: "m1", State: v1alpha1.MessageDone, MovedTo: "fake@example.invalid"}, nil
}

func TestMessage_AnswersTheAccountItMovedToToThePlacesOwnerAlone_MSG13(t *testing.T) {
	f := newFixture(t)
	own := os.Geteuid()
	for name, tt := range map[string]struct {
		owners []int
		want   string
	}{
		"the owner":          {[]int{own}, "fake@example.invalid"},
		"another uid":        {[]int{own + 1}, ""},
		"no owner is stated": {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := daemon.NewHandler(movedMessage{}, ownUID, tt.owners, f.opts.Logger)
			a := serve(t, h, http.MethodGet, v1alpha1.Prefix+"/objects/Bot/ada/messages/m1", nil)
			require.Equal(t, http.StatusOK, a.status, a.raw)
			var m v1alpha1.Message
			require.NoError(t, json.Unmarshal([]byte(a.raw), &m))
			assert.Equal(t, "m1", m.ID)
			assert.Equal(t, tt.want, m.MovedTo)
		})
	}
}

func TestStepsAndStop_AreRefusedToAPeerThatIsNotThePlacesOwner(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	message := v1alpha1.Prefix + "/objects/Bot/reviewer/messages/m-1"
	guest := daemon.NewHandler(svc, ownUID, nil, f.opts.Logger)

	for method, path := range map[string]string{http.MethodGet: message + "/steps?wait=0", http.MethodPost: message + "/stop"} {
		a := serve(t, guest, method, path, nil)

		assert.Equal(t, http.StatusForbidden, a.status, "%s: %s", path, a.raw)
		assert.Equal(t, v1alpha1.ErrStepsForbidden, a.body.Error)
	}
	assert.Equal(t, v1alpha1.MessageWaiting, messageNow(t, svc).State)
	owner := daemon.NewHandler(svc, ownUID, []int{os.Geteuid()}, f.opts.Logger)
	a := serve(t, owner, http.MethodGet, message+"/steps?wait=0", nil)
	assert.Equal(t, http.StatusOK, a.status, "control: %s", a.raw)
}
