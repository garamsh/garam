package session_test

import (
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// call is a request a bot made to a route of garam.
type call struct {
	Method, Path, Authorization, DPoP string
}

// resource answers the issuer's own paths as the issuer does and every
// other as a route of garam that holds no mail, writing down what each
// request carried.
type resource struct {
	issuer *issuertest.Issuer
	mu     sync.Mutex
	calls  []call
	status int
}

func (r *resource) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if issuertest.Handles(req.URL.Path) || req.URL.Path == "/api/v1/auth/logout" {
		r.issuer.ServeHTTP(w, req)
		return
	}
	r.mu.Lock()
	r.calls = append(r.calls, call{req.Method, req.URL.Path, req.Header.Get("Authorization"), req.Header.Get("DPoP")})
	status := r.status
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if status != 0 {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{}`))
		return
	}
	_, _ = w.Write([]byte(`{"mail":[]}`))
}

func (r *resource) seen() []call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]call(nil), r.calls...)
}

// botSession is a signed-in session on a clock the test moves.
func botSession(t *testing.T) (*session.Session, *resource, *time.Time) {
	t.Helper()
	issuer := issuertest.New()
	res := &resource{issuer: issuer}
	s, srv := nativeSession(t, res)
	now := time.Now()
	clock := &now
	issuer.Now = func() time.Time { return *clock }
	s.Now = func() time.Time { return *clock }
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)
	require.NoError(t, s.Complete(bounded(t), a))
	return s, res, clock
}

const bot = "grn:acme/iam/bot/ann"

func listMail(t *testing.T, s *session.Session, scope ...string) error {
	t.Helper()
	api, err := s.BotAPI(t.Context(), bot, scope)
	if err != nil {
		return err
	}
	_, err = api.ListRegisteredBotMailWithResponse(t.Context(), "acme", "ann")
	return err
}

func TestBotAPI_CallsWithTheDelegatedTokenAndAProofOfTheBotsKeyForTheActionsAsked(t *testing.T) {
	s, res, _ := botSession(t)

	require.NoError(t, listMail(t, s, "iam:message.send"))

	require.Len(t, res.issuer.Exchanges, 1)
	exchange := res.issuer.Exchanges[0]
	assert.Equal(t, bot, exchange.Bot)
	assert.Equal(t, s.APIBase(), exchange.Audience, "the audience is the issuer's own identifier")
	assert.Equal(t, []string{"iam:message.send"}, exchange.Scope)
	calls := res.seen()
	require.Len(t, calls, 1)
	token, ok := strings.CutPrefix(calls[0].Authorization, "DPoP ")
	require.True(t, ok, "the token goes under the DPoP scheme")
	parsed, err := jwt.ParseSigned(calls[0].DPoP, []jose.SignatureAlgorithm{jose.ES256})
	require.NoError(t, err)
	head := parsed.Headers[0]
	assert.Equal(t, "dpop+jwt", head.ExtraHeaders[jose.HeaderType])
	var claims struct {
		HTM, HTU, ATH, JTI string
	}
	var raw map[string]any
	require.NoError(t, parsed.Claims(head.JSONWebKey.Key, &raw))
	claims.HTM, _ = raw["htm"].(string)
	claims.HTU, _ = raw["htu"].(string)
	claims.ATH, _ = raw["ath"].(string)
	claims.JTI, _ = raw["jti"].(string)
	sum := sha256.Sum256([]byte(token))
	assert.Equal(t, http.MethodGet, claims.HTM)
	assert.Equal(t, s.APIBase()+"/v1/orgs/acme/registered-bots/ann/mail", claims.HTU)
	assert.Equal(t, base64.RawURLEncoding.EncodeToString(sum[:]), claims.ATH)
	assert.NotEmpty(t, claims.JTI)
	assert.Equal(t, exchange.Bound, jkt(t, head.JSONWebKey), "the proof is by the key the token is bound to")
}

func jkt(t *testing.T, key *jose.JSONWebKey) string {
	t.Helper()
	sum, err := key.Thumbprint(crypto.SHA256)
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(sum)
}

func TestBotAPI_AsksForTheTokenOnceForABotAndItsActions(t *testing.T) {
	s, res, _ := botSession(t)

	require.NoError(t, listMail(t, s, "iam:message.send"))
	require.NoError(t, listMail(t, s, "iam:message.send"))
	require.NoError(t, listMail(t, s, "iam:message.send", "iam:document.read"))

	require.Len(t, res.issuer.Exchanges, 2, "a call for other actions asks for a token of its own")
	assert.ElementsMatch(t, []string{"iam:document.read", "iam:message.send"}, res.issuer.Exchanges[1].Scope)
	proofs := map[string]bool{}
	for _, c := range res.seen() {
		proofs[c.DPoP] = true
	}
	assert.Len(t, proofs, 3, "every request carries a proof of its own")
}

func TestBotAPI_AsksAgainOnceTheTokenLapsesWithinThirtySeconds(t *testing.T) {
	s, res, clock := botSession(t)
	require.NoError(t, listMail(t, s, "iam:message.send"))

	*clock = clock.Add(9*time.Minute + 20*time.Second)
	require.NoError(t, listMail(t, s, "iam:message.send"))
	assert.Len(t, res.issuer.Exchanges, 1, "a token with more than thirty seconds left is kept")

	*clock = clock.Add(20 * time.Second)
	require.NoError(t, listMail(t, s, "iam:message.send"))
	assert.Len(t, res.issuer.Exchanges, 2, "a token that lapses within thirty seconds is asked for again before the call")
	assert.NotEqual(t, res.seen()[0].Authorization, res.seen()[2].Authorization)
}

func TestBotAPI_DropsATokenGaramAnswers401To(t *testing.T) {
	s, res, _ := botSession(t)
	require.NoError(t, listMail(t, s, "iam:message.send"))
	res.mu.Lock()
	res.status = http.StatusUnauthorized
	res.mu.Unlock()
	require.NoError(t, listMail(t, s, "iam:message.send"))
	res.mu.Lock()
	res.status = 0
	res.mu.Unlock()

	require.NoError(t, listMail(t, s, "iam:message.send"))

	assert.Len(t, res.issuer.Exchanges, 2, "the token that was refused is not presented again")
}

func TestBotAPI_RefusesACallThatNamesNoBotOrNoAction(t *testing.T) {
	s, res, _ := botSession(t)

	_, err := s.BotAPI(t.Context(), bot, nil)
	require.Error(t, err)
	_, err = s.BotAPI(t.Context(), "", []string{"iam:message.send"})
	require.Error(t, err)

	assert.Empty(t, res.issuer.Exchanges)
}

func TestBotAPI_RefusesATokenThatIsNotADPoPToken(t *testing.T) {
	s, res, _ := botSession(t)
	res.issuer.Exchanged = func(_ map[string]any, answer map[string]any) { answer["token_type"] = "Bearer" }

	err := listMail(t, s, "iam:message.send")

	require.Error(t, err)
	assert.Empty(t, res.seen(), "no request leaves with a token that is not bound")
}
