package session_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/session"
)

const errand = "0f1d6b1e-0000-4000-8000-000000000001"

func runKey(t *testing.T) *session.RunKey {
	t.Helper()
	k, err := session.NewRunKey()
	require.NoError(t, err)
	return k
}

func listAsErrand(t *testing.T, s *session.Session, k *session.RunKey, id string) error {
	t.Helper()
	api, err := s.ErrandAPI(t.Context(), bot, id, k, []string{"iam:document.read"})
	if err != nil {
		return err
	}
	_, err = api.ListRegisteredBotMailWithResponse(t.Context(), "acme", "ann", nil)
	return err
}

func TestErrandAPI_BindsATokenOfTheErrandToTheKeyTheRunWasTakenWith(t *testing.T) {
	s, res, _ := botSession(t)
	k := runKey(t)
	thumbprint, err := k.Thumbprint()
	require.NoError(t, err)

	require.NoError(t, listAsErrand(t, s, k, errand))
	require.NoError(t, listAsErrand(t, s, k, errand))

	require.Len(t, res.issuer.Exchanges, 1, "the run keeps its token")
	exchange := res.issuer.Exchanges[0]
	assert.Equal(t, errand, exchange.Errand)
	assert.Equal(t, bot, exchange.Bot)
	assert.Equal(t, s.APIBase(), exchange.Audience)
	assert.Equal(t, []string{"iam:document.read"}, exchange.Scope)
	assert.Equal(t, thumbprint, exchange.Bound)
	calls := res.seen()
	require.Len(t, calls, 2)
	assert.Contains(t, calls[0].Authorization, "DPoP ")
}

func TestErrandAPI_SharesNoTokenWithTheBotNorWithAnotherRun(t *testing.T) {
	s, res, _ := botSession(t)

	require.NoError(t, listMail(t, s, "iam:document.read"))
	require.NoError(t, listAsErrand(t, s, runKey(t), errand))
	require.NoError(t, listAsErrand(t, s, runKey(t), errand))

	require.Len(t, res.issuer.Exchanges, 3)
	assert.Empty(t, res.issuer.Exchanges[0].Errand)
	assert.NotEqual(t, res.issuer.Exchanges[1].Bound, res.issuer.Exchanges[2].Bound)
}

func TestErrandAPI_AsksAgainOnceTheTokenLapsesOrIsRefused(t *testing.T) {
	s, res, clock := botSession(t)
	k := runKey(t)
	require.NoError(t, listAsErrand(t, s, k, errand))

	*clock = clock.Add(9*time.Minute + 31*time.Second)
	require.NoError(t, listAsErrand(t, s, k, errand))
	require.Len(t, res.issuer.Exchanges, 2)

	res.status = http.StatusUnauthorized
	require.NoError(t, listAsErrand(t, s, k, errand))
	res.status = 0
	require.NoError(t, listAsErrand(t, s, k, errand))
	assert.Len(t, res.issuer.Exchanges, 3)
}

func TestErrandAPI_RefusesACallThatNamesNoErrandOrNoKey(t *testing.T) {
	s, res, _ := botSession(t)

	require.Error(t, listAsErrand(t, s, runKey(t), ""))
	require.Error(t, listAsErrand(t, s, nil, errand))
	assert.Empty(t, res.issuer.Exchanges)
}
