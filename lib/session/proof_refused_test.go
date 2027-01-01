package session_test

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// lateProofs holds the next late token requests back past the issuer's
// window, as a PC that sleeps between making a proof and sending it
// does, by putting the issuer's clock ahead while it reads them.
type lateProofs struct {
	next http.RoundTripper

	mu    sync.Mutex
	late  int
	ahead time.Duration
	sent  []string
}

func (l *lateProofs) RoundTrip(r *http.Request) (*http.Response, error) {
	if proof := r.Header.Get("DPoP"); proof != "" {
		l.mu.Lock()
		l.sent = append(l.sent, proof)
		l.ahead = 0
		if l.late > 0 {
			l.late--
			l.ahead = 2 * time.Minute
		}
		l.mu.Unlock()
	}
	return l.next.RoundTrip(r)
}

// lapsed is a signed-in session whose access token has lapsed, so the
// next Bearer refreshes it, over a transport that can deliver late.
func lapsed(t *testing.T) (*session.Session, *lateProofs) {
	t.Helper()
	s, issuer := vaultSession(t, session.NewMemoryVault())
	transport := &lateProofs{next: s.HTTP.Transport}
	s.HTTP = &http.Client{Transport: transport}
	s.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	issuer.Now = func() time.Time {
		transport.mu.Lock()
		defer transport.mu.Unlock()
		return s.Now().Add(transport.ahead)
	}
	return s, transport
}

func TestPost_MakesANewProofForOneThatArrivedOutsideTheWindow(t *testing.T) {
	s, transport := lapsed(t)
	transport.late = 1

	bearer, err := s.Bearer(t.Context())

	require.NoError(t, err)
	assert.Equal(t, "access-2", bearer)
	require.Len(t, transport.sent, 2)
	assert.NotEqual(t, transport.sent[0], transport.sent[1], "a refused proof is never sent again")
}

func TestPost_GivesUpAfterTwoRefusedProofsAndKeepsTheSession(t *testing.T) {
	s, transport := lapsed(t)
	transport.late = 5

	_, err := s.Bearer(t.Context())

	require.ErrorIs(t, err, session.ErrProofRefused)
	code, _, ok := errorx.CodeOf(err)
	require.True(t, ok)
	assert.Equal(t, "session.proof_refused", code)
	assert.Len(t, transport.sent, 2, "one send and one retry, not a loop")

	transport.late = 0
	bearer, err := s.Bearer(t.Context())
	require.NoError(t, err, "the refused refresh spent nothing")
	assert.Equal(t, "access-2", bearer)
}

func TestComplete_RedeemsTheCodeWithANewProofWhereTheFirstArrivedLate(t *testing.T) {
	issuer := issuertest.New()
	s, srv := nativeSession(t, issuer)
	transport := &lateProofs{next: s.HTTP.Transport, late: 1}
	s.HTTP = &http.Client{Transport: transport}
	issuer.Now = func() time.Time {
		transport.mu.Lock()
		defer transport.mu.Unlock()
		return time.Now().Add(transport.ahead)
	}
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)

	require.NoError(t, s.Complete(bounded(t), a), "the code was not spent by the refused proof")
}

// asleep is a PC that sleeps between making a token request and sending
// it: both clocks move on past what the request was signed with.
type asleep struct {
	next http.RoundTripper

	mu    sync.Mutex
	naps  int
	slept time.Duration
}

func (a *asleep) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Header.Get("DPoP") != "" {
		a.mu.Lock()
		if a.naps > 0 {
			a.naps--
			a.slept += 2 * time.Minute
		}
		a.mu.Unlock()
	}
	return a.next.RoundTrip(r)
}

func (a *asleep) now() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Add(a.slept)
}

func TestExchangeForBot_SignsItsAssertionAnewForARequestThatWaitedOutASleep(t *testing.T) {
	s, issuer := vaultSession(t, session.NewMemoryVault())
	pc := &asleep{next: s.HTTP.Transport}
	s.HTTP = &http.Client{Transport: pc}
	s.Now, issuer.Now = pc.now, pc.now
	pc.naps = 1

	_, err := s.ExchangeForBot(t.Context(), "grn:acme/iam/bot/ann", "", proofKey(t), "codehub", []string{"read"})

	require.NoError(t, err)
	require.Len(t, issuer.Exchanges, 1)
}
