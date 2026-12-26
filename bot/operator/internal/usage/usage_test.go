package usage_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/usage"
)

// The test's gateway, workspace's Bot namespace, route and minute.
const (
	source       = "/sluice/node-a"
	botNamespace = "bots"
	route        = "anthropic"
	minute       = "2026-12-18T10:00:00Z"
	model        = "claude-sonnet"
)

// Bot a's UID and declaration, the caller of a gateway record, a CloudEvent's version and data type, and
// the id of a test's first event.
const (
	uidOfA         = "uid-a"
	declarationOfA = "decl-a"
	caller         = "mvmd"
	specVersion    = "1.0"
	jsonData       = "application/json"
	firstEvent     = "e-1"
)

const issuerURL = "https://kubernetes.default.svc"

type keys struct{ set jose.JSONWebKeySet }

func (k keys) Keys(context.Context) (bottoken.Issuer, error) {
	return bottoken.Issuer{URL: issuerURL, Keys: k.set}, nil
}

type fixture struct {
	t        *testing.T
	key      *rsa.PrivateKey
	buffer   *usage.Buffer
	receiver *usage.Receiver
	now      time.Time

	// pods is the receiver's, listing listed, or failing with listErr; lists counts its lists, and waits
	// are the waits for the floor between two.
	pods    *usage.Pods
	listed  map[string]usage.Workspace
	listErr error
	lists   int
	waits   []time.Duration
}

func newFixture(t *testing.T) *fixture { return newFixtureLogging(t, nil) }

func newFixtureLogging(t *testing.T, log *slog.Logger) *fixture {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	f := &fixture{t: t, key: key, buffer: usage.NewBuffer(), now: time.Now()}
	f.pods = usage.NewPods(usage.PodsConfig{
		List: func(context.Context) (map[string]usage.Workspace, error) {
			f.lists++
			return f.listed, f.listErr
		},
		Now: func() time.Time { return f.now },
		// Run's wait between its lists ends the loop; the wait for the floor passes at once.
		Wait: func(_ context.Context, d time.Duration) error {
			if d == 30*time.Second {
				return context.Canceled
			}
			f.waits = append(f.waits, d)
			f.now = f.now.Add(d)
			return nil
		},
	})
	f.receiver = usage.NewReceiver(usage.Config{
		Pods:    f.pods,
		Log:     log,
		Senders: []string{"egress-system/sluice"},
		Keys:    keys{jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256"}}}},
		Workspace: func(_ context.Context, namespace, name string) (usage.Workspace, bool, error) {
			if namespace == "workspaces" && name == "w-a" {
				return usage.Workspace{BotNamespace: botNamespace, BotName: "a", BotUID: uidOfA}, true, nil
			}
			if namespace == "workspaces" && name == "w-moved" {
				return usage.Workspace{BotNamespace: botNamespace, BotName: "a", BotUID: "uid-before"}, true, nil
			}
			return usage.Workspace{}, false, nil
		},
		Bot: func(namespace, name string) (string, string, bool) {
			if namespace == botNamespace && name == "a" {
				return declarationOfA, uidOfA, true
			}
			return "", "", false
		},
		Buffer: f.buffer,
		Now:    func() time.Time { return f.now },
	})
	return f
}

// token is a ServiceAccount token of sub for audience, signed by the API server's key.
func (f *fixture) token(sub, audience string) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: f.key},
		(&jose.SignerOptions{}).WithHeader("kid", "k1"))
	require.NoError(f.t, err)
	raw, err := jwt.Signed(signer).Claims(jwt.Claims{Issuer: issuerURL, Subject: sub, Audience: jwt.Audience{audience},
		IssuedAt: jwt.NewNumericDate(f.now), Expiry: jwt.NewNumericDate(f.now.Add(time.Hour))}).Serialize()
	require.NoError(f.t, err)
	return raw
}

func gatewayEvent(id, workspace, kind string) map[string]any {
	data := map[string]any{"workspace": workspace, "secret": map[string]any{"caller": caller, "name": route},
		"model": model, "minute": minute, "requests": 3, "inputTokens": 30,
		"outputTokens": 12, "refused": 1}
	typ := connection.UsageTypeLLMUsage
	if kind == "limit" {
		typ = connection.UsageTypeLLMLimit
		data = map[string]any{"workspace": workspace, "secret": map[string]any{"caller": caller, "name": route},
			"model": model, "limit": "tokensPerDay", "at": "2026-12-18T10:00:30Z",
			"retryAfter": "2026-12-19T00:00:00Z"}
	}
	return map[string]any{"specversion": specVersion, "id": id, "source": source, "type": typ,
		"subject": workspace, "time": minute, "datacontenttype": jsonData, "data": data}
}

func (f *fixture) post(token, contentType string, body any) int {
	encoded, err := json.Marshal(body)
	require.NoError(f.t, err)
	req := httptest.NewRequest(http.MethodPost, usage.Path, bytes.NewReader(encoded))
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	f.receiver.ServeHTTP(rec, req)
	return rec.Code
}

func TestReceiver_HoldsTheEventsOfABotThisRecordAppliedNamedAsItsDeclaration(t *testing.T) {
	f := newFixture(t)
	batch := []any{gatewayEvent(firstEvent, "workspaces/w-a", "usage"), gatewayEvent("e-2", "workspaces/w-a", "limit"),
		gatewayEvent("e-3", "workspaces/w-other", "usage"), gatewayEvent("e-4", "workspaces/w-moved", "usage"),
		map[string]any{"specversion": specVersion, "id": "e-5", "source": source, "type": "sh.garam.sluice.dns.refused",
			"time": minute, "data": map[string]any{}}}

	code := f.post(f.token("system:serviceaccount:egress-system:sluice", usage.DefaultAudience),
		"application/cloudevents-batch+json", batch)

	require.Equal(t, http.StatusAccepted, code)
	held, dropped, _ := f.buffer.Pending(connection.MaxUsagePerReport)
	assert.Zero(t, dropped)
	require.Len(t, held, 2, "a workspace no Bot of the record runs, a Bot since replaced, and an unknown type are left out")
	assert.Equal(t, connection.UsageEvent{ID: firstEvent, Source: source, Type: connection.UsageTypeLLMUsage,
		Time: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC),
		Data: connection.UsageData{DeclarationID: declarationOfA, Route: route, Model: model,
			Requests: 3, InputTokens: 30, OutputTokens: 12, Refused: 1}}, held[0])
	assert.Equal(t, connection.LimitTokensPerDay, held[1].Data.Limit)
	require.NotNil(t, held[1].Data.RetryAfter)
}

func TestReceiver_AdmitsOnlyTheSendersTokenForItsAudience(t *testing.T) {
	f := newFixture(t)
	event := gatewayEvent(firstEvent, "workspaces/w-a", "usage")
	for name, token := range map[string]string{
		"no token":                 "",
		"another ServiceAccount":   f.token("system:serviceaccount:bots:a", usage.DefaultAudience),
		"another audience":         f.token("system:serviceaccount:egress-system:sluice", "garam-connector"),
		"not a ServiceAccount sub": f.token("alice", usage.DefaultAudience),
	} {
		assert.Equal(t, http.StatusUnauthorized, f.post(token, "application/cloudevents+json", event), name)
	}
	held, _, _ := f.buffer.Pending(10)
	assert.Empty(t, held)

	sender := f.token("system:serviceaccount:egress-system:sluice", usage.DefaultAudience)
	assert.Equal(t, http.StatusUnsupportedMediaType, f.post(sender, jsonData, event), "binary mode is not taken")
	assert.Equal(t, http.StatusBadRequest, f.post(sender, "application/cloudevents+json", map[string]any{"id": "e"}))
	assert.Equal(t, http.StatusAccepted, f.post(sender, "application/cloudevents+json", event), "control: one event")
}

func TestBuffer_HoldsAnEventOnceUntilAnAcceptedReportCarriedItAndCountsWhatItDropped(t *testing.T) {
	b := usage.NewBuffer()
	event := func(id string) connection.UsageEvent {
		return connection.UsageEvent{ID: id, Source: source, Type: connection.UsageTypeLLMUsage}
	}
	b.Hold([]connection.UsageEvent{event(firstEvent), event(firstEvent), event("e-2")})
	select {
	case <-b.Changed():
	default:
		t.Fatal("holding an event is a change (REP-4)")
	}

	sent, _, mark := b.Pending(1)
	require.Len(t, sent, 1)
	b.Hold([]connection.UsageEvent{event("e-3")})
	again, _, _ := b.Pending(10)
	assert.Len(t, again, 3, "an event sent and not yet accepted is sent again; e-1 posted twice is held once")

	b.Taken(mark)
	left, _, _ := b.Pending(10)
	require.Len(t, left, 2)
	assert.Equal(t, "e-2", left[0].ID, "an accepted report's events are not sent again (REP-14)")

	for i := range usage.MaxHeld + 2 {
		b.Hold([]connection.UsageEvent{event("bulk-" + time.Duration(i).String())})
	}
	_, dropped, mark := b.Pending(10)
	assert.Equal(t, 4, dropped, "the oldest past the bound are dropped and counted")
	b.Hold(make([]connection.UsageEvent, 0))
	b.Taken(declaration.UsageMark{Through: mark.Through, Dropped: mark.Dropped})
	_, dropped, _ = b.Pending(10)
	assert.Zero(t, dropped, "the count starts again at an accepted report")
}
