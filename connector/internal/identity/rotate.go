package identity

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// errRefusedEarlier reports a refused rotation again on each look.
var errRefusedEarlier = errorx.Wrap(ErrRefused,
	"the stored successor's rotation was refused")

func (s *service) Maintain(ctx context.Context) (time.Duration, error) {
	s.writing.Lock()
	defer s.writing.Unlock()
	state, _ := s.current()
	if state.Binding == nil {
		return idle, nil
	}
	binding := *state.Binding
	// A successor already stored was sent, or may have been, by an
	// attempt whose answer never settled it.
	if binding.Successor != nil {
		switch s.probe(ctx, binding) {
		case tookPlace:
			return s.promote(ctx, state, binding)
		case notTaken:
			if binding.SuccessorRefused {
				return s.abandon(ctx, state, binding, errRefusedEarlier)
			}
		case unsettled:
			if binding.SuccessorRefused {
				return s.wait(), errRefusedEarlier
			}
		}
		return s.rotate(ctx, state, binding)
	}
	due := binding.KeySince.Add(rotationPeriod).Sub(s.cfg.Now())
	if due > 0 {
		return due, nil
	}
	successor, err := s.cfg.GenerateKey()
	if err != nil {
		return rotationRetry, errorx.Wrap(err, "generate a successor key",
			errorx.KindInternal)
	}
	binding.Successor = successor
	// ROT-5: the successor is stored before the rotation is sent.
	state.Binding = &binding
	if err := s.save(ctx, state); err != nil {
		return rotationRetry, err
	}
	return s.rotate(ctx, state, binding)
}

// rotate sends the stored rotation once and acts on the answer.
//
// The successor is dropped only once its own exchange answers
// invalid_client: until then it may be the record's one live key.
// garam's token endpoint (garam-server's platform/internal/machineapi,
// writeOAuthError) answers invalid_client to a key it does not take,
// invalid_request to a request it cannot read, 429, and
// temporarily_unavailable or server_error otherwise. Only the first of
// these says anything about the key.
func (s *service) rotate(ctx context.Context, state State,
	binding Binding) (time.Duration, error) {
	answered, err := s.send(ctx, binding)
	var throttled *ThrottledError
	switch {
	case err == nil:
		return s.promote(ctx, state, binding)
	case errors.As(err, &throttled):
		return throttled.After, errorx.Wrap(err, "rotate the key")
	}
	// A refusal of the exchange for a bearer token is none of the
	// rotation.
	refused := answered &&
		(errors.Is(err, ErrKeyConflict) || errors.Is(err, ErrRefused))
	// A 409, a lost answer or a refused token may follow a rotation
	// that took place: only the successor's exchange tells.
	switch s.probe(ctx, binding) {
	case tookPlace:
		return s.promote(ctx, state, binding)
	case notTaken:
		if refused {
			return s.abandon(ctx, state, binding, err)
		}
	case unsettled:
	}
	if refused {
		// ROT-5: after a refusal the predecessor signs on and the
		// rotation is not repeated.
		binding.SuccessorRefused = true
		state.Binding = &binding
		if saveErr := s.save(ctx, state); saveErr != nil {
			return rotationRetry, errors.Join(err, saveErr)
		}
	}
	return s.wait(), errorx.Wrap(err, "rotate the key")
}

// wait doubles the wait between unsettled attempts.
func (s *service) wait() time.Duration {
	s.backoff = min(max(2*s.backoff, firstBackoff), lastBackoff)
	return s.backoff
}

// send sends ROT-1's request, once more under a fresh token after a
// 401 (AUTH-3). answered tells an error of the rotation from one of
// getting its token.
func (s *service) send(ctx context.Context,
	binding Binding) (answered bool, err error) {
	_, held := s.current()
	rotation := Rotation{Record: binding.Record, Key: binding.Key,
		Successor: binding.Successor}
	for attempt := 1; ; attempt++ {
		bearer, err := held.get(ctx)
		if err != nil {
			return false, err
		}
		rotation.Bearer = bearer
		err = s.cfg.Garam.Rotate(ctx, rotation)
		if attempt > 1 || !errors.Is(err, ErrUnauthorized) {
			return true, err
		}
		held.invalidate(bearer)
	}
}

// settled is what an exchange signed by the successor shows of a
// rotation.
type settled int

const (
	// tookPlace is a token exchanged: the successor is live.
	tookPlace settled = iota + 1
	// notTaken is invalid_client: the successor is not live.
	notTaken
	// unsettled is any other failure, which shows nothing.
	unsettled
)

func (s *service) probe(ctx context.Context, binding Binding) settled {
	_, err := s.cfg.Garam.Exchange(ctx,
		Signer{Record: binding.Record, Key: binding.Successor})
	switch {
	case err == nil:
		return tookPlace
	case errors.Is(err, ErrInvalidClient):
		return notTaken
	}
	return unsettled
}

// promote makes the successor the key the record signs with.
func (s *service) promote(ctx context.Context, state State,
	binding Binding) (time.Duration, error) {
	binding.Key, binding.Successor = binding.Successor, nil
	binding.SuccessorRefused = false
	binding.KeySince = s.cfg.Now()
	state.Binding = &binding
	if err := s.save(ctx, state); err != nil {
		// The successor stays stored, so the next attempt finds the
		// rotation unresolved and settles it.
		return rotationRetry, err
	}
	s.backoff = 0
	s.cfg.Log.Info("rotated the connector's key", "record", binding.Record.GRN)
	return rotationPeriod, nil
}

// abandon drops the successor, so the predecessor goes on signing, and
// answers why.
func (s *service) abandon(ctx context.Context, state State,
	binding Binding, why error) (time.Duration, error) {
	binding.Successor, binding.SuccessorRefused = nil, false
	state.Binding = &binding
	if err := s.save(ctx, state); err != nil {
		return rotationRetry, errors.Join(why, err)
	}
	s.backoff = 0
	return rotationRetry, errorx.Wrap(why, "rotate the key")
}
