package bottoken_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"testing"

	v1alpha1 "github.com/garamsh/garam/bot/api/bot-token/v1alpha1"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/bottoken"
)

func proof(t *testing.T, carried string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.ES256, Key: key},
		(&jose.SignerOptions{EmbedJWK: true}).WithType("dpop+jwt"))
	require.NoError(t, err)
	raw, err := jwt.Signed(signer).Claims(map[string]any{
		"nonce": carried, "jti": rand.Text()}).Serialize()
	require.NoError(t, err)
	return raw
}

type answer struct {
	status int
	body   v1alpha1.ErrorBody
	token  v1alpha1.Token
}

// call makes the one call as a host's part for bot.
func (s *server) call(t *testing.T, credential, signed, bot string) answer {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost,
		s.url+v1alpha1.TokenPath, nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+credential)
	request.Header.Set(v1alpha1.HeaderProof, signed)
	request.Header.Set(v1alpha1.HeaderBot, bot)
	response, err := s.http.Do(request)
	require.NoError(t, err)
	defer func() { assert.NoError(t, response.Body.Close()) }()
	var a answer
	a.status = response.StatusCode
	if a.status == http.StatusOK {
		require.NoError(t, json.NewDecoder(response.Body).Decode(&a.token))
		return a
	}
	require.NoError(t, json.NewDecoder(response.Body).Decode(&a.body))
	return a
}

// hosted places a garam-owned bot on a host and answers a credential
// of it.
func (s *server) hosted(t *testing.T) string {
	t.Helper()
	s.place.bot("default", "mira", "garam")
	s.place.host("host-1", "default", "mira")
	credential, err := s.place.credential("host-1", issued{})
	require.NoError(t, err)
	return credential
}

func TestAHostsBotObtainsAToken(t *testing.T) {
	s := newServer(t)
	credential := s.hosted(t)
	signed := proof(t, nonce)

	got := s.call(t, credential, signed, "mira")

	require.Equal(t, http.StatusOK, got.status, got.body)
	assert.Equal(t, v1alpha1.TokenTypeDPoP, got.token.TokenType)
	assert.Equal(t, []string{"grn:acme/iam/bot/d-default-mira"},
		s.garam.subjects)
	assert.Equal(t, []string{signed}, s.garam.proofs, "unchanged")
	logged := s.log.String()
	assert.Contains(t, logged, "bot token answered")
	for _, secret := range []string{got.token.AccessToken, credential,
		signed, "actor-0"} {
		assert.NotContains(t, logged, secret)
	}
}

func TestRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		answer func(http.ResponseWriter)
		proof  string
		bot    string
		status int
		code   v1alpha1.Code
		asked  int
	}{
		"a proof garam refuses": {proof: "not.a.proof", bot: "mira",
			status: 400, code: v1alpha1.CodeInvalidDPoPProof, asked: 1},
		"an unknown bot": {bot: "nobody",
			status: 403, code: v1alpha1.CodeUnknownBot},
		"garam refuses the bot": {bot: "mira",
			answer: refusal(400, "invalid_request"),
			status: 403, code: v1alpha1.CodeRefused, asked: 1},
		"garam limits": {bot: "mira",
			answer: refusal(429, "temporarily_unavailable"),
			status: 429, code: v1alpha1.CodeTemporarilyUnavailable, asked: 1},
		"garam fails": {bot: "mira", answer: refusal(500, "server_error"),
			status: 503, code: v1alpha1.CodeTemporarilyUnavailable, asked: 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			credential := s.hosted(t)
			s.garam.answer = tc.answer
			signed := tc.proof
			if signed == "" {
				signed = proof(t, nonce)
			}

			got := s.call(t, credential, signed, tc.bot)

			assert.Equal(t, tc.status, got.status)
			assert.Equal(t, tc.code, got.body.Error)
			assert.Len(t, s.garam.exchanges, tc.asked)
		})
	}
}

// garam's 401 to the connector's own token is met by one retry with a
// fresh one (BOT-2).
func TestActorRefusedOnceIsRetried(t *testing.T) {
	s := newServer(t)
	credential := s.hosted(t)
	s.garam.refuseActors = 1
	signed := proof(t, nonce)

	got := s.call(t, credential, signed, "mira")

	require.Equal(t, http.StatusOK, got.status, got.body)
	assert.Equal(t, []string{"actor-0", "actor-1"}, s.garam.exchanges)
	assert.Equal(t, []string{signed, signed}, s.garam.proofs)
	assert.Equal(t, []string{"actor-0"}, s.own.invalidated)
}

func TestActorRefusedTwiceIsUnavailable(t *testing.T) {
	s := newServer(t)
	credential := s.hosted(t)
	s.garam.refuseActors = 2

	got := s.call(t, credential, proof(t, nonce), "mira")

	assert.Equal(t, http.StatusServiceUnavailable, got.status)
	assert.Len(t, s.garam.exchanges, 2)
	// The credential obtained nothing, so it is not spent.
	assert.Equal(t, http.StatusOK,
		s.call(t, credential, proof(t, nonce), "mira").status)
}

func TestBotGRN(t *testing.T) {
	got, err := bottoken.BotGRN("grn:acme/iam/cluster/pc-1", "d1")
	require.NoError(t, err)
	assert.Equal(t, "grn:acme/iam/bot/d1", got)
	for _, bad := range []string{"", "acme/iam/x", "grn:/iam/x", "grn:a/b"} {
		_, err := bottoken.BotGRN(bad, "d1")
		assert.Error(t, err, bad)
	}
}
