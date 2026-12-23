package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// claudeLoginMessage is what the place's Claude login says of itself: the daemon keeps no Claude
// credential and reads none, so the entry carries sign-in sessions alone (bot ADR 0077).
const claudeLoginMessage = "a Claude account is a Claude Code configuration folder the person signs in to; the daemon does not read the login and asks Claude Code whether it is signed in, and an account shows as expired when its provider refuses it"

// ClaudeSigner runs Claude Code's own sign-in, `claude auth login` with CLAUDE_CONFIG_DIR set to dir,
// and answers the address it printed. The person finishes the login in their browser, Claude Code
// writes it into dir itself, and the run ends by itself once they do; nothing the run writes is read
// (bot ADR 0077).
type ClaudeSigner interface {
	// SignInFolder starts the sign-in in dir. The run it answers is a LoginDeviceSignIn that shows no
	// code. An error means no sign-in started.
	SignInFolder(ctx context.Context, dir string) (LoginSignIn, error)
	// Status is Claude Code's own answer about the folder dir: LoginLoggedIn, LoginMissing,
	// LoginNotInstalled where there is no Claude Code to ask, or LoginUnknown where it answered
	// neither. It does not say that the provider still takes the login.
	Status(ctx context.Context, dir string) string
}

// claudeSignInLocked is the sign-in a session of a Claude account starts: Claude Code's own login in
// the account's folder. The default account is the PC's own folder, an id a folder the place holds,
// and NewAccount makes a folder first, which a sign-in that does not complete removes again. s.mu is
// held.
func (s *service) claudeSignInLocked(harness, account string) (func(context.Context) (LoginSignIn, error), error) {
	if s.guard != nil {
		return s.folderSignInLocked(harness, account)
	}
	store, err := s.accountsOf(harness)
	if err != nil {
		return nil, ErrClaudeSignIn
	}
	if account == v1alpha1.NewAccount {
		return func(ctx context.Context) (LoginSignIn, error) {
			// The folder is not listed, and so no Bot moves to it, until the sign-in completes.
			id, err := store.CreatePending("")
			if err != nil {
				return nil, errors.New("the account's folder could not be made")
			}
			dir, err := store.Folder(harness, id)
			if err != nil {
				_ = store.Remove(harness, id)
				return nil, errors.New("the account's folder could not be made")
			}
			run, err := s.opts.ClaudeSigner.SignInFolder(ctx, dir)
			if err != nil {
				_ = store.Remove(harness, id)
				return nil, err
			}

			return &claudeAccountRun{LoginDeviceSignIn: asDevice(run), s: s, store: store, harness: harness, account: id, made: id}, nil
		}, nil
	}
	dir, err := store.Folder(harness, account)
	if err != nil {
		return nil, fmt.Errorf("%w: the place holds no folder of account %q of %s", ErrNotFound, account, harness)
	}

	return func(ctx context.Context) (LoginSignIn, error) {
		run, err := s.opts.ClaudeSigner.SignInFolder(ctx, dir)
		if err != nil {
			return nil, err
		}

		return &claudeAccountRun{LoginDeviceSignIn: asDevice(run), s: s, store: store, harness: harness, account: account}, nil
	}, nil
}

// asDevice is run as the device sign-in a ClaudeSigner answers.
func asDevice(run LoginSignIn) LoginDeviceSignIn {
	if device, ok := run.(LoginDeviceSignIn); ok {
		return device
	}

	return codelessRun{run}
}

// codelessRun is a run that shows no code and ends by itself, as a ClaudeSigner's must; one that is
// not a device run is ended and fails its wait.
type codelessRun struct{ LoginSignIn }

func (codelessRun) UserCode() string { return "" }

func (c codelessRun) Wait(func()) error {
	c.End()

	return errors.New("the sign-in is not one that ends by itself")
}

// claudeAccountRun is a Claude sign-in in an account's folder. An account the run made is removed
// again where the sign-in does not complete; the folder of one that was held stays as it was.
type claudeAccountRun struct {
	LoginDeviceSignIn
	s       *service
	store   *accounts.Store
	harness string
	// account is the id of the account the run signs in, empty for the default one.
	account string
	// made is the id of the account this run made, empty for a folder that was held.
	made string

	mu   sync.Mutex
	done bool
}

// Wait waits for the person to finish the login: the daemon reads no login (bot ADR 0077, ADR
// 0097). A sign-in that does not complete removes the folder it made.
func (c *claudeAccountRun) Wait(verifying func()) error {
	if err := c.LoginDeviceSignIn.Wait(verifying); err != nil {
		c.discard()
		return err
	}
	c.mu.Lock()
	if c.made != "" {
		if err := c.store.Complete(c.harness, c.made); err != nil {
			c.mu.Unlock()
			c.discard()
			return errors.New("the account could not be listed after its sign-in")
		}
	}
	c.done = true
	c.mu.Unlock()
	account := c.account
	if account == "" {
		account = accounts.DefaultID
	}
	// First, so that nothing a task of the old login says from here on is of the new one, and what one said
	// until now goes with the sign-in.
	c.s.mu.Lock()
	c.s.signIns[c.harness+"/"+account]++
	c.s.mu.Unlock()
	// A new sign-in lifts the refusal of the old login.
	if err := c.store.SignedIn(c.harness, account); err != nil {
		c.s.log.Warn("a signed-in account was not marked ready", "harness", c.harness, "account", account, "error", err)
	}
	c.s.refreshClaudeLogin()
	c.s.afterAccountChange(c.harness)

	return nil
}

// End ends the run and removes the folder it made unless the sign-in completed. It takes no lock of
// the service: the session's end announces the change (LOGIN-8).
func (c *claudeAccountRun) End() {
	c.LoginDeviceSignIn.End()
	c.discard()
}

func (c *claudeAccountRun) discard() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.made == "" || c.done {
		return
	}
	_ = c.store.Remove(c.harness, c.made)
	c.made = ""
}

// ClaudeSubscriptionHosts are the destinations a Claude Code that signs in with a subscription
// reaches. A Machine of such a bot has exactly these on its destination list and no secret bound to
// any of them, so its egress gateway tunnels them without interception (bot ADR 0077, garamsh/garam#2733).
var ClaudeSubscriptionHosts = []string{"api.anthropic.com:443", "claude.ai:443", "console.anthropic.com:443", "platform.claude.com:443"}

// gatewayHostsOf is the destination list a bot's workspace is made with: the subscription hosts for a
// claude-code bot that signs in with a subscription, at a provider that serves a destination list, and
// none otherwise. A bot on an API key reaches its model through the LLM gateway and has no direct path
// to Anthropic.
func gatewayHostsOf(bot AccessBot, caps workspace.Capabilities) []string {
	if bot.Harness != hostworkspace.ClaudeHarness || bot.AuthKind != v1alpha1.AuthKindSubscription || !caps.GatewayHosts {
		return nil
	}

	return slices.Clone(ClaudeSubscriptionHosts)
}

// claudeStatus asks Claude Code about the folder of each account, and answers its answers by account
// id. It answers nil where the place runs no Claude sign-in, or runs it on login folders (LoginGuard). s.mu is not held: each answer is a run
// of Claude Code.
func (s *service) claudeStatus() ([]accounts.Account, map[string]string) {
	if s.opts.ClaudeSigner == nil || !s.accountEngine(hostworkspace.ClaudeHarness) || s.opts.Accounts.LoginFolders() {
		return nil, nil
	}
	list, err := s.opts.Accounts.List(hostworkspace.ClaudeHarness)
	if err != nil {
		return nil, nil
	}
	answers := map[string]string{}
	for _, a := range list {
		dir, err := s.opts.Accounts.Folder(hostworkspace.ClaudeHarness, a.ID)
		if err != nil {
			answers[a.ID] = v1alpha1.LoginMissing
			continue
		}
		answers[a.ID] = s.opts.ClaudeSigner.Status(context.Background(), dir)
	}

	return list, answers
}

// refreshClaudeLogin writes the state of the place's Claude login from claudeStatus (LOGIN-2).
func (s *service) refreshClaudeLogin() {
	list, answers := s.claudeStatus()
	if answers == nil {
		return
	}
	s.setClaudeLogin(claudeState(list, answers))
}

// claudeState is the state of the place's login over its accounts: signed in where any account is and
// none has refused it, expired where each signed-in one was refused.
func claudeState(list []accounts.Account, answers map[string]string) string {
	state := v1alpha1.LoginMissing
	for _, a := range list {
		switch answers[a.ID] {
		case v1alpha1.LoginNotInstalled:
			return v1alpha1.LoginNotInstalled
		case v1alpha1.LoginLoggedIn:
			if a.State != accounts.StateExpired {
				return v1alpha1.LoginLoggedIn
			}
			state = v1alpha1.LoginExpired
		case v1alpha1.LoginUnknown:
			if state == v1alpha1.LoginMissing {
				state = v1alpha1.LoginUnknown
			}
		}
	}

	return state
}

// setClaudeLogin replaces the state of the place's Claude login and tells a watcher of a change.
func (s *service) setClaudeLogin(state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.logins[hostworkspace.ClaudeHarness]
	if !ok || l.State == state {
		return
	}
	l.State = state
	s.changed(v1alpha1.ChangeLogin, hostworkspace.ClaudeHarness)
}
