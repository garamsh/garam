// Package daemonapi speaks garam-bot daemon's local API (interface
// 12, daemon v1alpha1): its registrations, objects and watch.
package daemonapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/connector/internal/handover"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// requestTimeout bounds each request.
	requestTimeout = 10 * time.Second
	// maxAnswer bounds an answer read.
	maxAnswer = 16 << 20
)

// Client is a handover.Daemon and a declaration.Place over the
// daemon's socket. It is safe for concurrent use.
type Client struct {
	http *http.Client
	// checked is set once discovery showed a release this client
	// speaks, and cleared when the daemon stops answering (VER-3).
	checked atomic.Bool
}

var _ handover.Daemon = (*Client)(nil)

// New answers a Client of the daemon listening on socket.
func New(socket string) *Client {
	return &Client{http: &http.Client{
		Transport: &http.Transport{
			// A connection of its own per request: the transport then
			// repeats none, a claim above all (CLI-6).
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context,
				_, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
	}}
}

// List answers the registrations the daemon holds.
func (c *Client) List(ctx context.Context) ([]handover.Registration, error) {
	var listed v1alpha1.List[v1alpha1.Registration]
	err := c.registrations(ctx, http.MethodGet, "", nil, &listed)
	if err != nil {
		return nil, errorx.Wrap(err, "list registrations")
	}
	out := make([]handover.Registration, 0, len(listed.Items))
	for _, item := range listed.Items {
		out = append(out, handover.Registration{ID: item.ID,
			Controller: item.Controller, State: handover.State(item.State)})
	}
	return out, nil
}

// Claim takes a registration's token (REG-4).
func (c *Client) Claim(ctx context.Context,
	id string) (identity.RegistrationToken, error) {
	var claimed v1alpha1.Claimed
	err := c.registrations(ctx, http.MethodPost,
		"/"+url.PathEscape(id)+"/claim", nil, &claimed)
	if err != nil {
		return "", errorx.Wrap(err, "claim a registration")
	}
	if claimed.Token == "" {
		return "", errorx.New(errorx.KindInternal, "the claim answered no token")
	}
	return identity.RegistrationToken(claimed.Token), nil
}

// Report settles a claimed registration (REG-5).
func (c *Client) Report(ctx context.Context, id string,
	outcome handover.Outcome) error {
	report := v1alpha1.Report{State: v1alpha1.RegistrationFailed,
		Message: outcome.Message()}
	if outcome.IsRegistered() {
		report.State = v1alpha1.RegistrationRegistered
	}
	err := c.registrations(ctx, http.MethodPost,
		"/"+url.PathEscape(id)+"/report", report, nil)
	if err != nil {
		return errorx.Wrap(err, "report a registration")
	}
	return nil
}

// registrations calls a registrations route. A 404 and a 409 are a
// registration that no longer takes the request.
func (c *Client) registrations(ctx context.Context, method, path string,
	body, answer any) error {
	err := c.call(ctx, method, "/registrations"+path, body, answer)
	var refused *refusal
	if errors.As(err, &refused) && (refused.status == http.StatusNotFound ||
		refused.status == http.StatusConflict) {
		return handover.ErrSettled
	}
	return err
}

// call checks the daemon's release, then sends one request.
func (c *Client) call(ctx context.Context, method, path string,
	body, answer any) error {
	if err := c.discover(ctx); err != nil {
		return err
	}
	return c.send(ctx, request{method: method,
		path: v1alpha1.Prefix + path, body: body}, answer)
}

// discover reads what the daemon serves before a connection's first use
// (VER-2, VER-3).
func (c *Client) discover(ctx context.Context) error {
	if c.checked.Load() {
		return nil
	}
	var versions v1alpha1.Versions
	err := c.send(ctx, request{method: http.MethodGet,
		path: v1alpha1.VersionsPath}, &versions)
	if err != nil {
		return err
	}
	releases := make([]string, 0, len(versions.Versions))
	for _, served := range versions.Versions {
		if served.Version == v1alpha1.Version && speaks(served.SpecRelease) {
			c.checked.Store(true)
			return nil
		}
		releases = append(releases, served.Version+" "+served.SpecRelease)
	}
	// VER-3 names both releases.
	return errorx.Wrap(handover.ErrUnsupported, fmt.Sprintf(
		"the daemon serves [%s]; this connector needs %s 0.1 or later "+
			"within major 0", strings.Join(releases, ", "), v1alpha1.Version))
}

// speaks reports whether release is major 0 from minor 1, which is
// every release that has registrations as read here.
func speaks(release string) bool {
	got := strings.Split(release, ".")
	if len(got) < 2 || got[0] != "0" {
		return false
	}
	minor, err := strconv.Atoi(got[1])
	return err == nil && minor >= 1
}

// request is one request of the daemon's API.
type request struct {
	method, path string
	// body is sent as JSON where set.
	body   any
	header map[string]string
	// held is how long the daemon may hold the request.
	held time.Duration
}

// refusal is a 4xx answer other than a 429.
type refusal struct {
	status int
	code   string
}

func (r *refusal) Error() string {
	return "the daemon answered " + strconv.Itoa(r.status) + " " + r.code
}

// send sends one request and reads its answer by status.
func (c *Client) send(ctx context.Context, sent request, answer any) error {
	var encoded []byte
	if sent.body != nil {
		var err error
		if encoded, err = json.Marshal(sent.body); err != nil {
			return errorx.Wrap(err, "encode a request", errorx.KindInternal)
		}
	}
	bounded, cancel := context.WithTimeout(ctx, sent.held+requestTimeout)
	defer cancel()
	// The host is fixed; the socket is what is dialled (T-2).
	built, err := http.NewRequestWithContext(bounded, sent.method,
		"http://localhost"+sent.path, bytes.NewReader(encoded))
	if err != nil {
		return errorx.Wrap(err, "build a request", errorx.KindInternal)
	}
	if sent.body != nil {
		built.Header.Set("Content-Type", "application/json")
	}
	for name, value := range sent.header {
		built.Header.Set(name, value)
	}
	response, err := c.http.Do(built)
	if err != nil {
		c.checked.Store(false)
		return errorx.Wrap(err, "reach the daemon", errorx.KindUnavailable)
	}
	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if closeErr := response.Body.Close(); err != nil || closeErr != nil {
		c.checked.Store(false)
		return errorx.New(errorx.KindUnavailable,
			"the daemon's answer was cut short")
	}
	switch status := response.StatusCode; {
	case status == http.StatusNoContent:
		return nil
	case status == http.StatusOK || status == http.StatusCreated:
		if answer == nil {
			return nil
		}
		// The decoder's error can quote the answer, which can hold a
		// token (CLI-7).
		if json.Unmarshal(read, answer) != nil {
			return errorx.New(errorx.KindInternal,
				"the daemon's answer does not parse")
		}
		return nil
	case status == http.StatusTooManyRequests ||
		status == http.StatusServiceUnavailable:
		seconds, err := strconv.Atoi(response.Header.Get("Retry-After"))
		if err != nil || seconds < 1 {
			seconds = 1
		}
		return &handover.RetryAfterError{
			After: time.Duration(seconds) * time.Second}
	case status >= 500:
		return errorx.New(errorx.KindUnavailable,
			"the daemon answered "+strconv.Itoa(status))
	default:
		// A body that does not parse leaves the status to act on (T-8).
		var failed v1alpha1.Error
		if json.Unmarshal(read, &failed) != nil {
			failed.Error = ""
		}
		return errorx.Wrap(&refusal{status: status, code: failed.Error},
			"send a request", errorx.KindPermissionDenied)
	}
}
