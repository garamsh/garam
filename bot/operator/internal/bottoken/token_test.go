package bottoken_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
)

func TestServe_AnswersADelegatedTokenBoundToTheKeyThatSignedTheProof(t *testing.T) {
	s := start(t)
	p := newProcess(t)
	credential := s.api.credentialFor(t, watched, mira)

	asked := s.call(t, credential, "")
	require.Equal(t, http.StatusBadRequest, asked.status)
	assert.Equal(t, useNonce, asked.code())
	assert.Equal(t, s.url, asked.body["htu"], "the proof's htu is the connector's own URL")
	assert.NotEmpty(t, asked.nonce, "the connector answers the nonce itself")
	assert.Empty(t, s.mint.read(), "no proof was given, so garam is not asked")

	unnonced := s.call(t, credential, p.proof(t, s.url, ""))
	require.Equal(t, useNonce, unnonced.code(), "a proof without a nonce is asked for one")
	assert.Equal(t, asked.nonce, unnonced.nonce)
	assert.Empty(t, s.mint.read())

	proof := p.proof(t, s.url, asked.nonce)
	answered := s.call(t, credential, proof)
	require.Equal(t, http.StatusOK, answered.status, answered.body)
	token, _ := answered.body["access_token"].(string)
	assert.Equal(t, "DPoP", answered.body["token_type"])
	assert.EqualValues(t, 600, answered.body["expires_in"])
	assert.Equal(t, p.thumbprint(), s.mint.boundTo(token), "the token is bound to the process's key")

	assert.Equal(t, []exchange{{bot: "grn:acme/iam/bot/decl-mira", jkt: p.thumbprint(), audience: garamAudience,
		scope: []string{"iam:message.send"}}}, s.mint.read(),
		"garam is asked for the bot's token for its own audience and the scope of its routes, bound to the process's key")

	logs := s.logs.String()
	require.Contains(t, logs, "bot token answered", "the log was written")
	for name, secret := range map[string]string{"credential": credential, "proof": proof, "token": token} {
		assert.NotContains(t, logs, secret, "the %s is logged", name)
	}
}

func TestServe_NamesTheBotByTheGRNGaramDrewForIt(t *testing.T) {
	s := start(t)
	s.placeGRN(watched, mira, "decl-mira", "grn:acme/iam/bot/drawn-7")

	answered := s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t))

	require.Equal(t, http.StatusOK, answered.status, answered.body)
	exchanges := s.mint.read()
	require.NotEmpty(t, exchanges)
	assert.Empty(t, exchanges[len(exchanges)-1].run, "the process's own token is of no run")
	assert.Equal(t, "grn:acme/iam/bot/drawn-7", exchanges[len(exchanges)-1].bot,
		"the principal is the bot's GRN, not the declaration's id")
}

func TestServe_RefusesAProofThatDoesNotVerifyForThisCall(t *testing.T) {
	s := start(t)
	p := newProcess(t)
	nonce := s.nonce(t)
	stale := "AAAA" + nonce

	spent := p.proof(t, s.url, nonce)
	require.Equal(t, http.StatusOK, s.call(t, s.api.credentialFor(t, watched, mira), spent).status)
	for name, proof := range map[string]string{
		"a jti already taken":     spent,
		"another URL":             p.proof(t, "https://other.example/bot-token/v1alpha1/token", nonce),
		"a nonce it did not give": p.proof(t, s.url, stale),
		"no JWT at all":           "not-a-jwt",
	} {
		refused := s.call(t, s.api.credentialFor(t, watched, mira), proof)
		assert.Equal(t, http.StatusBadRequest, refused.status, name)
		if name == "a nonce it did not give" {
			assert.Equal(t, useNonce, refused.code(), name)
			assert.NotEmpty(t, refused.nonce, name)
			continue
		}
		assert.Equal(t, invalidProof, refused.code(), name)
	}
	assert.Len(t, s.mint.read(), 1, "a refused proof does not reach garam")
}

func TestServe_AnswersTheNonceItHolds(t *testing.T) {
	s := start(t)
	first := s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t))
	require.Equal(t, http.StatusOK, first.status, first.body)
	asked := len(s.mint.read())

	again := s.call(t, s.api.credentialFor(t, watched, mira), newProcess(t).proof(t, s.url, ""))

	assert.Equal(t, useNonce, again.code())
	assert.Equal(t, s.nonce(t), again.nonce, "the connector's current nonce is answered")
	assert.Len(t, s.mint.read(), asked, "garam is not asked for a nonce")
}

func TestServe_RefusesAGaramBotHeaderThatNamesAnotherBot(t *testing.T) {
	s := start(t)
	p := newProcess(t)
	htu := s.url
	require.Equal(t, http.StatusOK, s.obtain(t, s.api.credentialFor(t, watched, mira), p).status) // setup: a nonce is held
	credential := s.api.credentialFor(t, watched, mira)
	asked := len(s.mint.read())

	for _, named := range [][]string{{"another"}, {""}, {mira, mira}} {
		refused := s.call(t, credential, p.proof(t, htu, s.nonce(t)), named...)

		assert.Equal(t, http.StatusForbidden, refused.status, "%q: %v", named, refused.body)
		assert.Equal(t, "unknown_bot", refused.code(), "%q", named)
	}
	assert.Len(t, s.mint.read(), asked, "a refused request does not reach garam")

	// Control: the same credential, unspent by the refusals, obtains a token naming its own Bot.
	answered := s.call(t, credential, p.proof(t, htu, s.nonce(t)), mira)
	assert.Equal(t, http.StatusOK, answered.status, answered.body)
}

func TestServe_RefusesASpentCredentialWhateverKeySignsItsProof(t *testing.T) {
	s := start(t)
	credential := s.api.credentialFor(t, watched, mira)
	require.Equal(t, http.StatusOK, s.obtain(t, credential, newProcess(t)).status)

	other := newProcess(t)
	replayed := s.call(t, credential, other.proof(t, s.url, s.nonce(t)))
	assert.Equal(t, http.StatusUnauthorized, replayed.status)
	assert.Equal(t, "invalid_credential", replayed.code())

	// Control: a fresh credential of the same ServiceAccount, with the same other key, obtains a token.
	fresh := s.call(t, s.api.credentialFor(t, watched, mira), other.proof(t, s.url, s.nonce(t)))
	require.Equal(t, http.StatusOK, fresh.status, fresh.body)
	token, _ := fresh.body["access_token"].(string)
	assert.Equal(t, other.thumbprint(), s.mint.boundTo(token))
}

func TestServe_ACredentialTakenBeforeItsUseObtainsOneTokenBoundToTheTakersKeyAlone(t *testing.T) {
	s := start(t)
	credential := s.api.credentialFor(t, watched, mira)
	taker, rightful := newProcess(t), newProcess(t)

	taken := s.obtain(t, credential, taker)
	require.Equal(t, http.StatusOK, taken.status, taken.body)
	token, _ := taken.body["access_token"].(string)
	assert.Equal(t, taker.thumbprint(), s.mint.boundTo(token), "the taker's token is bound to the taker's key")
	assert.NotEqual(t, rightful.thumbprint(), s.mint.boundTo(token), "the rightful process's key is not reached")

	refused := s.call(t, credential, rightful.proof(t, s.url, s.nonce(t)))
	assert.Equal(t, http.StatusUnauthorized, refused.status, "the rightful process's request is refused, which shows the theft")
}

func TestServe_AnswersOneTokenForACredentialSentTwiceAtOnce(t *testing.T) {
	s := start(t)
	require.Equal(t, http.StatusOK, s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t)).status)
	s.mint.set(nil, 200*time.Millisecond)
	credential := s.api.credentialFor(t, watched, mira)

	statuses := make([]int, 2)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() {
			p := newProcess(t)
			statuses[i] = s.call(t, credential, p.proof(t, s.url, s.nonce(t))).status
		})
	}
	wg.Wait()

	assert.ElementsMatch(t, []int{http.StatusOK, http.StatusUnauthorized}, statuses)
}

func TestServe_RefusesACredentialThatDoesNotVerify(t *testing.T) {
	s := start(t)
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	subject := "system:serviceaccount:" + watched + ":mira"
	tests := []struct {
		name       string
		credential string
	}{
		{name: "missing", credential: ""},
		{name: "not a JWT", credential: "garbage"},
		{name: "signed by another key", credential: s.api.sign(t, credential{subject: subject, key: otherKey})},
		{name: "of another issuer", credential: s.api.sign(t, credential{subject: subject, issuer: "https://elsewhere"})},
		{name: "for another audience", credential: s.api.sign(t, credential{subject: subject, audience: "https://kubernetes.default.svc"})},
		{name: "for its audience and another", credential: s.api.sign(t, credential{subject: subject,
			audience: bottoken.DefaultAudience + ",garam-workspace"})},
		{name: "for another audience and its own", credential: s.api.sign(t, credential{subject: subject,
			audience: "garam-workspace," + bottoken.DefaultAudience})},
		{name: "expired", credential: s.api.sign(t, credential{subject: subject, expiry: time.Now().Add(-time.Minute)})},
		{name: "naming no ServiceAccount", credential: s.api.sign(t, credential{subject: "system:node:worker-1"})},
		{name: "living longer than an hour", credential: s.api.sign(t, credential{subject: subject,
			expiry: time.Now().Add(61 * time.Minute)})},
		{name: "issued before the server started", credential: s.api.sign(t, credential{subject: subject,
			issuedAt: time.Now().Add(-2 * time.Minute)})},
		{name: "bound to nothing", credential: s.api.sign(t, credential{subject: subject, unbound: true})},
		{name: "bound to no Pod", credential: s.api.sign(t, credential{subject: subject, bound: &kubernetesIO{
			Namespace: watched, ServiceAccount: named{Name: mira}}})},
		{name: "bound in another namespace", credential: s.api.sign(t, credential{subject: subject, bound: &kubernetesIO{
			Namespace: otherTeam, Pod: &named{Name: workloadPod(mira), UID: podUID(mira)}, ServiceAccount: named{Name: mira}}})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refused := s.call(t, tt.credential, "")
			assert.Equal(t, http.StatusUnauthorized, refused.status)
			assert.Equal(t, "invalid_credential", refused.code())
		})
	}
	// Control: the same ServiceAccount's credential, signed as the API server signs, is taken.
	accepted := s.call(t, s.api.sign(t, credential{subject: subject}), "")
	assert.Equal(t, useNonce, accepted.code())
	assert.Empty(t, s.mint.read(), "garam is asked for no refused credential")
}

func TestServe_RefusesABotTheConnectorDidNotApply(t *testing.T) {
	s := start(t)
	// Each has its Pod, but none is a Bot the connector applied from a declaration it holds: a Bot
	// another writer made, cluster-owned or marked as garam's; an orphan a move left; a Bot in a
	// namespace not watched.
	s.place(watched, "local", "decl-local")
	s.bots.set(bottoken.Bot{Namespace: watched, Name: "local"}, bottoken.Applied{}, false)
	s.place("unwatched", mira, "decl-unwatched")
	tests := []struct {
		name, namespace, bot string
	}{
		{name: "not applied by the connector", namespace: watched, bot: "local"},
		{name: "of another namespace", namespace: otherTeam, bot: mira},
		{name: "in a namespace not watched", namespace: "unwatched", bot: mira},
		{name: "absent", namespace: watched, bot: "nobody"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refused := s.obtain(t, s.api.credentialFor(t, tt.namespace, tt.bot), newProcess(t))
			assert.Equal(t, http.StatusForbidden, refused.status)
			assert.Equal(t, "unknown_bot", refused.code())
		})
	}
	assert.Empty(t, s.mint.read(), "garam is asked for no unknown bot")
	// Control: the Bot the connector applied, in the same namespace, obtains a token.
	assert.Equal(t, http.StatusOK, s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t)).status)

	// The connector no longer holds mira's declaration, a tombstone or a move.
	s.bots.set(bottoken.Bot{Namespace: watched, Name: mira}, bottoken.Applied{}, false)
	refused := s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t))
	assert.Equal(t, "unknown_bot", refused.code(), "a Bot whose declaration is no longer held")
}

func TestServe_RefusesACredentialWhosePodIsNotTheBotsWorkload(t *testing.T) {
	tests := []struct {
		name string
		pod  *bottoken.Pod
	}{
		{name: "the Pod is gone"},
		{name: "another Pod of the same name", pod: &bottoken.Pod{UID: "pod-uid-new", ServiceAccount: mira, BotUID: botUID(mira)}},
		{name: "under another ServiceAccount", pod: &bottoken.Pod{UID: podUID(mira), ServiceAccount: "default", BotUID: botUID(mira)}},
		{name: "of no Bot's StatefulSet", pod: &bottoken.Pod{UID: podUID(mira), ServiceAccount: mira}},
		// Another writer deleted the Bot the connector made and made one of the same name, marker and
		// spec, whose StatefulSet runs this Pod.
		{name: "of a Bot made in the place of the connector's", pod: &bottoken.Pod{UID: podUID(mira), ServiceAccount: mira,
			BotUID: "bot-uid-other"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := start(t)
			require.Equal(t, http.StatusOK, s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t)).status,
				"control: the credential of the Bot's own Pod obtains a token")
			if tt.pod == nil {
				s.pods.set(watched, workloadPod(mira), bottoken.Pod{}, false)
			} else {
				s.pods.set(watched, workloadPod(mira), *tt.pod, true)
			}
			exchanges := len(s.mint.read())

			refused := s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t))

			assert.Equal(t, http.StatusUnauthorized, refused.status)
			assert.Equal(t, "invalid_credential", refused.code())
			assert.Len(t, s.mint.read(), exchanges, "garam is asked nothing for it")
		})
	}
}

func TestServe_RefusesACredentialBoundToASecret(t *testing.T) {
	s := start(t)
	// Even where a Pod of the Secret's name and UID runs the Bot, a token bound to a Secret is no Pod's.
	s.pods.set(watched, "mira-machine", bottoken.Pod{UID: "secret-mira", ServiceAccount: mira, BotUID: botUID(mira)}, true)
	exchanges := len(s.mint.read())
	raw := s.api.sign(t, credential{subject: "system:serviceaccount:" + watched + ":" + mira, bound: &kubernetesIO{
		Namespace: watched, Secret: &named{Name: "mira-machine", UID: "secret-mira"},
		ServiceAccount: named{Name: mira, UID: "sa-uid-" + mira},
	}})

	refused := s.obtain(t, raw, newProcess(t))

	assert.Equal(t, http.StatusUnauthorized, refused.status)
	assert.Equal(t, "invalid_credential", refused.code())
	assert.Len(t, s.mint.read(), exchanges, "garam is asked nothing for it")
}

func TestServe_LimitsEachBotsExchangesAloneBeforeGaram(t *testing.T) {
	s := start(t)
	s.place(watched, "nova", "decl-nova")
	p := newProcess(t)
	s.mint.set(&machinetoken.DelegationError{Status: http.StatusForbidden, Code: "access_denied"}, 0)
	credential := s.api.credentialFor(t, watched, mira)

	// mira's process sends proof after refused proof; each reaches garam until mira's limit is spent.
	answered := make([]int, 0, 6)
	for range 6 {
		answered = append(answered, s.call(t, credential, p.proof(t, s.url, s.nonce(t))).status)
	}
	limited := s.call(t, credential, p.proof(t, s.url, s.nonce(t)))

	assert.Equal(t, []int{403, 403, 403, 403, 403, 429}, answered)
	assert.Equal(t, http.StatusTooManyRequests, limited.status)
	assert.Equal(t, unavailable, limited.code())
	assert.NotEmpty(t, limited.retryAfter)
	assert.Len(t, s.mint.read(), 5, "the limited calls reach no garam")
	s.mint.set(nil, 0)
	assert.Equal(t, http.StatusOK, s.obtain(t, s.api.credentialFor(t, watched, "nova"), newProcess(t)).status,
		"another Bot's calls are not limited by mira's")
}

func TestServe_AnswersGaramsRefusalsAndSpendsNoCredentialOnThem(t *testing.T) {
	tests := []struct {
		name   string
		fail   error
		status int
		code   string
	}{
		{name: "bot not placed", status: http.StatusForbidden, code: "refused",
			fail: &machinetoken.DelegationError{Status: http.StatusBadRequest, Code: "invalid_request"}},
		{name: "403", status: http.StatusForbidden, code: "refused",
			fail: &machinetoken.DelegationError{Status: http.StatusForbidden, Code: "access_denied"}},
		{name: "the instance's token refused", status: http.StatusServiceUnavailable, code: unavailable,
			fail: &machinetoken.DelegationError{Status: http.StatusUnauthorized, Code: "invalid_token"}},
		{name: "limited by garam", status: http.StatusTooManyRequests, code: unavailable,
			fail: &machinetoken.DelegationError{Status: http.StatusTooManyRequests}},
		{name: "failing", status: http.StatusServiceUnavailable, code: unavailable,
			fail: &machinetoken.DelegationError{Status: http.StatusInternalServerError}},
		{name: "the instance's token not held", status: http.StatusServiceUnavailable, code: unavailable,
			fail: &machinetoken.DelegationError{Err: errors.New("no garam token is held")}},
		{name: "an answer that is not the exchange asked for", status: http.StatusServiceUnavailable, code: unavailable,
			fail: &machinetoken.DelegationError{Err: errors.New("garam's token is not bound to the key the request carried")}},
		{name: "a failure that is no DelegationError", status: http.StatusServiceUnavailable, code: unavailable,
			fail: errors.New("broken")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := start(t)
			p := newProcess(t)
			credential := s.api.credentialFor(t, watched, mira)
			s.mint.set(tt.fail, 0)

			refused := s.call(t, credential, p.proof(t, s.url, s.nonce(t)))
			assert.Equal(t, tt.status, refused.status)
			assert.Equal(t, tt.code, refused.code())

			s.mint.set(nil, 0)
			again := s.call(t, credential, p.proof(t, s.url, s.nonce(t)))
			assert.Equal(t, http.StatusOK, again.status, "the credential was not spent by the refusal")
		})
	}
}

func TestServe_AnswersATokenOfTheLifetimeGaramGave(t *testing.T) {
	s := start(t)
	answered := s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t))
	require.Equal(t, http.StatusOK, answered.status, answered.body)
	assert.EqualValues(t, 600, answered.body["expires_in"], "garam's lifetime, which is no more than 10 minutes")
}

func TestServe_AnswersUnavailableToAPanic(t *testing.T) {
	s := start(t, func(c *bottoken.Config) { c.Pods = panicking{} })

	refused := s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t))

	assert.Equal(t, http.StatusServiceUnavailable, refused.status)
	assert.Equal(t, unavailable, refused.code(), "an interface 6 code (T-3)")
}

type panicking struct{}

func (panicking) Pod(context.Context, string, string) (bottoken.Pod, bool, error) { panic("a bug") }

func TestServe_NamesItsOwnURLAsTheProofsHTU(t *testing.T) {
	s := start(t)

	asked := s.call(t, s.api.credentialFor(t, watched, mira), "")

	assert.Equal(t, s.url, asked.body["htu"], "the URL the process reached the connector at, not garam's")
}

func TestServe_NamesAHostItsCertificateIsIssuedForAndNeverTheHostHeaderAsHTU(t *testing.T) {
	s := start(t)
	request, err := http.NewRequest(http.MethodPost, s.url, nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+s.api.credentialFor(t, watched, mira))
	request.Host = "evil.example:4443"

	response, err := s.client.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	var body map[string]any
	require.NoError(t, json.NewDecoder(response.Body).Decode(&body))

	assert.Equal(t, "https://"+connectorHost+":4443"+bottoken.Path, body["htu"],
		"a Host that names none of the connector's names is answered the connector's own")
}

func TestServe_RelaysGaramsRetryAfterAsItWasSent(t *testing.T) {
	s := start(t)
	s.mint.set(&machinetoken.DelegationError{Status: http.StatusTooManyRequests, RetryAfter: "42"}, 0)

	limited := s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t))

	assert.Equal(t, http.StatusTooManyRequests, limited.status)
	assert.Equal(t, "42", limited.retryAfter)
}

func TestServe_ReadsTheAPIServersKeysOnceForCredentialsArrivingAtOnce(t *testing.T) {
	counted := &countingKeys{}
	s := start(t, func(c *bottoken.Config) {
		counted.keys = c.Keys
		c.Keys = counted
	})
	credentials := make([]string, 8)
	for i := range credentials {
		credentials[i] = s.api.credentialFor(t, watched, mira)
	}

	var wg sync.WaitGroup
	for _, credential := range credentials {
		wg.Go(func() { s.call(t, credential, "") })
	}
	wg.Wait()

	assert.Equal(t, int32(1), counted.reads.Load(), "one read serves every credential that waited on it")
}

// countingKeys counts the reads of the API server's keys, each taking a while.
type countingKeys struct {
	keys  bottoken.Keys
	reads atomic.Int32
}

func (c *countingKeys) Keys(ctx context.Context) (bottoken.Issuer, error) {
	c.reads.Add(1)
	time.Sleep(100 * time.Millisecond)
	return c.keys.Keys(ctx)
}

func TestServe_RefusesAnAuthorizationWithoutTheBearerScheme(t *testing.T) {
	s := start(t)
	request, err := http.NewRequest(http.MethodPost, s.url, nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", s.api.credentialFor(t, watched, mira))

	response, err := s.client.Do(request)
	require.NoError(t, err)
	_ = response.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
}

func TestServe_AnswersEveryOtherPathFromBesideAndInterface6sOwnAlone(t *testing.T) {
	s := start(t, func(c *bottoken.Config) {
		c.Beside = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Beside", r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
		})
	})
	base := strings.TrimSuffix(s.url, bottoken.Path)

	response, err := s.client.Get(base + "/v1alpha1/workspaces/main")
	require.NoError(t, err)
	_ = response.Body.Close()
	assert.Equal(t, http.StatusTeapot, response.StatusCode)
	assert.Equal(t, "/v1alpha1/workspaces/main", response.Header.Get("X-Beside"))

	// Control: interface 6's path is still interface 6's.
	answered := s.obtain(t, s.api.credentialFor(t, watched, mira), newProcess(t))
	assert.Equal(t, http.StatusOK, answered.status)
}

func TestServe_AnswersUnknownBotToEveryCallWhileGaramIsOff(t *testing.T) {
	garamOff := func(c *bottoken.Config) {
		c.Delegation = nil
		c.Beside = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}
	// Control: with garam on, the Bot the connector applied obtains a token.
	on := start(t)
	require.Equal(t, http.StatusOK, on.obtain(t, on.api.credentialFor(t, watched, mira), newProcess(t)).status)

	s := start(t, garamOff)
	for name, credential := range map[string]string{
		"an applied Bot's credential":       s.api.credentialFor(t, watched, mira),
		"a credential that does not verify": "not-a-credential",
	} {
		t.Run(name, func(t *testing.T) {
			refused := s.obtain(t, credential, newProcess(t))
			assert.Equal(t, http.StatusForbidden, refused.status)
			assert.Equal(t, "unknown_bot", refused.code())
		})
	}
	assert.Empty(t, s.mint.read(), "garam is asked nothing")
	response, err := s.client.Get(strings.TrimSuffix(s.url, bottoken.Path) + "/v1alpha1/workspaces/main")
	require.NoError(t, err)
	_ = response.Body.Close()
	assert.Equal(t, http.StatusTeapot, response.StatusCode, "interface 7 is still served beside it")
}

func TestServe_RefusesAProofThatBreaksTheRulesOfItsForm(t *testing.T) {
	s := start(t)
	p := newProcess(t)
	other := newProcess(t)
	tests := map[string]func(header, claims map[string]any){
		"a method other than POST": func(_, claims map[string]any) { claims["htm"] = "GET" },
		"an iat in the future":     func(_, claims map[string]any) { claims["iat"] = time.Now().Add(5 * time.Minute).Unix() },
		"an iat in the past":       func(_, claims map[string]any) { claims["iat"] = time.Now().Add(-5 * time.Minute).Unix() },
		"no iat":                   func(_, claims map[string]any) { delete(claims, "iat") },
		"a typ that is not dpop+jwt": func(header, _ map[string]any) {
			header["typ"] = "JWT"
		},
		"no typ":                  func(header, _ map[string]any) { delete(header, "typ") },
		"an alg other than ES256": func(header, _ map[string]any) { header["alg"] = "RS256" },
		"the alg none":            func(header, _ map[string]any) { header["alg"] = "none" },
		"no jwk":                  func(header, _ map[string]any) { delete(header, "jwk") },
		"a jwk that holds a private key": func(header, _ map[string]any) {
			header["jwk"].(map[string]any)["d"] = "AAAA"
		},
		"a jwk of another key than the signer's": func(header, _ map[string]any) {
			header["jwk"] = publicJWKOf(t, other)
		},
		"an empty jti": func(_, claims map[string]any) { claims["jti"] = "" },
		"no jti":       func(_, claims map[string]any) { delete(claims, "jti") },
	}
	for name, edit := range tests {
		t.Run(name, func(t *testing.T) {
			credential := s.api.credentialFor(t, watched, mira)
			refused := s.call(t, credential, p.forged(t, s.url, s.nonce(t), edit))
			assert.Equal(t, http.StatusBadRequest, refused.status, refused.body)
			assert.Equal(t, invalidProof, refused.code())
		})
	}
	assert.Empty(t, s.mint.read(), "a refused proof reaches no garam")

	t.Run("a signature that does not match", func(t *testing.T) {
		good := p.proof(t, s.url, s.nonce(t))
		parts := strings.Split(good, ".")
		forged := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(make([]byte, 64))
		refused := s.call(t, s.api.credentialFor(t, watched, mira), forged)
		assert.Equal(t, http.StatusBadRequest, refused.status)
		assert.Equal(t, invalidProof, refused.code())
	})
	t.Run("two DPoP headers", func(t *testing.T) {
		nonce := s.nonce(t)
		refused := s.callProofs(t, s.api.credentialFor(t, watched, mira), p.proof(t, s.url, nonce), p.proof(t, s.url, nonce))
		assert.Equal(t, http.StatusBadRequest, refused.status)
		assert.Equal(t, invalidProof, refused.code())
	})
	assert.Empty(t, s.mint.read(), "a refused proof reaches no garam")
}

// publicJWKOf is the public JWK of p's key, as a proof's header carries it.
func publicJWKOf(t *testing.T, p process) map[string]any {
	t.Helper()
	encoded, err := (&jose.JSONWebKey{Key: &p.key.PublicKey}).MarshalJSON()
	require.NoError(t, err)
	var jwk map[string]any
	require.NoError(t, json.Unmarshal(encoded, &jwk))
	return jwk
}

func TestServe_ServesTheKeyItObtainedATokenForAgainWhileTheCredentialLives(t *testing.T) {
	s := start(t)
	credential := s.api.credentialFor(t, watched, mira)
	process := newProcess(t)

	first := s.obtain(t, credential, process)
	require.Equal(t, http.StatusOK, first.status, first.body)
	// The process renews before the token it holds expires, with the credential the place keeps fresh.
	second := s.obtain(t, credential, process)
	require.Equal(t, http.StatusOK, second.status, second.body)

	token, _ := second.body["access_token"].(string)
	assert.Equal(t, process.thumbprint(), s.mint.boundTo(token))
	other := s.call(t, credential, newProcess(t).proof(t, s.url, s.nonce(t)))
	assert.Equal(t, http.StatusUnauthorized, other.status, "another key is refused while the credential lives")
	assert.Equal(t, "invalid_credential", other.code())
	again := s.obtain(t, credential, process)
	assert.Equal(t, http.StatusOK, again.status, "a refused key does not unpin the first")
}

func TestServe_ARestartedContainerPinsAKeyOfItsOwnAndAReadCredentialServesIt(t *testing.T) {
	s := start(t)
	s.place(watched, mira, "decl-mira")
	running := func(container string, restarts int32) {
		s.pods.set(watched, workloadPod(mira), bottoken.Pod{UID: podUID(mira), ServiceAccount: mira,
			BotUID: botUID(mira), Container: container, Restarts: restarts}, true)
	}
	running("containerd://one", 0)
	credential := s.api.credentialFor(t, watched, mira)
	before := newProcess(t)
	require.Equal(t, http.StatusOK, s.obtain(t, credential, before).status)

	// The container restarts in the same Pod: its process makes a new key, and the Pod's credential file is
	// the same until the kubelet renews it.
	running("containerd://two", 1)
	after := newProcess(t)
	restarted := s.obtain(t, credential, after)
	require.Equal(t, http.StatusOK, restarted.status, restarted.body)
	token, _ := restarted.body["access_token"].(string)
	assert.Equal(t, after.thumbprint(), s.mint.boundTo(token))

	// A credential read from before the restart cannot take the new process's pin back.
	assert.Equal(t, http.StatusUnauthorized, s.call(t, credential, before.proof(t, s.url, s.nonce(t))).status)

	// Nor can another key take it by the earlier container's ID, read late.
	running("containerd://one", 0)
	assert.Equal(t, http.StatusUnauthorized, s.call(t, credential, before.proof(t, s.url, s.nonce(t))).status)
	assert.Equal(t, http.StatusOK, s.obtain(t, credential, after).status, "the later container's key is served")
	running("containerd://two", 1)
	assert.Equal(t, http.StatusUnauthorized, s.call(t, credential, before.proof(t, s.url, s.nonce(t))).status)

	// The kubelet's next credential is bound to the new key's process as the first does.
	renewed := s.api.credentialFor(t, watched, mira)
	assert.Equal(t, http.StatusOK, s.obtain(t, renewed, after).status)
}

// A runtime container that is not running, as while it restarts, names no container: a credential read
// out of the workspace then neither takes another key's token nor overwrites its pin (CRED-3).
func TestServe_AContainerThatIsNotRunningDoesNotReleaseThePin(t *testing.T) {
	s := start(t)
	s.place(watched, mira, "decl-mira")
	pod := func(container string) {
		s.pods.set(watched, workloadPod(mira),
			bottoken.Pod{UID: podUID(mira), ServiceAccount: mira, BotUID: botUID(mira), Container: container}, true)
	}
	pod("containerd://one")
	credential := s.api.credentialFor(t, watched, mira)
	process, thief := newProcess(t), newProcess(t)
	require.Equal(t, http.StatusOK, s.obtain(t, credential, process).status)

	pod("")
	refused := s.call(t, credential, thief.proof(t, s.url, s.nonce(t)))
	assert.Equal(t, http.StatusUnauthorized, refused.status, "no container does not unpin the key")
	assert.Equal(t, http.StatusOK, s.obtain(t, credential, process).status, "the process's own key is served")

	pod("containerd://one")
	assert.Equal(t, http.StatusUnauthorized, s.call(t, credential, thief.proof(t, s.url, s.nonce(t))).status,
		"the pin the empty answer did not overwrite still holds in its own container")
	assert.Equal(t, http.StatusOK, s.obtain(t, credential, process).status)
}

// A pin made while no container was known is adopted into the first container the same key is seen in,
// and holds against another key there.
func TestServe_APinMadeWithNoContainerAdoptsTheFirstOneItsKeyIsSeenIn(t *testing.T) {
	s := start(t)
	s.place(watched, mira, "decl-mira")
	pod := func(container string, restarts int32) {
		s.pods.set(watched, workloadPod(mira), bottoken.Pod{UID: podUID(mira), ServiceAccount: mira,
			BotUID: botUID(mira), Container: container, Restarts: restarts}, true)
	}
	pod("", 0)
	credential := s.api.credentialFor(t, watched, mira)
	process, thief := newProcess(t), newProcess(t)
	require.Equal(t, http.StatusOK, s.obtain(t, credential, process).status)
	assert.Equal(t, http.StatusUnauthorized, s.call(t, credential, thief.proof(t, s.url, s.nonce(t))).status,
		"a pin with no container holds against another key")

	pod("containerd://one", 0)
	assert.Equal(t, http.StatusUnauthorized, s.call(t, credential, thief.proof(t, s.url, s.nonce(t))).status,
		"another key does not take the pin by a container ID appearing")
	require.Equal(t, http.StatusOK, s.obtain(t, credential, process).status, "the same key adopts the ID")
	assert.Equal(t, http.StatusUnauthorized, s.call(t, credential, thief.proof(t, s.url, s.nonce(t))).status)

	pod("containerd://two", 1)
	assert.Equal(t, http.StatusOK, s.obtain(t, credential, thief).status, "a restart, which an ID other than the adopted one says")
}

func TestServe_RefusesTheCredentialOfAPodBeingDeleted(t *testing.T) {
	s := start(t)
	s.place(watched, mira, "decl-mira")
	pod := func(deleting bool) {
		s.pods.set(watched, workloadPod(mira), bottoken.Pod{UID: podUID(mira), ServiceAccount: mira,
			BotUID: botUID(mira), Container: "containerd://one", Deleting: deleting}, true)
	}
	pod(false)
	credential := s.api.credentialFor(t, watched, mira)
	require.Equal(t, http.StatusOK, s.obtain(t, credential, newProcess(t)).status, "control: the Pod running")

	proof := newProcess(t).proof(t, s.url, s.nonce(t))
	pod(true)
	refused := s.call(t, credential, proof)
	assert.Equal(t, http.StatusUnauthorized, refused.status)
	assert.Equal(t, "invalid_credential", refused.code())
}

// A restart of a connector that keeps no pins forgets them, so a credential read before it is refused rather than
// taken by a second key, and the kubelet's next credential, which the same process presents under its own
// key, is served again: the token is unavailable between the two.
func TestServe_AfterTheConnectorRestartsTheOldCredentialIsRefusedAndTheKubeletsNewOneRecovers(t *testing.T) {
	s := start(t)
	old := s.api.credentialFor(t, watched, mira)
	process := newProcess(t)
	require.Equal(t, http.StatusOK, s.obtain(t, old, process).status)

	later := time.Now().Add(5 * time.Second)
	restarted := s.restart(t, func(cfg *bottoken.Config) { cfg.Now = func() time.Time { return later } })

	refused := restarted.call(t, old, "")
	assert.Equal(t, http.StatusUnauthorized, refused.status, "a credential issued before the restart is refused")
	assert.Equal(t, "invalid_credential", refused.code())

	renewed := s.api.sign(t, credential{subject: "system:serviceaccount:" + watched + ":" + mira, issuedAt: later})
	recovered := restarted.obtain(t, renewed, process)
	require.Equal(t, http.StatusOK, recovered.status, recovered.body)
	token, _ := recovered.body["access_token"].(string)
	assert.Equal(t, process.thumbprint(), restarted.mint.boundTo(token), "the process's own key obtains again")
}
