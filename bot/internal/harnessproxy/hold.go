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
type holder struct {
	tokenFile   string
	base        http.RoundTripper
	log         *slog.Logger
	limit, poll time.Duration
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

	return &holder{tokenFile: tokenFile, base: base, log: log, limit: holdLimit, poll: holdPoll}
}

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

// try sends r once, with the token as it is now, and reports whether the server took any of it.
func (h *holder) try(r *http.Request) (response *http.Response, taken bool, err error) {
	token, err := os.ReadFile(h.tokenFile)
	if err != nil {
		return nil, false, errors.New("the token file cannot be read")
	}
	var took atomic.Bool
	out := r.Clone(httptrace.WithClientTrace(unseen{r.Context()}, &httptrace.ClientTrace{Got100Continue: func() { took.Store(true) }}))
	out.Header.Set("Authorization", "Bearer "+string(bytes.TrimSpace(token)))
	if r.Body != nil && r.Body != http.NoBody {
		out.Body = offered{Reader: r.Body, asked: &took}
		out.Header.Set("Expect", "100-continue")
	}
	response, err = h.base.RoundTrip(out)

	return response, took.Load(), err
}

func (h *holder) RoundTrip(r *http.Request) (*http.Response, error) {
	limit := time.NewTimer(h.limit)
	defer limit.Stop()
	for waits := false; ; waits = true {
		response, taken, err := h.try(r)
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
		case <-time.After(after):
		}
		if response != nil {
			_ = response.Body.Close()
		}
	}
}
