package identity

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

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
		if s.probe(ctx, binding) == tookPlace {
			return s.promote(ctx, state, binding)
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
func (s *service) rotate(ctx context.Context, state State,
	binding Binding) (time.Duration, error) {
	err := s.send(ctx, binding)
	var throttled *ThrottledError
	switch {
	case err == nil:
		return s.promote(ctx, state, binding)
	case errors.As(err, &throttled):
		return throttled.After, errorx.Wrap(err, "rotate the key")
	case errors.Is(err, ErrRefused):
		return s.abandon(ctx, state, binding, err)
	}
	// A 409, a lost answer or a refused token may follow a rotation
	// that took place: only the successor's exchange tells.
	switch s.probe(ctx, binding) {
	case tookPlace:
		return s.promote(ctx, state, binding)
	case notTaken:
		if errors.Is(err, ErrKeyConflict) {
			return s.abandon(ctx, state, binding, err)
		}
	case unsettled:
	}
	s.backoff = min(max(2*s.backoff, firstBackoff), lastBackoff)
	return s.backoff, errorx.Wrap(err, "rotate the key")
}

// send sends ROT-1's request, once more under a fresh token after a
// 401 (AUTH-3).
func (s *service) send(ctx context.Context, binding Binding) error {
	_, held := s.current()
	rotation := Rotation{Record: binding.Record, Key: binding.Key,
		Successor: binding.Successor}
	for attempt := 1; ; attempt++ {
		bearer, err := held.get(ctx)
		if err != nil {
			return err
		}
		rotation.Bearer = bearer
		err = s.cfg.Garam.Rotate(ctx, rotation)
		if attempt > 1 || !errors.Is(err, ErrUnauthorized) {
			return err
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
	binding.Successor = nil
	state.Binding = &binding
	if err := s.save(ctx, state); err != nil {
		return rotationRetry, errors.Join(why, err)
	}
	s.backoff = 0
	return rotationRetry, errorx.Wrap(why, "rotate the key")
}
