package connectors

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
)

// signIn is one sign-in the hub waits for.
type signIn struct {
	SignIn
	progress SignInProgress
	// cancel stops the wait.
	cancel context.CancelFunc
}

func (s *service) StartSignIn(ctx context.Context, key string) (SignIn, error) {
	p, ok := s.provider(key)
	if !ok {
		return SignIn{}, ErrNoProvider
	}
	if err := s.keyring.Available(ctx); err != nil {
		return SignIn{}, err
	}
	d, err := s.authorizer.Start(ctx, p)
	if err != nil {
		return SignIn{}, err
	}
	// The wait outlives the call that started it, and ends when the
	// codes do.
	wait, cancel := context.WithDeadline(context.WithoutCancel(ctx), d.ExpiresAt)
	one := &signIn{
		SignIn: SignIn{
			ID: rand.Text(), Provider: p.Key, UserCode: d.UserCode,
			VerificationURI: d.VerificationURI, ExpiresAt: d.ExpiresAt,
		},
		progress: SignInProgress{State: SignInWaiting},
		cancel:   cancel,
	}
	s.mu.Lock()
	for id, other := range s.signIns {
		switch {
		case other.Provider != p.Key:
		case other.progress.State != SignInWaiting:
			delete(s.signIns, id)
		default:
			other.progress = SignInProgress{State: SignInCancelled}
			other.cancel()
		}
	}
	s.signIns[one.ID] = one
	s.mu.Unlock()
	go s.wait(wait, one, p, d)
	return one.SignIn, nil
}

// wait waits for one's sign-in and keeps its connector once the owner
// approves it.
func (s *service) wait(ctx context.Context, one *signIn, p Provider, d Device) {
	defer one.cancel()
	tokens, err := s.authorizer.Wait(ctx, p, d)
	var kept Connector
	if err == nil {
		// A sign-in cancelled as its tokens came keeps nothing.
		if err = ctx.Err(); err == nil {
			kept, err = s.signedIn(context.WithoutCancel(ctx), p, tokens)
		}
	}
	progress := SignInProgress{State: SignInDone, Connector: &kept}
	switch {
	case err == nil:
	case errors.Is(err, ErrSignInRefused):
		progress = SignInProgress{State: SignInRefused}
	case errors.Is(err, ErrSignInExpired), errors.Is(err, context.DeadlineExceeded):
		progress = SignInProgress{State: SignInExpired}
	case errors.Is(err, context.Canceled):
		progress = SignInProgress{State: SignInCancelled}
	case errors.Is(err, ErrSignInRejected):
		progress = SignInProgress{State: SignInRejected}
	default:
		progress = SignInProgress{State: SignInFailed}
	}
	// The page says this in words of its own, so the cause is here alone.
	if progress.State == SignInRejected || progress.State == SignInFailed {
		slog.WarnContext(ctx, "a connector's sign-in did not connect",
			"provider", p.Key, "error", redact(err, tokens))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if one.progress.State == SignInWaiting {
		one.progress = progress
	}
}

// signedIn keeps p's connector with tokens: the one kept before, which
// keeps its identifier and grants, or else a new one.
func (s *service) signedIn(ctx context.Context, p Provider, tokens Tokens) (Connector, error) {
	// A renewal under way would put the earlier account's tokens over
	// these.
	s.refreshing.Lock()
	defer s.refreshing.Unlock()
	kept, err := s.List(ctx)
	if err != nil {
		return Connector{}, err
	}
	for _, c := range kept {
		if c.Provider != p.Key {
			continue
		}
		// Before the tokens, so that no call asked before reaches the
		// account they are of.
		c.Connected = rand.Text()
		if err := s.repository.Connected(ctx, c.ID, c.Connected); err != nil {
			return Connector{}, err
		}
		if err := s.keep(ctx, c, tokens); err != nil {
			return Connector{}, err
		}
		return c, nil
	}
	return s.add(ctx, p.Name, p.ServerURL, p.Key, tokens)
}

func (s *service) SignInProgress(_ context.Context, id string) (SignInProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	one, ok := s.signIns[id]
	if !ok {
		return SignInProgress{}, ErrNoSignIn
	}
	return one.progress, nil
}

func (s *service) CancelSignIn(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	one, ok := s.signIns[id]
	if !ok {
		return ErrNoSignIn
	}
	if one.progress.State == SignInWaiting {
		one.progress = SignInProgress{State: SignInCancelled}
		one.cancel()
	}
	return nil
}

// provider answers the provider of key.
func (s *service) provider(key string) (Provider, bool) {
	for _, p := range s.providers {
		if p.Key == key {
			return p, true
		}
	}
	return Provider{}, false
}
