// Package daemonapi reads the place and keeps a controller binding over
// garam-bot daemon's local API (interface 12, daemon v1alpha1).
package daemonapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"
	"github.com/go-jose/go-jose/v4"

	"github.com/garamsh/garam/connector/internal/bottoken"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	requestTimeout = 10 * time.Second
	maxAnswer      = 1 << 20
)

// Client is a bottoken.Place and bottoken.Bindings over the daemon's
// socket. Every route it reads is in the daemon's first release, so it
// reads no discovery of its own: the connector's other clients of the
// daemon report an unsupported one (VER-3).
type Client struct{ http *http.Client }

var (
	_ bottoken.Place    = (*Client)(nil)
	_ bottoken.Bindings = (*Client)(nil)
)

// New answers a Client of the daemon listening on socket.
func New(socket string) *Client {
	return &Client{http: &http.Client{
		Timeout: requestTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context,
				_, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
	}}
}

// Keys answers the place's credential issuer and keys.
func (c *Client) Keys(ctx context.Context) (string, jose.JSONWebKeySet,
	error) {
	var keys jose.JSONWebKeySet
	place, err := c.place(ctx)
	if err != nil {
		return "", keys, err
	}
	if _, err := c.get(ctx, "/credentials/jwks", &keys); err != nil {
		return "", keys, errorx.Wrap(err, "read the place's keys")
	}
	return v1alpha1.IssuerPrefix + place.ID, keys, nil
}

// Holder answers a host's holder where instance is the place's host
// child: the daemon issues this server's credential to nothing else.
func (c *Client) Holder(ctx context.Context,
	instance string) (bottoken.Holder, bool, error) {
	place, err := c.place(ctx)
	if err != nil {
		return bottoken.Holder{}, false, err
	}
	current := instance != "" && instance == place.Host.Instance
	return bottoken.Holder{Namespace: place.Namespace}, current, nil
}

// Runs reports whether garam owns a Bot of that name that is not
// stopped. A place has one namespace and one host, which holds every
// Bot of it (interface 12 CRED-4).
func (c *Client) Runs(ctx context.Context,
	_, namespace, name string) (bool, error) {
	place, err := c.place(ctx)
	if err != nil {
		return false, err
	}
	if namespace != place.Namespace {
		return false, nil
	}
	var entry v1alpha1.Entry
	found, err := c.get(ctx, "/objects/"+v1alpha1.KindBot+"/"+
		url.PathEscape(name), &entry)
	if err != nil {
		return false, errorx.Wrap(err, "read a Bot")
	}
	return found && entry.Owner == bottoken.BindingName && !entry.Stopped, nil
}

// Binding answers the controller binding of that name.
func (c *Client) Binding(ctx context.Context,
	name string) (bottoken.Binding, bool, error) {
	var held v1alpha1.Binding
	found, err := c.get(ctx, "/bindings/"+url.PathEscape(name), &held)
	if err != nil {
		return bottoken.Binding{}, false, errorx.Wrap(err, "read a binding")
	}
	return bottoken.Binding{BotTokenURL: held.BotTokenURL,
		Trust: held.Trust}, found, nil
}

// PutBinding creates or replaces the binding.
func (c *Client) PutBinding(ctx context.Context, name string,
	binding bottoken.Binding) error {
	body, err := json.Marshal(v1alpha1.Binding{Name: name,
		BotTokenURL: binding.BotTokenURL, Trust: binding.Trust})
	if err != nil {
		return errorx.Wrap(err, "encode a binding", errorx.KindInternal)
	}
	status, _, err := c.send(ctx, http.MethodPut,
		"/bindings/"+url.PathEscape(name), body)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return answered(status)
	}
	return nil
}

func (c *Client) place(ctx context.Context) (v1alpha1.Place, error) {
	var place v1alpha1.Place
	found, err := c.get(ctx, "/place", &place)
	if err == nil && !found {
		err = answered(http.StatusNotFound)
	}
	if err != nil {
		return place, errorx.Wrap(err, "read the place")
	}
	return place, nil
}

// get reads path into answer, and answers false on 404.
func (c *Client) get(ctx context.Context, path string,
	answer any) (bool, error) {
	status, body, err := c.send(ctx, http.MethodGet, path, nil)
	switch {
	case err != nil:
		return false, err
	case status == http.StatusNotFound:
		return false, nil
	case status != http.StatusOK:
		return false, answered(status)
	}
	if err := json.Unmarshal(body, answer); err != nil {
		return false, errorx.Wrap(err, "parse the daemon's answer",
			errorx.KindInternal)
	}
	return true, nil
}

func (c *Client) send(ctx context.Context, method, path string,
	body []byte) (int, []byte, error) {
	// The host is fixed; the socket is what is dialled (T-6).
	request, err := http.NewRequestWithContext(ctx, method,
		"http://localhost"+v1alpha1.Prefix+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, errorx.Wrap(err, "build a request",
			errorx.KindInternal)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, errorx.Wrap(err, "reach the daemon",
			errorx.KindUnavailable)
	}
	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if closeErr := response.Body.Close(); err != nil || closeErr != nil {
		return 0, nil, errorx.New(errorx.KindUnavailable,
			"the daemon's answer was cut short")
	}
	return response.StatusCode, read, nil
}

func answered(status int) error {
	return errorx.New(errorx.KindUnavailable,
		"the daemon answered "+strconv.Itoa(status))
}
