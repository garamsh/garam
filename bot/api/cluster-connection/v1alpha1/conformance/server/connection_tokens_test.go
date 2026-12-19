//go:build conformance

package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/conformance/internal/wire"
)

// tokenRequest is a CTOK-1 request for connection, from a workspace of the Bot declared as bot, whose
// Sandbox carries principal.
func tokenRequest(connection, bot, principal string) map[string]any {
	return map[string]any{
		"connection": connection, "bot": bot, "principal": principal,
		"sandbox": map[string]any{"namespace": "garam-sandboxes", "name": "garam-mira-main", "uid": "4f7c0b1e-sandbox"},
	}
}

// botGRN is the GRN of the bot declared as id in the organization of record, grn:<org>/iam/bot/<id>.
func botGRN(t *testing.T, record wire.Record, id string) string {
	t.Helper()
	org, _, ok := strings.Cut(strings.TrimPrefix(record.Cluster, "grn:"), "/")
	require.True(t, ok, "the record's GRN names its organization")
	return "grn:" + org + "/iam/bot/" + id
}

// connectionName is a name of its own for each test's connection, as the organization of the records
// may be one for every test.
func connectionName(record wire.Record) string {
	return "c-" + record.Cluster[strings.LastIndex(record.Cluster, "/")+1:]
}

// appConnection is a connection the fixture keeps, connected and allowing the bots allowed, with an
// access token that expires in an hour.
func appConnection(name string, allowed ...string) map[string]any {
	return map[string]any{
		"name": name, "status": "connected", "accessToken": "stand-in-access-token",
		"expiresAt": time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format(time.RFC3339),
		"hosts":     []string{"api.github.com"},
		"header":    map[string]any{"name": "Authorization", "scheme": "Bearer"},
		"allowed":   allowed,
	}
}

// issuesForAllowedBot requires a token, its expiry, hosts and header, for a workspace of a Bot placed on
// the record and allowed by name or as every bot of the organization (CTOK-3, CTOK-4).
func issuesForAllowedBot(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	byName := connectionName(record)
	target.KeepConnection(t, record.Cluster, appConnection(byName, id))
	everyBot := appConnection(byName + "-all")
	everyBot["allowAll"] = true
	target.KeepConnection(t, record.Cluster, everyBot)

	for _, name := range []string{byName, byName + "-all"} {
		got := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(name, id, botGRN(t, record, id)))

		require.Equal(t, http.StatusOK, got.Status, string(got.Body))
		body := got.JSON(t)
		assert.Equal(t, "stand-in-access-token", body["accessToken"])
		expires, err := time.Parse(time.RFC3339, body["expiresAt"].(string))
		require.NoError(t, err)
		assert.True(t, expires.After(time.Now()), "CTOK-4: an expiry after the answer")
		assert.Equal(t, []any{"api.github.com"}, body["hosts"])
		assert.Equal(t, map[string]any{"name": "Authorization", "scheme": "Bearer"}, body["header"])
	}
}

// refusesBotNotAllowed requires a Bot the connection's allow list does not name to be refused (CTOK-3).
func refusesBotNotAllowed(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	other := target.MustDeclare(t, record.Cluster, "", bot("b"))
	name := connectionName(record)
	target.KeepConnection(t, record.Cluster, appConnection(name, other))

	got := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(name, id, botGRN(t, record, id)))

	assert.Equal(t, http.StatusForbidden, got.Status, string(got.Body))
	assert.Equal(t, "connection_not_allowed", got.ErrorCode(t))
	assert.NotContains(t, string(got.Body), "stand-in-access-token")
	allowed := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(name, other, botGRN(t, record, other)))
	assert.Equal(t, http.StatusOK, allowed.Status, "control: the Bot it allows")
}

// refusesBotNotPlacedOnRecord requires a Bot no live declaration places on the record to be refused,
// whatever the connection allows: one of another record, one tombstoned, and one never declared
// (CTOK-3).
func refusesBotNotPlacedOnRecord(t *testing.T) {
	record, bearer := target.Connect(t)
	other, _ := target.Connect(t)
	placed := target.MustDeclare(t, record.Cluster, "", bot("a"))
	elsewhere := target.MustDeclare(t, other.Cluster, "", bot("b"))
	gone := target.MustDeclare(t, record.Cluster, "", bot("c"))
	target.Fix(t, "tombstone", gone)
	name := connectionName(record)
	connection := appConnection(name)
	connection["allowAll"] = true
	target.KeepConnection(t, record.Cluster, connection)

	for why, id := range map[string]string{"another record's": elsewhere, "tombstoned": gone, "never declared": "none"} {
		got := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(name, id, botGRN(t, record, id)))
		assert.Equal(t, http.StatusForbidden, got.Status, "%s: %s", why, got.Body)
		assert.Equal(t, "connection_not_allowed", got.ErrorCode(t), why)
	}
	got := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(name, placed, botGRN(t, record, placed)))
	assert.Equal(t, http.StatusOK, got.Status, "control: the Bot placed on the record")
}

// refusesPrincipalOfAnotherBot requires a request whose principal is not the GRN of the Bot it names to
// be refused, though both Bots are placed on the record and allowed (CTOK-3).
func refusesPrincipalOfAnotherBot(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	other := target.MustDeclare(t, record.Cluster, "", bot("b"))
	name := connectionName(record)
	target.KeepConnection(t, record.Cluster, appConnection(name, id, other))

	for why, principal := range map[string]string{
		"another bot's GRN": botGRN(t, record, other), "an opaque string": "mira", "another organization's": "grn:other/iam/bot/" + id,
	} {
		got := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(name, id, principal))
		assert.Equal(t, http.StatusForbidden, got.Status, "%s: %s", why, got.Body)
		assert.Equal(t, "connection_not_allowed", got.ErrorCode(t), why)
	}
	got := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(name, id, botGRN(t, record, id)))
	assert.Equal(t, http.StatusOK, got.Status, "control: the Bot's own GRN")
}

// unknownConnectionIs404 requires a connection the organization does not hold to be 404 (CTOK-3).
func unknownConnectionIs404(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))

	got := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(connectionName(record), id, botGRN(t, record, id)))

	assert.Equal(t, http.StatusNotFound, got.Status, string(got.Body))
	assert.Equal(t, "connection_not_found", got.ErrorCode(t))
}

// reconnectNeededIs409 requires a connection that must be connected again to be 409 for a Bot it allows
// (CTOK-3).
func reconnectNeededIs409(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	name := connectionName(record)
	connection := appConnection(name, id)
	connection["status"] = "reconnect_needed"
	target.KeepConnection(t, record.Cluster, connection)

	got := target.Post(t, wire.ConnectionTokenPath, bearer, tokenRequest(name, id, botGRN(t, record, id)))

	assert.Equal(t, http.StatusConflict, got.Status, string(got.Body))
	assert.Equal(t, "connection_unusable", got.ErrorCode(t))
	assert.NotContains(t, string(got.Body), "stand-in-access-token")
}

// refusesMalformedTokenRequest requires a request CTOK-1 does not admit to be 400 invalid_request.
func refusesMalformedTokenRequest(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	grn := botGRN(t, record, id)
	noSandbox := tokenRequest("github", id, grn)
	delete(noSandbox, "sandbox")

	for why, body := range map[string]map[string]any{
		"no connection":           tokenRequest("", id, grn),
		"no principal":            tokenRequest("github", id, ""),
		"a principal over 1024 B": tokenRequest("github", id, strings.Repeat("p", 1025)),
		"no sandbox":              noSandbox,
	} {
		got := target.Post(t, wire.ConnectionTokenPath, bearer, body)
		assert.Equal(t, http.StatusBadRequest, got.Status, "%s: %s", why, got.Body)
		assert.Equal(t, "invalid_request", got.ErrorCode(t), why)
	}
}
