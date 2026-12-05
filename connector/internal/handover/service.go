package handover

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// poll is how often the registrations are read.
	poll = 2 * time.Second
	// firstBackoff and lastBackoff are T-9's wait.
	firstBackoff = time.Second
	lastBackoff  = 30 * time.Second
)

// The messages a failed registration is reported with.
const (
	msgNoToken   = "the token could not be claimed; send a new one"
	msgRefused   = "garam refused the token; send a new one"
	msgSpent     = "this token was used before; send a new one"
	msgNoAnswer  = "garam did not answer; send a new token"
	msgFailed    = "the registration failed; see the connector's log"
	msgRestarted = "the connector stopped before reporting; " +
		"if this computer is not connected, send a new token"
)

// Service hands registrations from the daemon to garam.
type Service interface {
	// Sweep reads the registrations once, and settles each of this
	// controller's.
	Sweep(ctx context.Context) error
	// Run sweeps until ctx ends, backing off from a failing daemon.
	Run(ctx context.Context) error
}

// Config is what a Service is built from. Log and Sleep have defaults.
type Config struct {
	Daemon    Daemon
	Registrar Registrar
	Log       *slog.Logger
	Sleep     func(ctx context.Context, d time.Duration) error
}

type service struct {
	cfg Config
	// taken holds each registration claimed here, so none is claimed
	// twice (CLI-6). Its outcome is nil once nothing is owed.
	taken map[string]*Outcome
}

// NewService returns a Service over cfg. It is not safe for concurrent
// use.
func NewService(cfg Config) Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Sleep == nil {
		cfg.Sleep = func(ctx context.Context, d time.Duration) error {
			select {
			case <-time.After(d):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return &service{cfg: cfg, taken: map[string]*Outcome{}}
}

func (s *service) Run(ctx context.Context) error {
	var backoff time.Duration
	for {
		wait := poll
		err := s.Sweep(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			backoff = 0
		} else {
			backoff = min(max(2*backoff, firstBackoff), lastBackoff)
			wait = backoff
			var asked *RetryAfterError
			if errors.As(err, &asked) {
				wait = max(asked.After, backoff)
			}
			s.cfg.Log.Warn("the daemon's registrations were not handled",
				"error", err, "retry_in", wait)
		}
		if err := s.cfg.Sleep(ctx, wait); err != nil {
			return err
		}
	}
}

func (s *service) Sweep(ctx context.Context) error {
	listed, err := s.cfg.Daemon.List(ctx)
	if err != nil {
		return err
	}
	held := map[string]bool{}
	for _, registration := range listed {
		if registration.Controller != Controller {
			continue
		}
		id := registration.ID
		held[id] = true
		if _, taken := s.taken[id]; !taken {
			switch registration.State {
			case Pending:
				outcome, err := s.take(ctx, id)
				if err != nil {
					return err
				}
				s.taken[id] = outcome
			case Claimed:
				// One the store does not name is another process's.
				if last := s.cfg.Registrar.LastClaim(); last.Registration == id {
					s.taken[id] = recorded(last)
				}
			}
		}
		if err := s.report(ctx, id); err != nil {
			return err
		}
	}
	// A daemon that restarted dropped its registrations (REG-6).
	for id := range s.taken {
		if !held[id] {
			delete(s.taken, id)
		}
	}
	return nil
}

// recorded is what an earlier run's claim is reported as.
func recorded(claim identity.Claim) *Outcome {
	var outcome Outcome
	switch {
	case claim.GRN != "":
		outcome = registeredAs(claim.GRN)
	case claim.Failure != "":
		outcome = Failed(claim.Failure)
	default:
		outcome = Failed(msgRestarted)
	}
	return &outcome
}

func registeredAs(grn string) Outcome {
	return Registered("registered as " + grn)
}

// take records the claim, claims once and registers, and answers what
// to report: nil where the registration is not this process's. It
// errs only before the claim is sent.
func (s *service) take(ctx context.Context, id string) (*Outcome, error) {
	claim := identity.Claim{Registration: id}
	if err := s.cfg.Registrar.RecordClaim(ctx, claim); err != nil {
		return nil, errorx.Wrap(err, "record a claim")
	}
	token, err := s.cfg.Daemon.Claim(ctx, id)
	if errors.Is(err, ErrSettled) {
		s.cfg.Log.Warn("another claimed the registration first", "id", id)
		s.record(ctx, identity.Claim{})
		return nil, nil
	}
	if err != nil {
		s.cfg.Log.Error("claim a registration", "id", id, "error", err)
		return s.failed(ctx, claim, msgNoToken), nil
	}
	record, err := s.cfg.Registrar.Register(ctx, token)
	if err == nil {
		s.cfg.Log.Info("registered with garam", "id", id, "record", record.GRN)
		outcome := registeredAs(record.GRN)
		return &outcome, nil
	}
	s.cfg.Log.Error("register with garam", "id", id, "error", err)
	message := msgFailed
	switch {
	case errors.Is(err, identity.ErrRefused):
		message = msgRefused
	case errors.Is(err, identity.ErrTokenPresented):
		message = msgSpent
	case errors.Is(err, identity.ErrUnanswered):
		message = msgNoAnswer
	}
	return s.failed(ctx, claim, message), nil
}

func (s *service) failed(ctx context.Context, claim identity.Claim,
	message string) *Outcome {
	claim.Failure = message
	s.record(ctx, claim)
	outcome := Failed(message)
	return &outcome
}

// record stores a claim's end. A failure costs a restart its message
// alone.
func (s *service) record(ctx context.Context, claim identity.Claim) {
	if err := s.cfg.Registrar.RecordClaim(ctx, claim); err != nil {
		s.cfg.Log.Warn("the claim's end was not stored", "error", err)
	}
}

// report sends what is owed for id, and keeps it where the daemon did
// not answer.
func (s *service) report(ctx context.Context, id string) error {
	outcome := s.taken[id]
	if outcome == nil {
		return nil
	}
	// ErrSettled covers a report that already arrived, and a claim that
	// never did: that registration stays Pending until it expires.
	err := s.cfg.Daemon.Report(ctx, id, *outcome)
	if err != nil && !errors.Is(err, ErrSettled) {
		return err
	}
	s.taken[id] = nil
	return nil
}
