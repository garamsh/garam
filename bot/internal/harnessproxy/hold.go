package harnessproxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// holdLimit is how long a tool's request waits for its server: longer than a daemon takes that finishes
	// the calls in hand, lets its engines renew their logins and starts again.
	holdLimit = 5 * time.Minute
	// holdPoll is how often a request that waits is tried.
	holdPoll = 200 * time.Millisecond
)

// SocketCallLimit is longer than any call of a tool at a socket takes: it waits for its server up to holdLimit,
// there for the task in hand as long again, and ends by the daemon's own deadline of two minutes. An engine is
// told it where it would end a call by itself sooner.
const SocketCallLimit = 15 * time.Minute

// holder sends a tool's requests to the server at its socket, and has one wait whose server is away for a
// moment: a daemon that restarts listens at the same socket again, and a new token is written then. A request
// is tried again only where the server took none of it, so that no call is made twice: its body is offered and
// not sent (Expect: 100-continue), and the server asks for it once it admitted the token. A tool with no
// socket is one the Bot has no more, and is not waited for.
//
// A request waits for the run it came in alone: once that run ends it is answered that it was not made, so
// that it is never sent with a later run's token. A request that comes while no run is on is tried once.
type holder struct {
	tokenFile   string
	base        http.RoundTripper
	log         *slog.Logger
	limit, poll time.Duration

	// run is done once the run that is on has ended, and until the next begins.
	mu  sync.Mutex
	run context.Context
	end context.CancelFunc
}

func newHolder(path, tokenFile string, log *slog.Logger) *holder {
	base := transport.Clone()
	base.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "unix", path)
	}
	// The body is sent where the server asks for it alone (offered), however long that takes it.
	base.ExpectContinueTimeout = SocketCallLimit
	// A server that ends closes a connection it waits on, whatever is on its way there.
	base.DisableKeepAlives = true

	h := &holder{tokenFile: tokenFile, base: base, log: log, limit: holdLimit, poll: holdPoll}
	// What comes before the first run waits, and is that run's.
	h.run, h.end = context.WithCancel(context.Background())

	return h
}

// begin has requests wait again, for the run that begins, and answers what ends it.
func (h *holder) begin() context.CancelFunc {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.run.Err() != nil {
		h.run, h.end = context.WithCancel(context.Background())
	}

	return h.end
}

func (h *holder) current() context.Context {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.run
}

// errRunEnded answers a request that waited when its run ended.
var errRunEnded = errors.New("the run of the call ended, and the call was not made")

// errNotAsked ends a try whose server let the wait for its word pass.
var errNotAsked = errors.New("the server did not ask for the request's body")

// offered is a request's body in one try, which is read once the server asked for it: asked is set then. The
// caller's request closes it, not a try that failed.
type offered struct {
	io.Reader
	asked *atomic.Bool
}

func (o offered) Read(p []byte) (int, error) {
	if !o.asked.Load() {
		return 0, errNotAsked
	}
	return o.Reader.Read(p)
}

func (offered) Close() error { return nil }

// unseen is a context whose values the transport does not see: the reverse proxy would hand the server's 100
// Continue on to a harness that asked for none.
type unseen struct{ context.Context }

func (unseen) Value(any) any { return nil }

// try sends r once, with the token as it is now, and reports whether the server took any of it. Where run is
// not nil it is not sent once run is done, and is given up if run is done before the server asks for it.
func (h *holder) try(r *http.Request, run context.Context) (response *http.Response, taken bool, err error) {
	token, err := os.ReadFile(h.tokenFile)
	if err != nil {
		return nil, false, errors.New("the token file cannot be read")
	}
	// Looked at after the token was read: a later run's token is written after this one ended.
	if run != nil && run.Err() != nil {
		return nil, false, errRunEnded
	}
	var took atomic.Bool
	ctx, giveUp := context.WithCancel(unseen{r.Context()})
	// ctx lives as long as the response is read, and ends with r's.
	context.AfterFunc(r.Context(), giveUp)
	if run != nil {
		stop := context.AfterFunc(run, func() {
			if !took.Load() {
				giveUp()
			}
		})
		defer stop()
	}
	out := r.Clone(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{Got100Continue: func() { took.Store(true) }}))
	out.Header.Set("Authorization", "Bearer "+string(bytes.TrimSpace(token)))
	if r.Body != nil && r.Body != http.NoBody {
		out.Body = offered{Reader: r.Body, asked: &took}
		out.Header.Set("Expect", "100-continue")
	}
	response, err = h.base.RoundTrip(out)

	return response, took.Load(), err
}

func (h *holder) RoundTrip(r *http.Request) (*http.Response, error) {
	run := h.current()
	if run.Err() != nil {
		response, _, err := h.try(r, nil)
		return response, err
	}
	limit := time.NewTimer(h.limit)
	defer limit.Stop()
	for waits := false; ; waits = true {
		response, taken, err := h.try(r, run)
		if err != nil && !taken && run.Err() != nil {
			return nil, errRunEnded
		}
		refused := err == nil && response.StatusCode == http.StatusUnauthorized
		after, full := h.poll, false
		if err == nil && response.StatusCode == http.StatusTooManyRequests {
			// As many calls of the Bot wait there as may.
			seconds, bad := strconv.Atoi(response.Header.Get("Retry-After"))
			if full = bad == nil && seconds > 0; full {
				after = time.Duration(seconds) * time.Second
			}
		}
		if taken || err == nil && !refused && !full || errors.Is(err, fs.ErrNotExist) || r.Context().Err() != nil {
			return response, err
		}
		if !waits {
			h.log.Info("a tool's server is away or full, and the request waits for it", "refused", refused, "full", full, "error", err)
		}
		select {
		case <-limit.C:
			return response, err
		case <-r.Context().Done():
			if response != nil {
				_ = response.Body.Close()
			}
			return nil, r.Context().Err()
		case <-run.Done():
			if response != nil {
				_ = response.Body.Close()
			}
			return nil, errRunEnded
		case <-time.After(after):
		}
		if response != nil {
			_ = response.Body.Close()
		}
	}
}
