// Package pkexec asks the person at this PC for an administrator's
// password through polkit, before a step of remote use that takes the
// approval key (ADR-0447 section 1.3).
package pkexec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
)

// Confirmer asks by running a program that does nothing as the
// administrator, which polkit allows only after the password.
type Confirmer struct {
	// pkexec and nothing are the two programs, by whole paths so that no
	// search path picks another.
	pkexec, nothing string
	// worded is the package's own program that does nothing, and action
	// the polkit action that words the question for it.
	worded, action string
	// uid is who the app runs as.
	uid func() int
}

var _ remote.Confirmer = Confirmer{}

// The package's program and action (packaging/polkit).
const (
	wordedProgram = "/usr/lib/garam/garam-confirm"
	wordedAction  = "/usr/share/polkit-1/actions/sh.garam.remote.policy"
)

// New returns the Confirmer over the system's pkexec.
func New() Confirmer {
	return Confirmer{pkexec: "/usr/bin/pkexec", nothing: "/usr/bin/true", worded: wordedProgram, action: wordedAction, uid: os.Geteuid}
}

// program is what pkexec is to run: the package's own, so that the
// question says what it is for, or else nothing's. A PC has neither file
// of the package where its package is older than they are, which an
// update inside the app leaves, or where no package installed the app.
func (c Confirmer) program() string {
	for _, file := range []string{c.worded, c.action} {
		if _, err := os.Stat(file); err != nil {
			return c.nothing
		}
	}
	return c.worded
}

// Confirm implements remote.Confirmer. polkit words the question, the
// same for every act.
func (c Confirmer) Confirm(ctx context.Context, _ remote.Act) error {
	// polkit allows the administrator without a question, which is no
	// person's answer.
	if c.uid() == 0 {
		return remote.ErrAsAdministrator
	}
	// Without the internal agent a session with none that shows a window
	// is refused, never asked on a terminal nobody reads.
	cmd := exec.CommandContext(ctx, c.pkexec, "--disable-internal-agent", c.program()) //nolint:gosec // the programs are New's
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return errorx.Wrap(ctx.Err(), "wait for the password", errorx.KindCanceled)
	case err == nil:
		return nil
	// pkexec ends with 127 where nobody is allowed or could be asked, and
	// with 126 for a question that was closed.
	case errors.As(err, &exit) && exit.ExitCode() == 127:
		return remote.ErrNotAsked
	case errors.As(err, &exit):
		return remote.ErrNotConfirmed
	}
	return errorx.Wrap(errors.Join(remote.ErrCannotConfirm, err), "run pkexec", errorx.KindUnavailable)
}
