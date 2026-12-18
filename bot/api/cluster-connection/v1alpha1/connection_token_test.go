package v1alpha1_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

func tokenRequest() connection.ConnectionTokenRequest {
	return connection.ConnectionTokenRequest{
		Connection: "github", Bot: "b-1",
		Sandbox:   connection.Sandbox{Namespace: "garam-sandboxes", Name: "garam-mira-main", UID: "5d1c1c6e-2a3c-4a5e-9f1e-0e0c0d0b0a09"},
		Principal: "grn:acme/iam/bot/b-1",
	}
}

func TestCheckConnectionTokenRequest_CTOK1(t *testing.T) {
	assert.NoError(t, connection.CheckConnectionTokenRequest(tokenRequest()), "control: a request CTOK-1 admits")
	for name, change := range map[string]func(*connection.ConnectionTokenRequest){
		"no connection":            func(r *connection.ConnectionTokenRequest) { r.Connection = "" },
		"a connection with space":  func(r *connection.ConnectionTokenRequest) { r.Connection = "git hub" },
		"a connection too long":    func(r *connection.ConnectionTokenRequest) { r.Connection = strings.Repeat("a", 254) },
		"no bot":                   func(r *connection.ConnectionTokenRequest) { r.Bot = "" },
		"a bot with a slash":       func(r *connection.ConnectionTokenRequest) { r.Bot = "b/1" },
		"a namespace not a label":  func(r *connection.ConnectionTokenRequest) { r.Sandbox.Namespace = "Garam" },
		"a name not a subdomain":   func(r *connection.ConnectionTokenRequest) { r.Sandbox.Name = "-x" },
		"no uid":                   func(r *connection.ConnectionTokenRequest) { r.Sandbox.UID = "" },
		"no principal":             func(r *connection.ConnectionTokenRequest) { r.Principal = "" },
		"a principal too long":     func(r *connection.ConnectionTokenRequest) { r.Principal = strings.Repeat("p", 1025) },
		"a principal with control": func(r *connection.ConnectionTokenRequest) { r.Principal = "grn:acme\n" },
		"a principal not UTF-8":    func(r *connection.ConnectionTokenRequest) { r.Principal = "\xff" },
	} {
		t.Run(name, func(t *testing.T) {
			r := tokenRequest()
			change(&r)
			assert.ErrorIs(t, connection.CheckConnectionTokenRequest(r), connection.ErrConnectionTokenRequest)
		})
	}
}

func TestCheckConnectionToken_CTOK4(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	token := func() connection.ConnectionToken {
		return connection.ConnectionToken{
			AccessToken: "gho_stand-in", ExpiresAt: now.Add(time.Hour), Hosts: []string{"api.github.com", "*.githubusercontent.com:443"},
			Header: connection.ConnectionTokenHeader{Name: "Authorization", Scheme: "Bearer"},
		}
	}
	assert.NoError(t, connection.CheckConnectionToken(token(), now), "control: an answer CTOK-4 admits")
	noScheme := token()
	noScheme.Header.Scheme = ""
	assert.NoError(t, connection.CheckConnectionToken(noScheme, now), "an empty scheme puts the token alone")
	for name, change := range map[string]func(*connection.ConnectionToken){
		"no token":                func(c *connection.ConnectionToken) { c.AccessToken = "" },
		"a token with a space":    func(c *connection.ConnectionToken) { c.AccessToken = "a b" },
		"an expiry not after now": func(c *connection.ConnectionToken) { c.ExpiresAt = now },
		"no host":                 func(c *connection.ConnectionToken) { c.Hosts = nil },
		"too many hosts":          func(c *connection.ConnectionToken) { c.Hosts = make([]string, 257) },
		"an empty host":           func(c *connection.ConnectionToken) { c.Hosts = []string{""} },
		"a header not a field":    func(c *connection.ConnectionToken) { c.Header.Name = "Auth orization" },
		"a scheme with a space":   func(c *connection.ConnectionToken) { c.Header.Scheme = "Bear er" },
	} {
		t.Run(name, func(t *testing.T) {
			c := token()
			change(&c)
			assert.ErrorIs(t, connection.CheckConnectionToken(c, now), connection.ErrConnectionToken)
		})
	}
}
