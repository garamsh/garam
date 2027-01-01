package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
)

// LinuxService is the page's hold on garam's Linux on a Mac (ADR-0477).
// A PC that has none binds it not.
type LinuxService struct {
	// ctx ends with the app. A set-up goes on past the call that began it.
	ctx   context.Context
	setup *linuxsetup.Setup
	// settings opens the system's settings at the login items.
	settings func() error
}

// NewLinuxService returns the service over setup, whose set-ups end with
// ctx.
func NewLinuxService(ctx context.Context, setup *linuxsetup.Setup, settings func() error) *LinuxService {
	return &LinuxService{ctx: ctx, setup: setup, settings: settings}
}

// Status is how far garam's Linux is.
func (s *LinuxService) Status(ctx context.Context) linuxsetup.Status { return s.setup.Status(ctx) }

// SetUp brings the system and starts the Linux. It returns at once.
func (s *LinuxService) SetUp() { s.setup.SetUp(s.ctx) }

// Cancel ends a set-up that is under way. What was brought is kept.
func (s *LinuxService) Cancel() { s.setup.Cancel() }

// Login says whether the Linux starts at sign-in.
func (s *LinuxService) Login() linuxsetup.LoginState { return s.setup.Login.State() }

// SetLogin keeps the person's choice of that.
func (s *LinuxService) SetLogin(on bool) error { return s.setup.SetLogin(on) }

// Holds is what RemoveAll would remove.
func (s *LinuxService) Holds(ctx context.Context) (linuxsetup.Holds, error) {
	return s.setup.Holds(ctx)
}

// RemoveAll removes the bots of this PC and all that garam's Linux has on
// it. A page that is left does not end it part way.
func (s *LinuxService) RemoveAll(ctx context.Context) error {
	return s.setup.RemoveAll(context.WithoutCancel(ctx))
}

// SignInAnew puts the logins' disk of another key aside and starts on a
// new one.
func (s *LinuxService) SignInAnew() error { return s.setup.SignInAnew(s.ctx) }

// Disk is the largest size of the disk the bots work on.
func (s *LinuxService) Disk() (linuxsetup.Disk, error) { return s.setup.Disk() }

// Grow makes that disk larger.
func (s *LinuxService) Grow(size int64) error { return s.setup.Grow(s.ctx, size) }

// OpenLoginSettings opens where the person allows a login item that the
// system holds back.
func (s *LinuxService) OpenLoginSettings() error { return s.settings() }

// OldLogins is a disk of the logins that was put aside for a new one.
type OldLogins struct {
	Name  string    `json:"name"`
	At    time.Time `json:"at"`
	Bytes int64     `json:"bytes"`
}

// OldLogins are those that are still here.
func (s *LinuxService) OldLogins() ([]OldLogins, error) {
	aside, err := s.setup.Aside()
	if err != nil {
		return nil, err
	}
	old := make([]OldLogins, len(aside))
	for i, a := range aside {
		old[i] = OldLogins{Name: a.Name, At: a.At, Bytes: a.Bytes}
	}
	return old, nil
}

// RemoveOldLogins removes the one of name.
func (s *LinuxService) RemoveOldLogins(name string) error { return s.setup.RemoveAside(name) }
