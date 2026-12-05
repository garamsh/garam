// Package place is the desktop app's client of interface 12, the PC
// daemon's local API: HTTP/1.1 and JSON on a Unix socket, written
// against github.com/garamsh/garam-bot/api and held to its client
// suite (ADR-0202 decision 4). It imports nothing of garam's account
// path and holds no token of a bot.
package place

import (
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
	"time"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"
)

// ErrUnsupported is what Check's error wraps when the daemon serves no
// release of the API this client speaks (VER-3). A daemon that cannot
// be reached is not unsupported, and its error does not wrap this one.
var ErrUnsupported = errors.New("the daemon serves no release of the local API this client speaks")

// The backoff of T-9: from one second, doubling to thirty.
const (
	firstBackoff = time.Second
	lastBackoff  = 30 * time.Second
)

// reliesOn is the release that has every feature this client uses
// (VER-3): it uses nothing a later release added.
const reliesOn = "0.1.0"

// Sleep waits d and returns the context's error when ctx ends first.
type Sleep func(ctx context.Context, d time.Duration) error

// Client reads and drives the daemon at the socket T-2 names. It
// keeps no connection and no state between calls.
type Client struct {
	sleep Sleep
}

// New returns a Client that waits between its attempts by sleep, or by
// the clock where sleep is nil.
func New(sleep Sleep) *Client {
	if sleep == nil {
		sleep = clockSleep
	}
	return &Client{sleep: sleep}
}

func clockSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// answer is one answer of the daemon.
type answer struct {
	status     int
	body       []byte
	retryAfter time.Duration
}

// send makes one request to the socket T-2 names. Each request has a
// connection of its own, closed with its answer, so the transport
// never repeats a request on a connection the daemon closed (CLI-6).
func send(ctx context.Context, method, path string, query url.Values) (answer, error) {
	socket := v1alpha1.SocketPath()
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}
	defer transport.CloseIdleConnections()
	target := "http://daemon" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return answer{}, err
	}
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		return answer{}, fmt.Errorf("reach the daemon at %s: %w", socket, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, v1alpha1.MaxBody))
	if err != nil {
		return answer{}, fmt.Errorf("read the daemon's answer: %w", err)
	}
	a := answer{status: response.StatusCode, body: body}
	if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
		a.retryAfter = time.Duration(seconds) * time.Second
	}
	return a, nil
}

// failure is the error of an answer other than the one expected (T-8).
func (a answer) failure(method, path string) error {
	var body v1alpha1.Error
	_ = json.Unmarshal(a.body, &body)
	return fmt.Errorf("%s %s: %d %s: %s", method, path, a.status, body.Error, body.Message)
}

// Check reads discovery, which every other call reads first, and
// answers nil where the daemon serves a release this client speaks.
func (c *Client) Check(ctx context.Context) error {
	a, err := send(ctx, http.MethodGet, v1alpha1.VersionsPath, nil)
	if err != nil {
		return err
	}
	if a.status != http.StatusOK {
		return a.failure(http.MethodGet, v1alpha1.VersionsPath)
	}
	var versions v1alpha1.Versions
	if err := json.Unmarshal(a.body, &versions); err != nil {
		return fmt.Errorf("read discovery: %w", err)
	}
	served := make([]string, 0, len(versions.Versions))
	for _, v := range versions.Versions {
		if v.Version == v1alpha1.Version && covers(v.SpecRelease, reliesOn) {
			return nil
		}
		served = append(served, v.Version+" "+v.SpecRelease)
	}
	return fmt.Errorf("%w: it serves [%s], and this client speaks %s %s", ErrUnsupported,
		strings.Join(served, ", "), v1alpha1.Version, reliesOn)
}

// covers says whether release has every feature of wanted: the same
// major and a minor no lower. A patch is not compared (VER-3).
func covers(release, wanted string) bool {
	major, minor, ok := majorMinor(release)
	wantMajor, wantMinor, wantOK := majorMinor(wanted)
	return ok && wantOK && major == wantMajor && minor >= wantMinor
}

func majorMinor(release string) (major, minor int, ok bool) {
	parts := strings.Split(release, ".")
	if len(parts) != 3 {
		return 0, 0, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	minor, err = strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// Claim claims the registration id once, whatever the answer, and
// returns its token (CLI-6). The token is the caller's to hold in
// memory only.
func (c *Client) Claim(ctx context.Context, id string) (string, error) {
	if err := c.Check(ctx); err != nil {
		return "", err
	}
	path := v1alpha1.Prefix + "/registrations/" + url.PathEscape(id) + "/claim"
	a, err := send(ctx, http.MethodPost, path, nil)
	if err != nil {
		return "", err
	}
	if a.status != http.StatusOK {
		return "", a.failure(http.MethodPost, path)
	}
	var claimed v1alpha1.Claimed
	if err := json.Unmarshal(a.body, &claimed); err != nil || claimed.Token == "" {
		return "", errors.Join(errors.New("the claim's answer holds no token"), err)
	}
	return claimed.Token, nil
}

// Delete deletes the object kind/name as the controller of the
// binding owner (CLI-5).
func (c *Client) Delete(ctx context.Context, owner, kind, name string) error {
	if err := c.Check(ctx); err != nil {
		return err
	}
	path := v1alpha1.Prefix + "/objects/" + url.PathEscape(kind) + "/" + url.PathEscape(name)
	a, err := send(ctx, http.MethodDelete, path, url.Values{"owner": {owner}})
	if err != nil {
		return err
	}
	if a.status != http.StatusNoContent {
		return a.failure(http.MethodDelete, path)
	}
	return nil
}
