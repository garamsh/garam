package defaultcluster

import (
	"context"
	"crypto/rsa"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/connector/internal/report"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// listLimit is the instances one list page asks for.
	listLimit = 100
	// listPeriod is the wait between two listings of the instances; a
	// new instance is served within it.
	listPeriod = 10 * time.Minute
	// pollWait is how long a declarations poll is held (DECL-3).
	pollWait = 30 * time.Second
	// contactInterval is what a report declares (REP-11): a poll is an
	// authenticated request, and one ends within pollWait.
	contactInterval = time.Minute
	// resend is when an unchanged report is sent again, inside REP-4's
	// five minutes.
	resend = 4 * time.Minute
	// firstBackoff and lastBackoff are T-6's wait.
	firstBackoff = time.Second
	lastBackoff  = time.Minute
)

// Garam is garam's cluster-connection API, as every instance's identity
// uses it.
type Garam interface {
	identity.Garam
	declaration.Feed
	report.Garam
}

// Token is the deployment's operator's access token, which the list and
// the registration tokens take as their bearer.
type Token interface {
	Token(ctx context.Context) (string, error)
	Invalidate(token string)
}

// Service serves every default instance.
type Service interface {
	// Run lists the instances, registers a key for each and serves each
	// until ctx ends; it then returns ctx's error.
	Run(ctx context.Context) error
}

// Config is what NewService is built from.
type Config struct {
	Store    Store
	Operator Operator
	// Token is the operator's.
	Token   Token
	Garam   Garam
	Applier Applier
	// Version is the connector's version, reported to garam.
	Version string
	Log     *slog.Logger
	// Now, Sleep and GenerateKey default to the clock, a timer and a
	// 3072-bit RSA key.
	Now         func() time.Time
	Sleep       func(ctx context.Context, d time.Duration) error
	GenerateKey func() (*rsa.PrivateKey, error)
}

type service struct {
	cfg Config

	// mu guards state and its saving, so that no two instances' writes
	// interleave in the one file.
	mu    sync.Mutex
	state State

	serving sync.WaitGroup
	// running holds the cancel of each served instance's loop.
	running map[string]context.CancelFunc
}

// NewService returns a Service that has read what Store kept.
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
	state, err := cfg.Store.Load(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "load the default cluster's state")
	}
	if state.Held == nil {
		state.Held = map[string]*Held{}
	}
	if state.Withdrawn == nil {
		state.Withdrawn = map[string]bool{}
	}
	return &service{cfg: cfg, state: state,
		running: map[string]context.CancelFunc{}}, nil
}

// Run implements Service.
func (s *service) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer s.serving.Wait()
	s.mu.Lock()
	var kept []string
	for grn, held := range s.state.Held {
		if held.Identity.Binding != nil {
			kept = append(kept, grn)
		}
	}
	s.mu.Unlock()
	for _, grn := range kept {
		s.serve(ctx, grn)
	}
	var backoff time.Duration
	for {
		wait := listPeriod
		if err := s.list(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			backoff = min(max(2*backoff, firstBackoff), lastBackoff)
			wait = backoff
			var throttled *identity.ThrottledError
			if errors.As(err, &throttled) {
				wait = max(throttled.After, backoff)
			}
			s.cfg.Log.Warn("the default instances were not listed",
				"error", err, "retry_in", wait)
		} else {
			backoff = 0
		}
		if err := s.cfg.Sleep(ctx, wait); err != nil {
			return err
		}
	}
}

// list reads every page of instances, from where an interrupted listing
// stopped, and registers each instance it does not hold. A listing that
// read from the first page to the last also stops serving an instance
// the list no longer names.
func (s *service) list(ctx context.Context) error {
	s.mu.Lock()
	after := s.state.ListCursor
	s.mu.Unlock()
	whole := after == ""
	named := map[string]bool{}
	for {
		page, err := s.page(ctx, after)
		if err != nil {
			return err
		}
		for _, instance := range page.Instances {
			named[instance.GRN] = true
			if err := s.admit(ctx, instance); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				s.cfg.Log.Warn("the instance was not registered; the "+
					"others are served", "instance", instance.GRN,
					"error", err)
			}
		}
		after = page.Next
		if err := s.keepListCursor(ctx, after); err != nil {
			return err
		}
		if after == "" {
			break
		}
	}
	if whole {
		s.release(ctx, named)
	}
	return nil
}

// page reads one page, with a token that is taken again once if garam
// refuses it.
func (s *service) page(ctx context.Context, after string) (InstancePage, error) {
	for attempt := 0; ; attempt++ {
		token, err := s.cfg.Token.Token(ctx)
		if err != nil {
			return InstancePage{}, errorx.Wrap(err, "take the operator's token")
		}
		page, err := s.cfg.Operator.Instances(ctx, token, after, listLimit)
		if !errors.Is(err, identity.ErrUnauthorized) || attempt > 0 {
			return page, err
		}
		s.cfg.Token.Invalidate(token)
	}
}

func (s *service) keepListCursor(ctx context.Context, cursor string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.ListCursor == cursor {
		return nil
	}
	s.state.ListCursor = cursor
	return s.saveLocked(ctx)
}

// saveLocked keeps the state; s.mu is held.
func (s *service) saveLocked(ctx context.Context) error {
	return s.cfg.Store.Save(ctx, s.state)
}

// admit registers a key for an instance this connector holds none for
// and starts serving it.
func (s *service) admit(ctx context.Context, instance Instance) error {
	s.mu.Lock()
	held := s.state.Held[instance.GRN]
	registered := held != nil && held.Identity.Binding != nil
	withdrawn := s.state.Withdrawn[instance.GRN]
	s.mu.Unlock()
	if registered || withdrawn {
		return nil
	}
	token, err := s.registrationToken(ctx, instance)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.state.Held[instance.GRN] = &Held{Org: instance.Org,
		Outcomes: map[string]declaration.Outcome{}}
	s.mu.Unlock()
	registrar, err := s.newIdentity(ctx, instance.GRN)
	if err == nil {
		_, err = registrar.Register(ctx, token)
	}
	if err != nil {
		s.mu.Lock()
		delete(s.state.Held, instance.GRN)
		s.mu.Unlock()
		return errorx.Wrap(err, "register the instance")
	}
	s.serve(ctx, instance.GRN)
	return nil
}

func (s *service) registrationToken(ctx context.Context,
	instance Instance) (identity.RegistrationToken, error) {
	for attempt := 0; ; attempt++ {
		bearer, err := s.cfg.Token.Token(ctx)
		if err != nil {
			return "", errorx.Wrap(err, "take the operator's token")
		}
		token, err := s.cfg.Operator.RegistrationToken(ctx, bearer, instance)
		if !errors.Is(err, identity.ErrUnauthorized) || attempt > 0 {
			return token, err
		}
		s.cfg.Token.Invalidate(bearer)
	}
}

// release stops serving, and forgets, each held instance the listing
// did not name, and forgets a withdrawal of an instance it did not name:
// the instance comes back registered if the list names it again.
func (s *service) release(ctx context.Context, named map[string]bool) {
	s.mu.Lock()
	cleared := false
	for grn := range s.state.Withdrawn {
		if !named[grn] {
			delete(s.state.Withdrawn, grn)
			cleared = true
		}
	}
	if cleared {
		if err := s.saveLocked(ctx); err != nil {
			s.cfg.Log.Error("the list's change was not stored", "error", err)
		}
	}
	var gone []string
	for grn := range s.state.Held {
		if !named[grn] {
			gone = append(gone, grn)
		}
	}
	s.mu.Unlock()
	for _, grn := range gone {
		s.cfg.Log.Info("the list no longer names the instance",
			"instance", grn)
		s.forget(ctx, grn, false)
	}
}

// forget stops serving an instance and drops what is kept of it. A
// withdrawn instance is remembered, so the next listing, which still
// names it, does not register it again.
func (s *service) forget(ctx context.Context, grn string, withdrawn bool) {
	s.mu.Lock()
	if withdrawn {
		s.state.Withdrawn[grn] = true
	}
	if stop := s.running[grn]; stop != nil {
		stop()
	}
	delete(s.running, grn)
	delete(s.state.Held, grn)
	err := s.saveLocked(ctx)
	s.mu.Unlock()
	if err != nil {
		s.cfg.Log.Error("the instance's loss was not stored",
			"instance", grn, "error", err)
	}
}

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
