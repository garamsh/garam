package mvmd

import (
	"context"
	"os"
	"sync"
	"time"
)

// Repository keeps what this PC's mvmd came to for garam.
type Repository interface {
	// Get answers the Host kept, StateUnasked where none is.
	Get(ctx context.Context) (Host, error)
	// Put keeps host in place of the one kept.
	Put(ctx context.Context, host Host) error
}

// Service sets this PC up to run mvmd for garam and keeps its caller
// certificate current.
type Service struct {
	repository Repository
	runner     Runner
	// mvmctl is the path of mvmd's setup program, Mvmctl on a PC.
	mvmctl string
	login  string
	now    func() time.Time
	// mu holds one setup or renewal at a time, so the owner is never
	// asked twice at once.
	mu sync.Mutex
}

// NewService returns the Service over repository that runs the setup
// program at mvmctl, Mvmctl on a PC, with runner for login, the user
// garam runs as, reading the clock now.
func NewService(repository Repository, runner Runner, mvmctl, login string, now func() time.Time) *Service {
	return &Service{repository: repository, runner: runner, mvmctl: mvmctl, login: login, now: now}
}

// installed reports whether mvmd's setup program is on this PC.
func (s *Service) installed() bool {
	info, err := os.Stat(s.mvmctl)
	return err == nil && !info.IsDir()
}

// Host answers what this PC's mvmd came to for garam. A PC without
// mvmd's packages, never set up, answers StateNotInstalled.
func (s *Service) Host(ctx context.Context) (Host, error) {
	host, err := s.repository.Get(ctx)
	if err != nil {
		return Host{}, err
	}
	if host.State == StateUnasked && !s.installed() {
		host.State = StateNotInstalled
	}
	return host, nil
}

// FirstRun sets mvmd up where garam never asked on this PC and mvmd is
// installed, which asks the owner for admin rights once, and answers
// the Host either way. It asks nothing again after the owner refused,
// or the PC answered no KVM: Enable does, when the owner asks.
func (s *Service) FirstRun(ctx context.Context) (Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	host, err := s.Host(ctx)
	if err != nil || host.State != StateUnasked {
		return host, err
	}
	return s.setUp(ctx)
}

// Enable sets mvmd up now, asking the owner for admin rights, as the
// owner asks when they turn protection on. Setup is safe to repeat, so
// a PC already set up is set up again and issued a new certificate.
func (s *Service) Enable(ctx context.Context) (Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.installed() {
		return Host{State: StateNotInstalled}, nil
	}
	return s.setUp(ctx)
}

// setUp runs setup and keeps what it came to.
func (s *Service) setUp(ctx context.Context) (Host, error) {
	host := setup(ctx, s.runner, s.mvmctl, s.login, s.now())
	if err := s.repository.Put(ctx, host); err != nil {
		return Host{}, err
	}
	return host, nil
}

// Renew renews the caller certificate of a PC set up where it is in its
// last 30 days, and keeps its new end. A PC not set up, or whose
// certificate is not due, is left alone.
func (s *Service) Renew(ctx context.Context) (Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	host, err := s.repository.Get(ctx)
	if err != nil || !host.Ready() {
		return host, err
	}
	renewed, err := renew(ctx, host, s.now())
	if err != nil || renewed.NotAfter.Equal(host.NotAfter) {
		return host, err
	}
	if err := s.repository.Put(ctx, renewed); err != nil {
		return host, err
	}
	return renewed, nil
}
