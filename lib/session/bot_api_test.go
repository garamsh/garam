package session_test

import (
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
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
	client *http.Client
	// afterExchange, where set, runs once an exchange has been answered
	// and before the answer reaches the client.
	afterExchange func()
}

func (r *resource) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if issuertest.Handles(req.URL.Path) || req.URL.Path == "/api/v1/auth/logout" {
		r.mu.Lock()
		after := r.afterExchange
		r.mu.Unlock()
		if after == nil {
			r.issuer.ServeHTTP(w, req)
			return
		}
		held := httptest.NewRecorder()
		before := len(r.issuer.Exchanges)
		r.issuer.ServeHTTP(held, req)
		if len(r.issuer.Exchanges) > before {
			r.mu.Lock()
			r.afterExchange = nil
			r.mu.Unlock()
			after()
		}
		for k, v := range held.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(held.Code)
		_, _ = w.Write(held.Body.Bytes())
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
	res.client = srv.Client()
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
	return listMailAs(t, s, bot, scope...)
}

func listMailAs(t *testing.T, s *session.Session, as string, scope ...string) error {
	t.Helper()
	api, err := s.BotAPI(t.Context(), as, "", scope)
	if err != nil {
		return err
	}
	_, err = api.ListRegisteredBotMailWithResponse(t.Context(), "acme", "ann", nil)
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

	_, err := s.BotAPI(t.Context(), bot, "", nil)
	require.Error(t, err)
	_, err = s.BotAPI(t.Context(), "", "", []string{"iam:message.send"})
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

func TestBotAPI_AsksNothingOfABotGaramRefusesAndOthersAreServed(t *testing.T) {
	s, res, _ := botSession(t)
	res.issuer.Refuses = func(b string) bool { return b == bot }

	err := listMail(t, s, "iam:message.send")
	require.Error(t, err, "a bot switched off or revoked gets no token")
	assert.Empty(t, res.seen(), "and no request leaves for it")

	require.NoError(t, listMailAs(t, s, "grn:acme/iam/bot/bob", "iam:message.send"), "control: another bot is served")
	require.Len(t, res.seen(), 1)

	res.issuer.Refuses = nil
	require.NoError(t, listMail(t, s, "iam:message.send"), "and the bot is served once garam serves it again")
}

func TestBotAPI_ForgetsTheTokensWhenTheSessionIsSignedOutAndAnotherSignsIn(t *testing.T) {
	s, res, _ := botSession(t)
	require.NoError(t, listMail(t, s, "iam:message.send"))

	_, err := s.Logout(t.Context())
	require.NoError(t, err)
	require.Error(t, listMail(t, s, "iam:message.send"), "signed out, the held token is not used")
	assert.Len(t, res.seen(), 1, "no second request left")

	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(res.client, a.URL)
	require.NoError(t, err)
	require.NoError(t, s.Complete(bounded(t), a))
	require.NoError(t, listMail(t, s, "iam:message.send"))

	require.Len(t, res.issuer.Exchanges, 2, "the next person's call asks for a token of its own")
	calls := res.seen()
	require.Len(t, calls, 2)
	assert.NotEqual(t, calls[0].Authorization, calls[1].Authorization)
	assert.NotEqual(t, res.issuer.Exchanges[0].Bound, res.issuer.Exchanges[1].Bound, "under a new proof key")
}

func TestBotAPI_KeepsNoTokenAnExchangeBeganBeforeSignOutAnswered(t *testing.T) {
	s, res, _ := botSession(t)
	res.mu.Lock()
	res.afterExchange = func() {
		_, err := s.Logout(t.Context())
		assert.NoError(t, err)
	}
	res.mu.Unlock()

	require.Error(t, listMail(t, s, "iam:message.send"))
	assert.Empty(t, res.seen(), "the old session's token is not put to use")

	_, err := s.BotAPI(t.Context(), bot, "", []string{"iam:message.send"})
	require.Error(t, err, "and none is held for the next call")
	assert.Len(t, res.issuer.Exchanges, 1, "signed out, nothing more is asked for")
}

func TestBotAPI_AsksOnceForCallsMadeAtTheSameTime(t *testing.T) {
	s, res, _ := botSession(t)

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.NoError(t, listMail(t, s, "iam:message.send"))
		}()
	}
	wg.Wait()

	assert.Len(t, res.issuer.Exchanges, 1)
	assert.Len(t, res.seen(), 8)
}

func TestBotAPI_KeepsTwoBotsApart(t *testing.T) {
	s, res, _ := botSession(t)
	other := "grn:acme/iam/bot/bob"

	require.NoError(t, listMail(t, s, "iam:message.send"))
	require.NoError(t, listMailAs(t, s, other, "iam:message.send"))
	require.NoError(t, listMail(t, s, "iam:message.send"))

	require.Len(t, res.issuer.Exchanges, 2, "each bot has a token of its own")
	assert.Equal(t, []string{bot, other}, []string{res.issuer.Exchanges[0].Bot, res.issuer.Exchanges[1].Bot})
	assert.NotEqual(t, res.issuer.Exchanges[0].Bound, res.issuer.Exchanges[1].Bound, "and a proof key of its own")
	calls := res.seen()
	require.Len(t, calls, 3)
	assert.NotEqual(t, calls[0].Authorization, calls[1].Authorization)
	assert.Equal(t, calls[0].Authorization, calls[2].Authorization, "the first bot's token is still its own")
}

func listMailIn(t *testing.T, s *session.Session, run string, scope ...string) error {
	t.Helper()
	api, err := s.BotAPI(t.Context(), bot, run, scope)
	if err != nil {
		return err
	}
	_, err = api.ListRegisteredBotMailWithResponse(t.Context(), "acme", "ann", nil)
	return err
}

func TestBotAPI_KeepsTheTokensOfEachRunApart(t *testing.T) {
	s, res, _ := botSession(t)

	require.NoError(t, listMailIn(t, s, "run-1", "iam:message.send"))
	require.NoError(t, listMailIn(t, s, "run-2", "iam:message.send"))
	require.NoError(t, listMail(t, s, "iam:message.send"))
	require.NoError(t, listMailIn(t, s, "run-1", "iam:message.send"))

	exchanges := res.issuer.Exchanges
	require.Len(t, exchanges, 3, "each run has a token of its own, and so has a call of none")
	assert.Equal(t, []string{"run-1", "run-2", ""}, []string{exchanges[0].Run, exchanges[1].Run, exchanges[2].Run})
	calls := res.seen()
	require.Len(t, calls, 4)
	assert.Equal(t, calls[0].Authorization, calls[3].Authorization, "the first run's token is still its own")
	assert.NotEqual(t, calls[0].Authorization, calls[1].Authorization)
	assert.NotEqual(t, calls[0].Authorization, calls[2].Authorization)
}

func TestForgetBotRun_DropsTheTokensOfThatRunAlone(t *testing.T) {
	s, res, _ := botSession(t)
	require.NoError(t, listMailIn(t, s, "run-1", "iam:message.send"))
	require.NoError(t, listMailIn(t, s, "run-12", "iam:message.send"))
	require.NoError(t, listMail(t, s, "iam:message.send"))

	s.ForgetBotRun(bot, "run-1")
	s.ForgetBotRun(bot, "")
	require.NoError(t, listMailIn(t, s, "run-12", "iam:message.send"))
	require.NoError(t, listMail(t, s, "iam:message.send"))
	require.Len(t, res.issuer.Exchanges, 3, "another run's token and that of none are kept")

	res.issuer.Over = func(run string) bool { return run == "run-1" }
	err := listMailIn(t, s, "run-1", "iam:message.send")

	var refused *session.ExchangeRefusal
	require.ErrorAs(t, err, &refused, "a run that is over is asked about again, and refused")
	assert.Equal(t, "bot.run_over", refused.Reason)
	assert.Len(t, res.seen(), 5, "no request leaves for it")
}
