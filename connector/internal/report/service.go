package report

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/garamsh/garam/connector/internal/identity"
)

const (
	// contactInterval is what a report declares (REP-11).
	contactInterval = time.Minute
	// resend is when an unchanged report is sent again, early enough
	// that a wait and a send still end within contactInterval.
	resend = 50 * time.Second
	// pause bounds how fast reports follow one another, and watch is
	// how long a change is then waited for. Together they keep a
	// change reported within 10 s (REP-4).
	pause = time.Second
	watch = 5 * time.Second
	// firstBackoff and lastGaramBackoff are T-6's wait, firstBackoff
	// and lastDaemonBackoff T-9's.
	firstBackoff      = time.Second
	lastGaramBackoff  = time.Minute
	lastDaemonBackoff = 30 * time.Second
)

// Service reports the place to garam.
type Service interface {
	// Sync reads the daemon, and sends the report where it changed or
	// is due. It answers the cursor to await a change from, empty
	// where there is none to await. It errs where garam did not take
	// the report.
	Sync(ctx context.Context) (string, error)
	// Run syncs until ctx ends.
	Run(ctx context.Context) error
}

// Config is what a Service is built from. Declarations may be nil; Log,
// Now and Sleep have defaults.
type Config struct {
	Daemon       Daemon
	Garam        Garam
	Identity     Identity
	Declarations Declarations
	// Version is the connector's.
	Version string
	Log     *slog.Logger
	Now     func() time.Time
	Sleep   func(ctx context.Context, d time.Duration) error
}

type service struct {
	cfg Config
	// view is the last one read, nil until the daemon answers once.
	view *View
	// silent is set while the daemon does not answer, since since.
	silent        bool
	since         time.Time
	daemonBackoff time.Duration
	retryDaemon   time.Time
	// sent is the last report garam took, without its observedAt, for
	// the registration of count registration.
	sent         []byte
	registration uint64
	sentAt       time.Time
}

// NewService returns a Service over cfg. It is not safe for concurrent
// use.
func NewService(cfg Config) Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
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
	return &service{cfg: cfg}
}

func (s *service) Run(ctx context.Context) error {
	var backoff time.Duration
	for {
		cursor, err := s.Sync(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		wait := pause
		if err == nil {
			backoff = 0
		} else {
			backoff = min(max(2*backoff, firstBackoff), lastGaramBackoff)
			wait = backoff
			var throttled *identity.ThrottledError
			if errors.As(err, &throttled) {
				wait = max(throttled.After, backoff)
			}
			s.cfg.Log.Warn("the report was not sent", "error", err,
				"retry_in", wait)
		}
		if err := s.cfg.Sleep(ctx, wait); err != nil {
			return err
		}
		if err != nil {
			continue
		}
		// A failed wait is the next read's to find; until then pace it.
		if cursor == "" || s.cfg.Daemon.Await(ctx, cursor, watch) != nil {
			if err := s.cfg.Sleep(ctx, watch); err != nil {
				return err
			}
		}
	}
}

func (s *service) Sync(ctx context.Context) (string, error) {
	record, registration, registered := s.cfg.Identity.Registration()
	if !registered {
		return "", nil
	}
	s.read(ctx)
	if s.view == nil {
		// Nothing was ever read: garam ages the report it holds.
		return "", nil
	}
	view, cursor := *s.view, s.view.Cursor
	if s.silent {
		var err error
		if view, err = unanswered(view, s.since); err != nil {
			return "", err
		}
		cursor = ""
	}
	var declared Declared
	if s.cfg.Declarations != nil {
		declared = s.cfg.Declarations.Declared()
	}
	report := compose(record.GRN, view, declared)
	report.Connector.Version = s.cfg.Version
	report.Connector.ContactInterval = int(contactInterval / time.Second)
	unstamped, err := encode(report)
	if err != nil {
		return "", err
	}
	now := s.cfg.Now()
	if registration == s.registration && bytes.Equal(unstamped, s.sent) &&
		now.Sub(s.sentAt) < resend {
		return cursor, nil
	}
	report.ObservedAt = now.UTC()
	encoded, err := encode(report)
	if err != nil {
		return "", err
	}
	if err := s.send(ctx, encoded); err != nil {
		return "", err
	}
	s.sent, s.registration, s.sentAt = unstamped, registration, now
	return cursor, nil
}

// read reads the daemon, unless a failed read is still backed off.
func (s *service) read(ctx context.Context) {
	now := s.cfg.Now()
	if now.Before(s.retryDaemon) {
		return
	}
	view, err := s.cfg.Daemon.View(ctx)
	if err == nil {
		if s.silent {
			s.cfg.Log.Info("the daemon answers again")
		}
		s.view, s.silent, s.daemonBackoff = &view, false, 0
		return
	}
	if ctx.Err() != nil {
		return
	}
	s.daemonBackoff = min(max(2*s.daemonBackoff, firstBackoff),
		lastDaemonBackoff)
	wait := s.daemonBackoff
	var asked interface{ RetryAfter() time.Duration }
	if errors.As(err, &asked) {
		// A daemon that asks for a wait does answer.
		wait = max(wait, asked.RetryAfter())
	} else if !s.silent {
		s.silent, s.since = true, now
	}
	s.retryDaemon = now.Add(wait)
	s.cfg.Log.Warn("the daemon was not read", "error", err, "retry_in", wait)
}

// send sends the report, once more on a refused token (AUTH-3).
func (s *service) send(ctx context.Context, report []byte) error {
	for attempt := 0; ; attempt++ {
		token, err := s.cfg.Identity.Token(ctx)
		if err != nil {
			return err
		}
		err = s.cfg.Garam.Report(ctx, token, report)
		if !errors.Is(err, identity.ErrUnauthorized) || attempt > 0 {
			return err
		}
		s.cfg.Identity.Invalidate(token)
	}
}
