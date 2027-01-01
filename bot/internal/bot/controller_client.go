package bot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpproxy"
)

// pollTimeout is how long a poll is read: garam holds one 30 seconds and more, and asks its clients
// to read at least 45 (pollBotChat).
const pollTimeout = 75 * time.Second

// maxDelivery bounds what is read of one answer: a message of MaxMessage, quoted, and what stands beside it.
const maxDelivery = 4*MaxMessage + maxAnswer

// ControllerConfig is what a ControllerClient reaches the controller with.
type ControllerConfig struct {
	// URL is the base URL the bot dials its controller's message source at.
	URL string
	// Origin is the controller's origin, which is not the address dialled where a proxy stands between:
	// the htu of each proof is the route's URL at it. It is https://<lowercase host>[:<port>], with no
	// path or trailing slash.
	Origin string
	// RootFile holds the root the controller's certificate chains to, read again as it changes.
	RootFile string
	// Address is the bot's source at its controller (interface 1's OWN-2).
	Address  string
	Identity ControllerIdentity
	Logger   *slog.Logger
}

// ControllerClient makes the requests of a bot of a controller binding at its controller, with the
// bot's own token: its chat's (ChatSource) and its presence. The bot's mailbox is not among them: it
// starts nothing, and the bot reads it by a tool (ADR 0148).
type ControllerClient struct {
	cfg ControllerConfig

	mu     sync.Mutex
	root   placeTrust
	client *http.Client
}

// NewControllerClient returns the ControllerClient under cfg.
func NewControllerClient(cfg ControllerConfig) (*ControllerClient, error) {
	if cfg.URL == "" || cfg.Origin == "" || cfg.RootFile == "" || cfg.Address == "" || cfg.Identity == nil {
		return nil, errors.New("the controller binding's messageSourceUrl, messageOrigin and trustFile are given together, with the bot's source and its controller token")
	}
	if !canonicalOrigin(cfg.Origin) {
		// The controller compares each proof's htu as written, so another spelling fails every request.
		return nil, errors.New("the controller binding's messageOrigin is https://<lowercase host>[:<port>], with no path or trailing slash")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	return &ControllerClient{cfg: cfg, root: placeTrust{file: cfg.RootFile}}, nil
}

// controllerAnswer is the controller's answer to a request, and the token the request carried.
type controllerAnswer struct {
	token  string
	status int
	header http.Header
	body   []byte
}

// errNoControllerToken is a request made before the first token, or after one expired or was refused.
var errNoControllerToken = errors.New("the bot holds no controller token")

// request makes one request of the bot at route under its address, with the bot's token and a proof of
// it. Its error names no URL, so no cursor.
func (c *ControllerClient) request(ctx context.Context, method, route, query string, payload []byte) (controllerAnswer, error) {
	token := c.cfg.Identity.Token()
	if token == "" {
		return controllerAnswer{}, errNoControllerToken
	}
	client, err := c.httpClient()
	if err != nil {
		return controllerAnswer{}, err
	}
	// The address is one segment, its / as %2F and its : literal, as the controller compares the paths
	// as written.
	path := "/bots/" + url.PathEscape(c.cfg.Address) + route
	proof, err := c.cfg.Identity.Proof(method, c.cfg.Origin+path, token)
	if err != nil {
		return controllerAnswer{}, err
	}
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.cfg.URL, "/")+path+query, reader)
	if err != nil {
		return controllerAnswer{}, err
	}
	request.Header.Set("Authorization", "DPoP "+token)
	request.Header.Set(headerProof, proof)
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return controllerAnswer{}, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxDelivery))
	if err != nil {
		return controllerAnswer{}, fmt.Errorf("read the answer: %w", err)
	}
	return controllerAnswer{token: token, status: response.StatusCode, header: response.Header, body: body}, nil
}

// messageTaskID is the task identifier of the turn garam identifies by id: id itself where it is
// one, and otherwise a digest of it, so every hand-out of one turn gives one task (TASK-1). One that would
// read as work nobody typed is a digest too.
func messageTaskID(id string) string {
	if taskID.MatchString(id) && !strings.HasPrefix(id, workTask) {
		return id
	}
	return digestTaskID(id)
}

func digestTaskID(id string) string {
	digest := sha256.Sum256([]byte(id))
	return "m-" + hex.EncodeToString(digest[:16])
}

// workTask begins the task identifier of a turn that nobody typed, by which a process knows the run that
// one before it left: garam hands such a turn out no more once it began.
const workTask = "work-"

// workTaskID is messageTaskID of a turn that nobody typed.
func workTaskID(id string) string {
	if of := workTask + id; taskID.MatchString(of) {
		return of
	}
	return workTask + digestTaskID(id)
}

// httpClient answers the client trusting garam's root alone, built again when the root file changes.
// It reads a poll for pollTimeout, follows no redirect, and goes through the proxy the
// environment names, read as it is built.
func (c *ControllerClient) httpClient() (*http.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	changed, err := c.root.read()
	if err != nil {
		return nil, fmt.Errorf("read garam's root: %w", err)
	}
	if changed || c.client == nil {
		proxy := httpproxy.FromEnvironment().ProxyFunc()
		c.client = &http.Client{
			Timeout: pollTimeout,
			// Not traced: a poll is no request of a trace's but the bot's idle wait, one every 30 seconds, and
			// its URL carries the cursor. The trace a turn was stored under reaches its task in the
			// delivery instead (garam#2961).
			Transport: &http.Transport{
				Proxy:           func(r *http.Request) (*url.URL, error) { return proxy(r.URL) },
				TLSClientConfig: &tls.Config{RootCAs: c.root.roots, MinVersion: tls.VersionTLS12},
			},
			// A redirect would carry the token wherever it pointed.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return c.client, nil
}

// canonicalOrigin reports whether origin is the one spelling garam compares a proof's htu by:
// https, a lowercase host, a port only where one is written, and nothing after it.
func canonicalOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" {
		return false
	}
	return u.Host == strings.ToLower(u.Host) && !strings.HasSuffix(u.Host, ":") && "https://"+u.Host == origin
}

// refusalCode is the kind of garam's Error body, empty where it has none.
func refusalCode(body []byte) string {
	var parsed struct {
		Kind string `json:"kind"`
	}
	_ = json.Unmarshal(body, &parsed)
	return parsed.Kind
}
