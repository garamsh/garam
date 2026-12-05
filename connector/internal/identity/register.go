package identity

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) Register(ctx context.Context,
	token RegistrationToken) (Record, error) {
	s.writing.Lock()
	defer s.writing.Unlock()
	state, _ := s.current()
	sum := sha256.Sum256([]byte(token))
	digest := hex.EncodeToString(sum[:])
	if state.Presented == digest {
		return Record{}, ErrTokenPresented
	}
	// The key is held here until the answer names its record: without
	// the answer's clientId it signs for nothing.
	key, err := s.cfg.GenerateKey()
	if err != nil {
		return Record{}, errorx.Wrap(err, "generate a key",
			errorx.KindInternal)
	}
	// Recorded before the token is sent, so neither an answer nor a
	// lost one is ever followed by the same token.
	state.Presented = digest
	if err := s.save(ctx, state); err != nil {
		return Record{}, err
	}
	record, err := s.present(ctx, token, &key.PublicKey)
	if err != nil {
		return Record{}, errorx.Wrap(err, "register with garam")
	}
	state.Binding = &Binding{Record: record, Key: key, KeySince: s.cfg.Now()}
	if state.Claim.Registration != "" {
		state.Claim.GRN = record.GRN
	}
	if err := s.keep(ctx, state); err != nil {
		return Record{}, err
	}
	s.registered()
	s.backoff = 0
	return record, nil
}

// present sends the token, and again after the wait for as long as the
// answer is a 429, which spends nothing (REG-7, REG-8).
func (s *service) present(ctx context.Context, token RegistrationToken,
	key *rsa.PublicKey) (Record, error) {
	for {
		record, err := s.cfg.Garam.Register(ctx, token, key)
		var throttled *ThrottledError
		if !errors.As(err, &throttled) {
			return record, err
		}
		s.cfg.Log.Warn("registration throttled; presenting the token "+
			"again after the wait", "wait", throttled.After)
		if err := s.cfg.Sleep(ctx, throttled.After); err != nil {
			return Record{}, err
		}
	}
}

// keep saves a registration's answer, again after a failure: the token
// is spent, so a record lost here needs a new one.
func (s *service) keep(ctx context.Context, state State) error {
	wait := firstBackoff
	for attempt := 1; ; attempt++ {
		err := s.save(ctx, state)
		if err == nil || attempt == keepAttempts {
			return err
		}
		s.cfg.Log.Warn("the registered record was not stored; "+
			"storing it again", "error", err, "wait", wait)
		if err := s.cfg.Sleep(ctx, wait); err != nil {
			return err
		}
		wait = min(2*wait, lastBackoff)
	}
}
