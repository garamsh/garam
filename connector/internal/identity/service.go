package identity

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// keyBits is the size of every key generated here (REG-1).
	keyBits = 3072
	// rotationPeriod is how long a key signs before it is rotated.
	rotationPeriod = 30 * 24 * time.Hour
	// rotationRetry is the wait after a rotation that did not take
	// place.
	rotationRetry = time.Hour
	// idle is the longest Run sleeps, so a computer that was suspended
	// reads the clock again.
	idle = time.Hour
	// firstBackoff and lastBackoff are T-6's wait.
	firstBackoff = time.Second
	lastBackoff  = time.Minute
	// keepAttempts is how often a registered record is saved before
	// the registration is given up.
	keepAttempts = 5
)

// Service is the connector's identity at garam.
type Service interface {
	// Register spends token on a new key and binds the record it
	// answers, replacing any binding held. On failure the binding
	// held stays.
	Register(ctx context.Context, token RegistrationToken) (Record, error)
	// LastClaim answers the claim stored.
	LastClaim() Claim
	// RecordClaim stores claim in place of the one held. A Register
	// that succeeds sets its GRN in the write that stores the record.
	RecordClaim(ctx context.Context, claim Claim) error
	// Registration answers the record bound, false where none is, and
	// a count that changes with each Register that succeeds.
	Registration() (Record, uint64, bool)
	// Token answers the access token to present now. A garam that
	// refuses the record's key clears the registration held.
	Token(ctx context.Context) (string, error)
	// Invalidate drops token where it is the one held, so the next
	// Token exchanges again (AUTH-3).
	Invalidate(token string)
	// Maintain makes at most one attempt at a rotation that is due or
	// unresolved (ROT-5), and answers when to call it again.
	Maintain(ctx context.Context) (time.Duration, error)
	// Run calls Maintain until ctx ends.
	Run(ctx context.Context) error
}

// Config is what a Service is built from. Every field but Store and
// Garam has a default.
type Config struct {
	Store       Store
	Garam       Garam
	Log         *slog.Logger
	Now         func() time.Time
	Sleep       func(ctx context.Context, d time.Duration) error
	GenerateKey func() (*rsa.PrivateKey, error)
}

type service struct {
	cfg Config

	// writing is held across each change of the state, so Register
	// and Maintain never overlap.
	writing sync.Mutex
	// backoff is the wait after the last unanswered rotation.
	backoff time.Duration

	// mu guards state, tokens and registrations, and is never held
	// across a write.
	mu            sync.Mutex
	state         State
	tokens        *tokens
	registrations uint64
}

// NewService loads the stored State and answers the Service over it.
func NewService(ctx context.Context, cfg Config) (Service, error) {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleep
	}
	if cfg.GenerateKey == nil {
		cfg.GenerateKey = func() (*rsa.PrivateKey, error) {
			return rsa.GenerateKey(rand.Reader, keyBits)
		}
	}
	state, err := cfg.Store.Load(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "load the connector's identity")
	}
	s := &service{cfg: cfg}
	s.set(state, 0)
	return s, nil
}

func (s *service) current() (State, *tokens) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, s.tokens
}

// set replaces the state held, and the token source with it where the
// signing key changed. It counts registrations in the same step, so
// Registration never answers a new record with the old count.
func (s *service) set(state State, registrations uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.registrations += registrations
	old := s.state.Binding
	s.state = state
	switch binding := state.Binding; {
	case binding == nil:
		s.tokens = nil
	case old == nil || old.Key != binding.Key:
		s.tokens = s.newTokens(Signer{Record: binding.Record, Key: binding.Key})
	}
}

func (s *service) Registration() (Record, uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Binding == nil {
		return Record{}, s.registrations, false
	}
	return s.state.Binding.Record, s.registrations, true
}

func (s *service) LastClaim() Claim {
	state, _ := s.current()
	return state.Claim
}

func (s *service) RecordClaim(ctx context.Context, claim Claim) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	state, _ := s.current()
	state.Claim = claim
	return s.save(ctx, state)
}

// save stores state, then holds it.
func (s *service) save(ctx context.Context, state State) error {
	return s.store(ctx, state, 0)
}

// store is save, counting the registrations that state carries.
func (s *service) store(ctx context.Context, state State,
	registrations uint64) error {
	if err := s.cfg.Store.Save(ctx, state); err != nil {
		return errorx.Wrap(err, "store the connector's identity")
	}
	s.set(state, registrations)
	return nil
}

func (s *service) Run(ctx context.Context) error {
	for {
		wait, err := s.Maintain(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			s.cfg.Log.Error("key rotation did not take place; "+
				"the current key goes on signing",
				"error", err, "retry_in", wait)
		}
		if err := s.cfg.Sleep(ctx, min(wait, idle)); err != nil {
			return err
		}
	}
}

// sleep waits d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
