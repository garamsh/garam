package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// folderLoginMessage is what the place's login of an engine with login folders says of itself.
const folderLoginMessage = "the person signs in once for each account; the engine keeps the login, and the daemon reads none of it and asks the engine whose it is"

// SetLoginFolders has the place's Bots run on the login folders of the provider p under its guard, and
// the place serve the sign-ins to them. The providers are linked after the service is made.
func (s *service) SetLoginFolders(p *WorkspaceProvider) {
	guard := p.Guard
	s.mu.Lock()
	s.guard, s.moves, s.modelKeys, s.loginProvider = guard, p.Logins, p.EgressGateway, p.Name
	var harnesses []string
	for harness := range hostworkspace.Profiles {
		if s.accountEngine(harness) {
			harnesses = append(harnesses, harness)
			s.logins[harness] = &login{Login: v1alpha1.Login{Harness: harness, State: v1alpha1.LoginUnknown, Message: folderLoginMessage}}
		}
	}
	s.mu.Unlock()
	if p.Logins != nil {
		p.Logins.tell(func(harness string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.changed(v1alpha1.ChangeLogin, harness)
		})
	}
	guard.expire = s.signInNeeded
	guard.named = func(harness, account, owner string, said LoginOwner) bool {
		news := s.loginNamed(harness, account, owner, said)
		if len(said.Usage) > 0 {
			guard.work.Go(func() { s.keepUsage(harness) })
		}

		return news
	}
	guard.back = func(harness string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.wakeLocked(harness)
	}
	guard.told = func(harness string) {
		s.refreshFolderLogin(harness)
		s.afterAccountChange(harness)
	}
	for _, harness := range harnesses {
		s.dropEmails(harness, guard)
		s.matchGuard(harness, guard)
		s.dropUnfinished(harness, guard)
		s.fillLogins(harness, guard)
		s.settleInUse(harness, guard, "")
		s.refreshFolderLogin(harness)
		guard.lookFit(harness)
		list, err := s.opts.Accounts.List(harness)
		if err != nil {
			continue
		}
		// So that the person is asked for a sign-in before a Bot meets that there is none.
		for _, a := range list {
			if s.neverSignedIn(harness, a.ID) {
				guard.look(harness, a.ID)
			}
		}
	}
}

// dropEmails drops the emails of the harness's accounts that a login before gave and a daemon that ended
// could not drop.
func (s *service) dropEmails(harness string, guard *LoginGuard) {
	list, err := s.opts.Accounts.List(harness)
	if err != nil {
		s.log.Warn("the accounts of an engine could not be read", "harness", harness, "error", err)
		return
	}
	for _, a := range list {
		if err := guard.withOwner(harness, a.ID, func(owner string) error { return s.opts.Accounts.EmailOf(harness, a.ID, owner) }); err != nil {
			s.log.Warn("the email of a login before was not dropped", "harness", harness, "account", a.ID, "error", err)
		}
	}
}

// loginNamed keeps what the engine said of the account whose login it holds, and answers whether any is
// news. A sign-in, of which it is told no owner, drops the email of the one before.
func (s *service) loginNamed(harness, account, owner string, said LoginOwner) bool {
	var named, used bool
	var err error
	if said.Email != "" || owner == "" {
		if named, err = s.opts.Accounts.Email(harness, account, owner, said.Email); err != nil {
			s.log.Warn("the email of an account was not kept", "harness", harness, "account", account, "error", err)
		}
	}
	if len(said.Usage) > 0 {
		now := s.clock()
		for i := range said.Usage {
			said.Usage[i].AsOf = now
		}
		if used, err = s.opts.Accounts.Used(harness, account, said.Usage); err != nil {
			s.log.Warn("what an engine said of its account's usage was not kept", "harness", harness, "account", account, "error", err)
		}
	}

	return named || used
}

// matchGuard marks the harness's accounts as the guard knows them, where a daemon ended after the guard
// kept a refusal or a sign-in and before the account was marked.
func (s *service) matchGuard(harness string, guard *LoginGuard) {
	for _, account := range guard.unlisted(harness) {
		if err := s.signedIn(harness, account, guard); err != nil {
			s.log.Warn("an account that was signed in to was not marked", "harness", harness, "account", account, "error", err)
		}
	}
	// Last, since a login refused after its sign-in needs another one.
	for account := range guard.Refused(harness) {
		s.signInNeeded(harness, account)
	}
}

// dropUnfinished removes what a daemon that was killed left of sign-ins that made no account: an account
// that is not listed and has no login of the person's, and the folder of a sign-in to none the place
// holds. That of a sign-in to an account that is held stays until the next one to it.
func (s *service) dropUnfinished(harness string, guard *LoginGuard) {
	held, pending, err := s.opts.Accounts.Known(harness)
	if err != nil {
		s.log.Warn("the accounts of an engine could not be read", "harness", harness, "error", err)
		return
	}
	signedIn := guard.unlisted(harness)
	for _, account := range pending {
		if slices.Contains(signedIn, account) {
			// It was signed in to, and could not be listed yet.
			held = append(held, account)
			continue
		}
		if err := guard.forget(harness, account, func() error { return s.opts.Accounts.Remove(harness, account) }); err != nil {
			s.log.Warn("an account whose sign-in did not end was not removed", "harness", harness, "account", account, "error", err)
			held = append(held, account)
		}
	}
	if err := guard.opts.Engine.DropSignIns(context.Background(), harness, func(account string) bool { return slices.Contains(held, account) }); err != nil {
		s.log.Warn("what a sign-in left could not be looked for", "harness", harness, "error", err)
	}
}

// fillLogins keeps of each account that was signed in to and whose record is from before the kind of its
// login was kept which that is, as its login folder tells.
func (s *service) fillLogins(harness string, guard *LoginGuard) {
	list, err := s.opts.Accounts.List(harness)
	if err != nil {
		s.log.Warn("the accounts of an engine could not be read", "harness", harness, "error", err)
		return
	}
	for _, a := range list {
		if s.opts.Accounts.LoginOf(harness, a.ID) != "" || !guard.SignedInOnce(harness, a.ID) {
			continue
		}
		login := accounts.LoginSubscription
		if guard.opts.Engine.Console(harness, a.ID) {
			login = accounts.LoginConsole
		}
		if err := s.opts.Accounts.SetLogin(harness, a.ID, login); err != nil {
			s.log.Warn("what an account is signed in with was not kept", "harness", harness, "account", a.ID, "error", err)
		}
	}
}

// signedIn lists the account where a sign-in made it, and marks it ready.
func (s *service) signedIn(harness, account string, guard *LoginGuard) error {
	// First, so that no Bot goes on with a Console account before it is known for one.
	if err := s.opts.Accounts.SetLogin(harness, account, guard.signedInWith(harness, account)); err != nil {
		return errors.New("what the account is signed in with could not be kept")
	}
	if err := s.opts.Accounts.Complete(harness, account); err != nil && !errors.Is(err, accounts.ErrNotFound) {
		return errors.New("the account could not be listed after its sign-in")
	}
	if err := s.opts.Accounts.SignedIn(harness, account); err != nil {
		return errors.New("the account could not be marked ready after its sign-in")
	}
	if err := guard.listed(harness, account); err != nil {
		return errors.New("the account's sign-in could not be noted")
	}
	s.settleInUse(harness, guard, account)

	return nil
}

// settleInUse has the first account that was signed in to be the one in use, where the person chose none:
// the engine's own, which every place has, may never be. now is the account the person just signed in to,
// empty for none.
func (s *service) settleInUse(harness string, guard *LoginGuard, now string) {
	list, err := s.opts.Accounts.List(harness)
	var signedIn []string
	for _, a := range list {
		if guard.SignedInOnce(harness, a.ID) {
			signedIn = append(signedIn, a.ID)
		}
	}
	if err := errors.Join(err, s.opts.Accounts.Settle(harness, signedIn, now)); err != nil {
		s.log.Warn("the account in use was not kept", "harness", harness, "error", err)
	}
}

// heldBackLocked answers the account whose refused login the Bot waits for a sign-in to rather than run
// on another, and none where it waits for none: it is the account the Bot runs on but for a usage limit, or
// the Bot ran there and may have been what changed the login, though it is to run on another account since.
// It waits for none the person had the Bots leave (accounts.Store.Use), and passes over one it never ran on.
// s.mu is held.
func (s *service) heldBackLocked(bot *declaration.Bot, order []accounts.Account) string {
	if s.guard == nil {
		return ""
	}
	refused := s.guard.Refused(bot.Spec.Agent.Harness)
	if len(order) > 0 {
		if _, ok := refused[order[0].ID]; ok {
			return order[0].ID
		}
	}
	reach, err := s.opts.Accounts.Reach(bot.Spec.Agent.Harness, s.wantedLocked(bot))
	if err != nil {
		s.log.Warn("the accounts of an engine could not be read", "harness", bot.Spec.Agent.Harness, "error", err)
		return ""
	}
	for _, a := range reach {
		if bots, ok := refused[a.ID]; ok && (s.using[bot.Name] == a.ID || slices.Contains(bots, bot.Name)) {
			return a.ID
		}
	}

	return ""
}

// goesOnLocked reports whether the Bot runs on an account that is good, whatever became of the account it
// left for that one: it waits there no sooner than its workspace is asked for again. s.mu is held.
func (s *service) goesOnLocked(bot *declaration.Bot) bool {
	harness, using := bot.Spec.Agent.Harness, s.using[bot.Name]
	if s.guard == nil || using == "" || s.held[bot.Name] || s.guard.Doubted(harness, using) {
		return false
	}
	if _, refused := s.guard.Refused(harness)[using]; refused {
		return false
	}
	order, err := s.opts.Accounts.Ordered(harness, s.wantedLocked(bot), taskModel(bot))

	return err == nil && slices.ContainsFunc(order, func(a accounts.Account) bool { return a.ID == using && a.State == accounts.StateReady })
}

// heldLocked notes whether the Bot was refused an account when its workspace was last asked for, and
// where it was, that its task in hand does not run. s.mu is held.
func (s *service) heldLocked(name string, held bool) {
	if !held {
		delete(s.held, name)
		return
	}
	s.held[name] = true
	s.taskHeldLocked(name)
}

// taskHeldLocked notes that the Bot's task in hand does not run: the Bot waits for its login. s.mu is
// held.
func (s *service) taskHeldLocked(name string) {
	if ran, ok := s.ranOn[name]; ok {
		ran.letRun = false
		s.ranOn[name] = ran
	}
}

// signInNeeded has no Bot choose the account until the person signs in to it.
func (s *service) signInNeeded(harness, account string) {
	if err := s.opts.Accounts.Expire(harness, account); err != nil {
		s.log.Warn("an account that needs a sign-in was not marked", "harness", harness, "account", account, "error", err)
	}
}

// LoginWaits asks about the account the Bot uses before it is given a task. The task it lets run is noted
// to run on that account's login of now.
func (s *service) LoginWaits(ctx context.Context, name string) string {
	s.mu.Lock()
	guard, account := s.guard, s.using[name]
	bot, ok := s.botLocked(name)
	if !ok || guard == nil || account == "" {
		s.mu.Unlock()
		why, _ := s.confinedWaits(ctx, name, "")
		return why
	}
	harness := bot.Spec.Agent.Harness
	signIns := guard.signInsTo(harness, account)
	s.mu.Unlock()
	why, _ := s.loginWaits(ctx, name, account)
	s.mu.Lock()
	defer s.mu.Unlock()
	if why != "" {
		s.taskHeldLocked(name)
		return why
	}
	if s.using[name] != account || guard.signInsTo(harness, account) != signIns {
		return "the bot's account changed meanwhile"
	}
	if ran, ok := s.ranOn[name]; ok {
		if err := s.opts.Accounts.Back(harness, account, s.wantedLocked(bot)); err != nil {
			s.log.Warn("that a Bot runs on an account again was not kept", "bot", name, "account", account, "error", err)
		}
		s.ranOn[name] = taskAccount{task: ran.task, account: account, model: taskModel(bot), signIns: signIns, letRun: true}
		s.keepTaskAccountLocked(name, account, taskModel(bot))
		s.runsOnLocked(bot, account)
	}

	return ""
}

// runsOnLocked notes with the Bot's message in hand which account it runs on. s.mu is held.
func (s *service) runsOnLocked(decl *declaration.Bot, account string) {
	id := s.activity[decl.Name].message()
	if !bot.ValidTaskID(id) {
		return
	}
	home, err := s.opts.Accounts.Home(decl.Spec.Agent.Harness, s.wantedLocked(decl))
	if err == nil {
		var records *bot.MessageRecords
		if records, err = s.recordsLocked(decl.Name); err == nil {
			err = records.RunsOn(id, account, home, s.opts.Accounts.Auto(decl.Spec.Agent.Harness))
		}
	}
	if err != nil {
		s.log.Warn("the account a message runs on was not noted", "bot", decl.Name, "message", id, "error", err)
	}
}

// loginWaits answers why the Bot does not run on the account: its provider refused the login, or the
// guard does not let it run. login is set where it waits for the login itself, for a sign-in or for the
// engine to say that it is good or that it keeps the Bot confined, and not for another reason.
func (s *service) loginWaits(ctx context.Context, name, account string) (why string, login bool) {
	s.mu.Lock()
	guard := s.guard
	bot, ok := s.botLocked(name)
	s.mu.Unlock()
	if guard == nil || !ok {
		return "", false
	}
	harness := bot.Spec.Agent.Harness
	list, err := s.opts.Accounts.List(harness)
	if err != nil {
		return "the accounts of the engine cannot be read", false
	}
	// One removed while its Bot's task ran on is asked nothing of, which would make its login folder again.
	if !slices.ContainsFunc(list, func(a accounts.Account) bool { return a.ID == account && a.State != accounts.StateExpired }) {
		return needsSignIn, true
	}

	if why, login := guard.checkFor(ctx, harness, account, name); why != "" {
		return why, login
	}

	if why := s.otherWaits(name, account); why != "" {
		return why, false
	}

	return s.confinedWaits(ctx, name, account)
}

// otherWaits answers why the Bot does not run on the account though the login is good: it is to run on
// another now, since this one rests, the person chose another, or the rest of the one it left ended. It is
// moved there, where it can run on one.
func (s *service) otherWaits(name, account string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	bot, ok := s.botLocked(name)
	if !ok {
		return ""
	}
	choice, err := s.accountChoiceLocked(bot)
	switch {
	case err != nil:
		return "the accounts of the engine cannot be read"
	case choice.ID == account, choice.ID == "" && s.goesOnLocked(bot):
		return ""
	case choice.ID != "":
		s.moveBotLocked(bot)
		return "the bot goes on with another account"
	case choice.ResumesAt != nil:
		return "the account rests"
	default:
		return needsSignIn
	}
}

func (s *service) neverSignedIn(harness, account string) bool {
	s.mu.Lock()
	guard := s.guard
	s.mu.Unlock()

	return guard != nil && !guard.SignedInOnce(harness, account)
}

// refreshFolderLogin writes the state of the place's login of the harness from its accounts (LOGIN-2):
// signed in where any is, one whose engine has not said for long whose it is included, expired where one was, and missing where none has been; not installed or
// unsupported where the engine can run on none of them.
func (s *service) refreshFolderLogin(harness string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshFolderLoginLocked(harness)
}

func (s *service) refreshFolderLoginLocked(harness string) {
	list, err := s.opts.Accounts.List(harness)
	if err != nil {
		s.log.Warn("the accounts of an engine could not be listed", "harness", harness, "error", err)
		return
	}
	state := v1alpha1.LoginMissing
	for _, a := range list {
		// A Bot's own login is none of the place's.
		if a.Bot != "" || s.guard != nil && !s.guard.SignedInOnce(harness, a.ID) {
			continue
		}
		if a.State != accounts.StateExpired {
			state = v1alpha1.LoginLoggedIn
			break
		}
		state = v1alpha1.LoginExpired
	}
	if s.guard != nil {
		switch why := s.guard.unfitted(harness); {
		case errors.Is(why, ErrNoEngine):
			state = v1alpha1.LoginNotInstalled
		case why != nil:
			state = v1alpha1.LoginUnsupported
		}
	}
	if l, ok := s.logins[harness]; ok && l.State != state {
		l.State = state
		s.changed(v1alpha1.ChangeLogin, harness)
	}
}

// folderSignInLocked is the sign-in a session of an engine with login folders starts. An account made
// for it is removed again where it does not complete. s.mu is held.
// ownerUID, where it is not empty, is the identity of the Bot whose own login a new account is.
func (s *service) folderSignInLocked(harness, account, method, ownerUID string) (func(context.Context) (LoginSignIn, error), error) {
	served := method == "" ||
		method == v1alpha1.MethodConsole && harness == hostworkspace.ClaudeHarness ||
		method == v1alpha1.MethodBrowser && harness == hostworkspace.CodexHarness
	if !served {
		return nil, fmt.Errorf("%w: %s has no sign-in %q", ErrInvalidRequest, harness, method)
	}
	store, err := s.accountsOf(harness)
	if err != nil {
		return nil, err
	}
	made := account == v1alpha1.NewAccount
	if account == "" {
		account = accounts.DefaultID
	}
	if made && harness != hostworkspace.ClaudeHarness {
		return nil, fmt.Errorf("%w: the place keeps one account of %s", ErrInvalidRequest, harness)
	}
	list, err := store.List(harness)
	if err != nil {
		return nil, accountError(err)
	}
	if !made && !slices.ContainsFunc(list, func(a accounts.Account) bool { return a.ID == account }) {
		return nil, fmt.Errorf("%w: the place holds no account %q of %s", ErrNotFound, account, harness)
	}
	guard := s.guard

	return func(ctx context.Context) (LoginSignIn, error) {
		id := account
		if made {
			create := func() (string, error) { return store.CreatePending("") }
			if ownerUID != "" {
				create = func() (string, error) { return store.CreatePendingOwn(ownerUID) }
			}
			if id, err = create(); err != nil {
				return nil, errors.New("the account could not be made")
			}
		}

		return guard.signIn(ctx, harness, id, method, func() bool { return store.Holds(harness, id) }, func(signedIn bool) error {
			if !signedIn {
				if made {
					return store.Remove(harness, id)
				}
				return nil
			}
			// The Bot may have been deleted, or be one that runs isolated whatever is asked, since the
			// session began. What it was signed in with is then thrown away.
			if ownerUID != "" && !s.takesOwnLogin(harness, ownerUID) {
				if err := guard.forget(harness, id, func() error { return store.Remove(harness, id) }); err != nil {
					return err
				}
				return errors.New("the bot takes no login of its own any more")
			}
			if err := s.signedIn(harness, id, guard); err != nil {
				return err
			}
			s.refreshFolderLogin(harness)
			s.afterAccountChange(harness)

			return nil
		})
	}, nil
}

// EngineFetched has the sign-ins ask anew whether the harness's engine takes them, which it did not
// while it was not there.
func (s *service) EngineFetched(harness string) {
	s.mu.Lock()
	guard := s.guard
	s.mu.Unlock()
	if guard != nil {
		guard.lookFit(harness)
	}
}
