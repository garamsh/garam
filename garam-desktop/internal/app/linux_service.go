package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
)

// LinuxService is the page's hold on garam's Linux on a Mac (ADR-0477).
// A PC that has none binds it not.
type LinuxService struct {
	// ctx ends with the app. A set-up goes on past the call that began it.
	ctx   context.Context
	setup *linuxsetup.Setup
}

// NewLinuxService returns the service over setup, whose set-ups end with
// ctx.
func NewLinuxService(ctx context.Context, setup *linuxsetup.Setup) *LinuxService {
	return &LinuxService{ctx: ctx, setup: setup}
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
