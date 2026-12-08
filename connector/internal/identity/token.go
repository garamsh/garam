package identity

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// lastExchangeBackoff bounds the wait between failed exchanges.
	lastExchangeBackoff = 5 * time.Minute
	// maxDoublings keeps the doubling from overflowing.
	maxDoublings = 16
)

// tokens holds one signer's access token. It exchanges the next before
// the one held enters the last third of its lifetime, after Invalidate,
// and never more often than its backoff allows.
type tokens struct {
	garam  Garam
	signer Signer
	now    func() time.Time

	mu       sync.Mutex
	value    string
	refresh  time.Time
	expiry   time.Time
	failures int
	until    time.Time
	failed   error
}

func (s *service) newTokens(signer Signer) *tokens {
	return &tokens{garam: s.cfg.Garam, signer: signer, now: s.cfg.Now}
}

// get answers the token to present now. A failed exchange answers the
// token still held while it lives, and the failure once it does not.
func (t *tokens) get(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	if t.value != "" && now.Before(t.refresh) {
		return t.value, nil
	}
	if !now.Before(t.until) {
		t.exchange(ctx, now)
	}
	if t.value != "" && now.Before(t.expiry) {
		return t.value, nil
	}
	return "", t.failed
}

func (t *tokens) exchange(ctx context.Context, now time.Time) {
	token, err := t.garam.Exchange(ctx, t.signer)
	if err != nil {
		t.failures++
		wait := min(firstBackoff<<min(t.failures-1, maxDoublings),
			lastExchangeBackoff)
		var throttled *ThrottledError
		if errors.As(err, &throttled) {
			wait = throttled.After
		}
		t.until = now.Add(wait)
		t.failed = errorx.Wrap(err, "exchange for an access token")
		return
	}
	t.value = token.Value
	t.expiry = now.Add(token.Lifetime)
	t.refresh = now.Add(token.Lifetime * 2 / 3)
	t.failures, t.until, t.failed = 0, time.Time{}, nil
}

func (t *tokens) invalidate(token string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.value == token {
		t.value = ""
	}
}

// Token answers the access token to present now. A garam that tells the
// record gone or its key withdrawn (client_revoked) clears the record
// held, so the connector stops acting as one garam no longer knows; an
// invalid_client that names nothing more is left alone, since garam
// answers it to an untimely or replayed assertion too.
func (s *service) Token(ctx context.Context) (string, error) {
	_, held := s.current()
	if held == nil {
		return "", ErrNotRegistered
	}
	token, err := held.get(ctx)
	if errors.Is(err, ErrClientRevoked) {
		s.forget(ctx)
	}
	return token, err
}

// forget clears the record garam no longer holds, so the connector
// stops acting as one garam does not know. The daemon's binding is the
// declaration service's to drop.
func (s *service) forget(ctx context.Context) {
	s.writing.Lock()
	defer s.writing.Unlock()
	state, _ := s.current()
	if state.Binding == nil {
		return
	}
	state.Binding = nil
	if err := s.save(ctx, state); err != nil {
		s.cfg.Log.Error("garam refused the record, but its loss was not "+
			"stored", "error", err)
	}
}

func (s *service) Invalidate(token string) {
	if _, held := s.current(); held != nil {
		held.invalidate(token)
	}
}
