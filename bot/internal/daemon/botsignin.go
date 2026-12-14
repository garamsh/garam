package daemon

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/workspacelogin"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// WorkspaceSigner signs Claude Code in inside a Bot's own workspace (LOGIN-11, bot ADR 0079): the
// sign-in of a container or mvmd Bot, whose login lives in its workspace and which the daemon neither
// reads nor copies (bot ADR 0077).
type WorkspaceSigner interface {
	// Prepare finds the Bot's workspace and answers what starts the sign-in in it. It refuses a Bot
	// with no home (ErrNoHome) and one whose workspace does not run (ErrWorkspaceStopped), so no
	// session is made for either. The run it starts is a LoginSignIn whose URL is the address Claude
	// Code printed and whose Code hands it the code the person pasted.
	Prepare(ctx context.Context, bot string) (func(context.Context) (LoginSignIn, error), error)
}

// SetWorkspaceSigner records what signs a Bot's workspace in (LOGIN-11). It adds no login: a place that
// keeps no Claude login serves a Bot's session on a login it does not keep, since a Bot signs in inside
// its workspace and needs no Claude account of the PC. The providers are linked after the service is
// made.
func (s *service) SetWorkspaceSigner(signer WorkspaceSigner) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signer = signer
}

// botSignerOf is the signer for a session of harness that names bot, or the refusal of a session that
// cannot be made (LOGIN-11): another harness than claude-code, a Bot the place does not hold or one of
// another harness, a place that links no provider.
func (s *service) botSignerOf(harness, bot string) (WorkspaceSigner, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if harness != hostworkspace.ClaudeHarness {
		return nil, fmt.Errorf("%w: %s's login signs in no Bot's workspace", ErrInvalidRequest, harness)
	}
	var declared *declaration.Bot
	if object := s.objects[v1alpha1.KindBot+"/"+bot]; object != nil {
		declared, _ = object.value.(*declaration.Bot)
	}
	if declared == nil || !s.assignedLocked(bot) {
		return nil, fmt.Errorf("%w: no object %s/%s", ErrNotFound, v1alpha1.KindBot, bot)
	}
	if declared.Spec.Agent.Harness != hostworkspace.ClaudeHarness {
		return nil, fmt.Errorf("%w: %s runs %s, not Claude Code", ErrInvalidRequest, bot, declared.Spec.Agent.Harness)
	}
	if s.signer == nil {
		return nil, fmt.Errorf("%w: this place links no workspace provider to sign a Bot in through", ErrNoHome)
	}

	return s.signer, nil
}

// Timings of a sign-in in a workspace.
const (
	// botAddressWait is how long Claude Code has to print its address.
	botAddressWait = 30 * time.Second
	// botCodeWait is how long Claude Code has to report itself signed in after it was given the code.
	botCodeWait = 45 * time.Second
	botCodePoll = time.Second
)

// NewWorkspaceSigner is the signer of the Bots svc runs, in their workspaces, which providers hold. The
// workspace is found as a Bot's memory is (MEM-1), and Claude Code runs in it through interface 3's
// Exec, so no provider needs a standard input for it.
func NewWorkspaceSigner(svc Service, providers []WorkspaceProvider) WorkspaceSigner {
	return &workspaceSigner{home: newMemory(svc, providers), config: workspacelogin.Config{}, wait: botCodeWait}
}

type workspaceSigner struct {
	home   *memory
	config workspacelogin.Config
	wait   time.Duration
}

func (w *workspaceSigner) Prepare(ctx context.Context, bot string) (func(context.Context) (LoginSignIn, error), error) {
	provider, name, err := w.home.homeOf(ctx, bot)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) (LoginSignIn, error) {
		sign, err := workspacelogin.Start(ctx, provider, name, w.config)
		if err != nil {
			return nil, errors.New("the sign-in of Claude Code could not be started in the Bot's workspace")
		}
		address, err := sign.Address(ctx, botAddressWait)
		if err != nil {
			_ = sign.Cancel(context.WithoutCancel(ctx))
			return nil, errors.New("no sign-in address was printed by Claude Code in the Bot's workspace")
		}

		return newWorkspaceRun(sign, address, w.wait), nil
	}, nil
}

// workspaceRun is Claude Code's sign-in running in a Bot's workspace. The login it makes is written by
// Claude Code in the workspace, so the daemon holds no digest of it and writes no store (LOGIN-11).
type workspaceRun struct {
	sign    *workspacelogin.SignIn
	address string
	wait    time.Duration

	mu    sync.Mutex
	ended bool
	// stop ends the waits of Code when the run ends.
	stop context.CancelFunc
	ctx  context.Context
}

func newWorkspaceRun(sign *workspacelogin.SignIn, address string, wait time.Duration) *workspaceRun {
	ctx, stop := context.WithCancel(context.Background())

	return &workspaceRun{sign: sign, address: address, wait: wait, ctx: ctx, stop: stop}
}

func (r *workspaceRun) URL() string { return r.address }

// Code hands Claude Code the code, then asks it whether the workspace is signed in, until it says so
// or the wait ends. The answers it gives carry nothing the daemon shows (LOGIN-7).
func (r *workspaceRun) Code(code string) (string, error) {
	ctx, cancel := context.WithTimeout(r.ctx, r.wait+time.Minute)
	defer cancel()
	if err := r.sign.SubmitCode(ctx, code); err != nil {
		r.End()
		return "", errors.New("the code could not be handed to Claude Code: its sign-in is no longer running")
	}
	deadline := time.Now().Add(r.wait)
	for {
		signedIn, err := r.sign.SignedIn(ctx)
		if err == nil && signedIn {
			r.End()
			return "", nil
		}
		if time.Now().After(deadline) {
			r.End()
			return "", errors.New("the workspace was not reported signed in by Claude Code after the code; start a new sign-in")
		}
		select {
		case <-ctx.Done():
			return "", errors.New("the sign-in ended before Claude Code reported the workspace signed in")
		case <-time.After(botCodePoll):
		}
	}
}

// End ends Claude Code's login in the workspace. It answers true: the run writes no store of the
// daemon's, so a cancel always stops it.
func (r *workspaceRun) End() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.ended {
		r.ended = true
		r.stop()
		_ = r.sign.Cancel(context.WithoutCancel(context.Background()))
	}

	return true
}
