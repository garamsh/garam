package bodyadapter

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"sync/atomic"
	"time"

	bodyv1 "github.com/garamsh/adam/sdk/go/contract/adam/body/v1beta1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

const (
	// changeWithin is Config.ChangeWithin where zero. It bounds each of the two halves of a change of conversation: that the one before has
	// ended, and that the core answers on the other.
	changeWithin = 30 * time.Second
	// endedFor is how long nobody has to listen on a folder's sockets before its programs have ended: more
	// than a program that ended by itself needs to be started again by body-hold, which follows the name of
	// the open folder every 50 ms.
	endedFor = 200 * time.Millisecond
	// sweepEvery is the wait between two sweeps of the folders.
	sweepEvery = time.Hour
)

// The sockets of a conversation's folder: the core's Body contract, and the launcher's.
const (
	bodySocket     = "body.sock"
	launcherSocket = "launcher.sock"
)

// Connect returns a client of the core that listens on socket, now or later, and what closes it.
type Connect func(socket string) (bodyv1.BodyServiceClient, func() error, error)

// opened is the conversation that is open: its folder and the core that runs on it.
type opened struct {
	folder string
	body   bodyv1.BodyServiceClient
	close  func() error
	// leaving is whether it is being closed, which may have to be gone on with by the next turn.
	leaving atomic.Bool
}

// conversation is the folder's name for the conversation name. A task that names none has one of its own, and
// so has a session without a home, over its tasks. No name of garam's leads to these.
func (s *session) conversation(name, task string) string {
	switch {
	case name != "":
		return conversationfolder.Of(name)
	case s.home:
		return conversationfolder.Of("task\x00" + task)
	default:
		return conversationfolder.Of("session\x00" + s.id)
	}
}

// take returns the record of folder, which is made where there is none, where what is there does not check
// and where it is due. kind is a new one's. The caller holds a.changing.
func (a *Adapter) take(ctx context.Context, folder string, kind kind) (*record, error) {
	held, err := a.folders.read(folder)
	switch {
	case errors.Is(err, errBroken):
		a.cfg.Log.Error("a conversation's folder does not check, and the conversation begins anew", "folder", folder, "error", err)
	case err != nil:
		return nil, err
	case held != nil && !a.folders.due(*held):
		return held, nil
	}
	if now := a.now.Load(); now != nil && now.folder == folder {
		if err := a.leave(ctx); err != nil {
			return nil, err
		}
	}
	if err := a.folders.setAside(folder); err != nil {
		return nil, err
	}
	made, err := a.folders.make(folder, kind)
	if err != nil {
		return nil, err
	}

	return &made, a.folders.deleteAside(folder)
}

// open opens folder, and returns once its core answers. The caller holds a.changing.
func (a *Adapter) open(ctx context.Context, folder string) (*opened, error) {
	if now := a.now.Load(); now != nil && now.folder == folder && !now.leaving.Load() {
		return now, nil
	}
	if err := a.leave(ctx); err != nil {
		return nil, err
	}
	now, err := a.join(folder)
	if err != nil {
		return nil, err
	}
	a.now.Store(now)
	if err := conversationfolder.SetCurrent(a.cfg.Folder, folder); err != nil {
		now.leaving.Store(true)
		return nil, fmt.Errorf("name the open conversation: %w", err)
	}
	starting, cancel := context.WithTimeout(ctx, a.cfg.ChangeWithin)
	defer cancel()
	for {
		_, err := now.body.GetStatus(starting, &bodyv1.GetStatusRequest{})
		if err == nil || status.Code(err) == codes.Unimplemented {
			return now, nil
		}
		select {
		case <-starting.Done():
			// What does not start is not left to be started again and again.
			closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.cfg.ChangeWithin)
			defer cancel()
			if left := a.leave(closing); left != nil {
				a.cfg.Log.Error("a conversation that did not open is not closed", "error", left)
			}

			return nil, fmt.Errorf("the body did not open the conversation within %s: %w", a.cfg.ChangeWithin, err)
		case <-time.After(endedFor / 4):
		}
	}
}

// join returns folder as the open one.
func (a *Adapter) join(folder string) (*opened, error) {
	body, closing, err := a.cfg.Connect(filepath.Join(a.cfg.Folder, folder, bodySocket))
	if err != nil {
		return nil, fmt.Errorf("connect to the body: %w", err)
	}

	return &opened{folder: folder, body: body, close: closing}, nil
}

// leave closes the open conversation. A run of it that this process has not seen to its end is ended first.
// Then the core has to have ended, which ends the parts, and the launcher. The caller holds a.changing.
func (a *Adapter) leave(ctx context.Context) error {
	now := a.now.Load()
	if now == nil {
		return nil
	}
	settled := a.settled.Load()
	if !settled && !now.leaving.Load() {
		// A core that does not answer starts nothing more once it has ended, which is waited for below.
		one, cancel := context.WithTimeout(ctx, callWithin)
		if _, err := now.body.Halt(one, &bodyv1.HaltRequest{Reason: endReason}); err != nil {
			a.cfg.Log.Warn("the body did not take the end of a run", "error", err)
		}
		cancel()
	}
	now.leaving.Store(true)
	if err := conversationfolder.SetCurrent(a.cfg.Folder, ""); err != nil {
		return fmt.Errorf("name no open conversation: %w", err)
	}
	ending, cancel := context.WithTimeout(ctx, a.cfg.ChangeWithin)
	defer cancel()
	for _, socket := range []string{bodySocket, launcherSocket} {
		if err := ended(ending, filepath.Join(a.cfg.Folder, now.folder, socket)); err != nil {
			return fmt.Errorf("the body did not close the conversation before within %s: %w", a.cfg.ChangeWithin, err)
		}
	}
	if !settled {
		one, cancel := context.WithTimeout(ctx, endWithin)
		defer cancel()
		if err := a.endAtComputer(one); err != nil {
			return err
		}
		a.settled.Store(true)
	}
	a.now.Store(nil)
	if err := now.close(); err != nil {
		a.cfg.Log.Warn("the connection to a body's core did not close", "error", err)
	}

	return nil
}

// endAtComputer ends what a run may have left at the computer, which is every process there.
func (a *Adapter) endAtComputer(ctx context.Context) error {
	if err := a.cfg.Computer.EndProcesses(ctx); err != nil {
		return fmt.Errorf("end the computer's processes: %w", err)
	}

	return nil
}

// ended returns nil once nobody has listened on socket for endedFor.
func ended(ctx context.Context, socket string) error {
	var dialer net.Dialer
	quiet := time.Now()
	for {
		conn, err := dialer.DialContext(ctx, "unix", socket)
		if err == nil {
			_ = conn.Close()
			quiet = time.Now()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Since(quiet) >= endedFor {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(endedFor / 8):
		}
	}
}

// sweep deletes the folders that are due. It does nothing while a conversation is being changed or a task
// runs in one that is due.
func (a *Adapter) sweep(ctx context.Context) {
	if !a.changing.TryLock() {
		return
	}
	defer a.changing.Unlock()
	open := ""
	if now := a.now.Load(); now != nil {
		open = now.folder
		held, err := a.folders.read(open)
		if err == nil && held != nil && a.folders.due(*held) && a.settled.Load() {
			if err := a.leave(ctx); err != nil {
				a.cfg.Log.Error("a conversation that is due is not closed", "error", err)
			} else {
				open = ""
			}
		}
	}
	if err := a.folders.sweep(open); err != nil {
		a.cfg.Log.Error("folders of conversations are not deleted", "error", err)
	}
}
