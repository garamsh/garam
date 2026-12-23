package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// reasonAuthExhausted is the reason of a Bot whose engine has no account it can use now: each one
// rests at its usage limit or was refused by its provider (bot ADR 0070).
const reasonAuthExhausted = "AuthExhausted"

// AccountSwitcher is a workspace provider that can seed the running workspaces of a Bot from another
// engine account (hostworkspace.Provider is one).
type AccountSwitcher interface {
	SwitchAccount(ctx context.Context, bot, id string) (int, error)
}

// SetAccountSwitchers records the providers whose running workspaces the daemon seeds from the next
// account where the one a Bot ran on reached its limit or was refused. The providers are linked after
// the service is made.
func (s *service) SetAccountSwitchers(switchers []AccountSwitcher) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.switchers = slices.Clone(switchers)
}

// accountEngine reports whether the harness's login is kept as accounts: the place holds the
// accounts, and the harness is an engine the daemon copies a login of.
func (s *service) accountEngine(harness string) bool {
	if s.opts.Accounts == nil {
		return false
	}

	return s.opts.Accounts.Keeps(harness)
}

// accountChoiceLocked is the account the Bot runs on now, from its declared list and the place's
// order, and when the first resting one resumes where none is usable. s.mu is held.
func (s *service) accountChoiceLocked(bot *declaration.Bot) (accounts.Choice, error) {
	order, err := s.opts.Accounts.Ordered(bot.Spec.Agent.Harness, bot.Spec.Agent.Accounts)
	if err != nil {
		return accounts.Choice{}, err
	}
	if s.heldBackLocked(bot, order) != "" {
		return accounts.Choice{}, nil
	}
	if s.guard != nil {
		for _, a := range order {
			// It may be what changed the login, and waits for the answer there.
			if s.guard.unsure(bot.Spec.Agent.Harness, a.ID, bot.Name) {
				return accounts.Choice{ID: a.ID}, nil
			}
		}
	}

	return s.opts.Accounts.Choose(bot.Spec.Agent.Harness, bot.Spec.Agent.Accounts, bot.Spec.Agent.PaidKeys)
}

// EngineAccount chooses the account the Bot's workspace is seeded from, and remembers it as the
// account the Bot uses. ID is empty where the Bot's engine is not kept as accounts. Where the engine
// is and none is usable it answers ErrAuthExhausted with when one resumes.
func (s *service) EngineAccount(name string) (EngineAccount, error) {
	account, err := s.engineAccount(name)
	if err != nil || account.ID == "" {
		return account, err
	}
	if why := s.loginWaits(context.Background(), name, account.ID); why != "" {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.heldLocked(name, true)
		return EngineAccount{Message: why}, ErrAuthExhausted
	}

	return account, nil
}

func (s *service) engineAccount(name string) (EngineAccount, error) {
	renewed := s.renewedAccounts(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	bot, ok := s.botLocked(name)
	if !ok {
		return EngineAccount{}, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	if !s.accountEngine(bot.Spec.Agent.Harness) {
		return EngineAccount{}, nil
	}
	if s.guard != nil && s.worksElsewhere(s.providerLocked(bot)) {
		// It signs in inside its workspace (LOGIN-11), which the login folders' accounts say nothing of.
		delete(s.using, name)
		delete(s.held, name)
		return EngineAccount{}, nil
	}
	choice, err := s.accountChoiceLocked(bot)
	if err != nil {
		return EngineAccount{}, err
	}
	if choice.ID == "" && choice.ResumesAt == nil && len(renewed) > 0 {
		// Every account was refused: one Claude Code reports signed in is tried again, since the
		// person may have signed it in without this daemon. A task that succeeds on it lifts the mark.
		choice.ID = renewed[0]
	}
	s.heldLocked(name, choice.ID == "")
	if choice.ID == "" {
		message, ok := s.authExhaustedLocked(bot)
		if !ok {
			message = "the place holds no usable account of this engine"
		}
		return EngineAccount{Message: message}, ErrAuthExhausted
	}
	s.using[name] = choice.ID

	return EngineAccount{ID: choice.ID}, nil
}

// LeaveEngineAccount forgets the account the Bot used.
func (s *service) LeaveEngineAccount(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.using, name)
	delete(s.held, name)
}

// renewedAccounts is the expired accounts of the Bot's engine that Claude Code reports signed in, in
// the order the Bot would choose them. It asks only where the Bot has no other account to run on.
func (s *service) renewedAccounts(name string) []string {
	s.mu.Lock()
	decl, ok := s.botLocked(name)
	exhausted := false
	var wanted []string
	if ok && s.accountEngine(decl.Spec.Agent.Harness) {
		choice, err := s.accountChoiceLocked(decl)
		exhausted = err == nil && choice.ID == "" && choice.ResumesAt == nil
		wanted = slices.Clone(decl.Spec.Agent.Accounts)
	}
	s.mu.Unlock()
	if !exhausted {
		return nil
	}
	list, answers := s.claudeStatus()
	var ids []string
	for _, a := range list {
		if a.State == accounts.StateExpired && answers[a.ID] == v1alpha1.LoginLoggedIn &&
			(len(wanted) == 0 || slices.Contains(wanted, a.ID)) {
			ids = append(ids, a.ID)
		}
	}
	slices.SortStableFunc(ids, func(a, b string) int { return slices.Index(wanted, a) - slices.Index(wanted, b) })

	return ids
}

// accountSucceededLocked notes that the Bot's task ran on its account: the login works, so an account
// marked expired is ready. s.mu is held.
func (s *service) accountSucceededLocked(decl *declaration.Bot, name, task string) {
	harness := decl.Spec.Agent.Harness
	ran, ok := s.ranOn[name]
	// The login of a login folder a provider refused is the person's to renew (bot ADR 0109).
	if !ok || ran.task != task || !s.accountEngine(harness) || s.opts.Accounts.LoginFolders() {
		return
	}
	list, err := s.opts.Accounts.List(harness)
	if err != nil || !slices.ContainsFunc(list, func(a accounts.Account) bool {
		return a.ID == ran.account && a.State == accounts.StateExpired
	}) {
		return
	}
	if err := s.opts.Accounts.Renewed(harness, ran.account); err != nil {
		s.log.Warn("an account whose login works again was not marked ready", "harness", harness, "account", ran.account, "error", err)
		return
	}
	s.changed(v1alpha1.ChangeLogin, harness)
	s.moveBotsLocked(harness)
}

// EngineAccount is the account a Bot's workspace runs its engine on.
type EngineAccount struct {
	// ID is the account, empty where the Bot's engine is not kept as accounts.
	ID string
	// Message says why none is usable ("auth exhausted, resumes 15:04"), with ErrAuthExhausted.
	Message string
}

// ErrAuthExhausted is the answer for a Bot whose engine has no account usable now.
var ErrAuthExhausted = errors.New("auth exhausted")

func (s *service) botLocked(name string) (*declaration.Bot, bool) {
	o, ok := s.objects[v1alpha1.KindBot+"/"+name]
	if !ok {
		return nil, false
	}
	bot, ok := o.value.(*declaration.Bot)

	return bot, ok
}

// authExhaustedLocked says why the Bot has no account to run on, or that the engine has yet to say whose
// login the one it has holds, and false where neither is so or its engine is not kept as accounts. s.mu is held.
func (s *service) authExhaustedLocked(bot *declaration.Bot) (string, bool) {
	if !s.accountEngine(bot.Spec.Agent.Harness) || s.guard != nil && !s.usesLoginLocked(bot) {
		return "", false
	}
	if s.guard != nil {
		// No account of an engine that is not here, or takes none of the place's logins, is of use.
		if why := s.guard.unfitted(bot.Spec.Agent.Harness); why != nil {
			return why.Error(), true
		}
	}
	if s.goesOnLocked(bot) {
		return "", false
	}
	choice, err := s.accountChoiceLocked(bot)
	if err == nil && choice.ID != "" && s.guard != nil && s.guard.Doubted(bot.Spec.Agent.Harness, choice.ID) {
		return "auth not confirmed, " + notConfirmed, true
	}
	if err != nil || choice.ID != "" {
		return "", false
	}
	if choice.ResumesAt != nil {
		return "auth exhausted, resumes " + choice.ResumesAt.In(s.opts.Now().Location()).Format("15:04"), true
	}
	list, err := s.opts.Accounts.List(bot.Spec.Agent.Harness)
	if err != nil || !slices.ContainsFunc(list, func(a accounts.Account) bool { return a.State == accounts.StateExpired }) {
		return "", false
	}

	return "auth expired, the account needs a new sign-in", true
}

// taskAccount is the account a Bot's task started on.
type taskAccount struct {
	task, account string
	// signIns is how many sign-ins to the account the guard had seen when the task was let run.
	signIns int
	// letRun is set once the guard let the task run, and no longer once the Bot was found to wait.
	letRun bool
	// refusedUntil is set while the engine's last word is that the account's requests are refused over a
	// limit (interface 9's USAGE-1): when it is to be tried again.
	refusedUntil time.Time
}

// taskStartedLocked notes the account the Bot's task starts on: a limit or a refusal the task meets
// is that account's, though the Bot may have moved to another before the task ends. A Bot that runs
// on no account notes none. s.mu is held.
func (s *service) taskStartedLocked(name, task string) {
	decl, held := s.botLocked(name)
	if id, ok := s.using[name]; ok && held {
		s.ranOn[name] = taskAccount{task: task, account: id, signIns: s.signInsToLocked(decl.Spec.Agent.Harness, id)}
		return
	}
	delete(s.ranOn, name)
}

// signInsToLocked is how many sign-ins gave the account a login since the daemon started. s.mu is held.
func (s *service) signInsToLocked(harness, account string) int {
	return s.guard.signInsTo(harness, account) + s.signIns[harness+"/"+account]
}

// accountFailedLocked reads a failed task of a Bot that ran on an engine account, the account the task
// started on and not the one the Bot uses now: where the engine said the account reached its usage limit, the account rests until the reset it names (an hour where
// it names none), and where its provider refused the login the account is marked expired and the
// owner is told, in the Bot's condition, the accounts list and the daemon's log. The Bot then runs
// on the next account of its list, in its running workspaces too. Where its host asks whether the
// task runs again, the answer is yes when the Bot now runs on an account the message did not run on
// (ADR 0072), and no otherwise. Where the Bots run on login folders the engine is first asked whose the
// login is, since the task may have failed on one a Bot put there (bot ADR 0109): the account rests for
// a limit of the owner's login alone, a refusal marks nothing but what the guard finds, and the Bot moves
// for no other reason. The task then runs again too where the login was not the owner's or was signed in
// to since: its host is held until the person signed in (LoginWaits). s.mu is held.
func (s *service) accountFailedLocked(decl *declaration.Bot, name, task, messageID string) {
	f, ok := s.accountFailureLocked(decl, name, task, messageID)
	limited := ok && f.verdict.Cause != accounts.CauseNone
	if limited && f.renewed {
		s.answerRetryLocked(f, false)
		return
	}
	if guard := s.guard; limited && guard != nil {
		confirm := guard.Suspect(f.harness, f.account)
		guard.work.Go(func() { s.confirmFailure(confirm, f) })
		return
	}
	s.answerRetryLocked(f, ok && s.markFailureLocked(f))
}

// accountFailure is a failed task's word of the account it started on.
type accountFailure struct {
	bot, message, harness, account string
	// tried are the accounts the message ran on, account last.
	tried   []string
	verdict accounts.Verdict
	// renewed is set where the login the task failed on is not the one a login folder holds: the person
	// signed in since, or has to.
	renewed bool
}

// confirmFailure marks the account for the failure once the guard knows that its login is the owner's.
func (s *service) confirmFailure(confirm func() bool, f accountFailure) {
	confirmed := confirm()
	s.mu.Lock()
	defer s.mu.Unlock()
	f.renewed = !confirmed
	if confirmed && f.verdict.Cause == accounts.CauseUnauthorized {
		s.log.Warn("a provider refused a task on a login that the engine says is good", "bot", f.bot, "harness", f.harness, "account", f.account)
		confirmed = false
	}
	s.answerRetryLocked(f, confirmed && s.markFailureLocked(f))
}

// answerRetryLocked answers the host that asks whether the failed task runs again. s.mu is held.
func (s *service) answerRetryLocked(f accountFailure, moved bool) {
	if !bot.ValidTaskID(f.message) {
		return
	}
	records, err := s.recordsLocked(f.bot)
	if err != nil {
		return
	}
	retry := bot.RetryNot
	if next, ok := s.using[f.bot]; f.renewed || moved && ok && !slices.Contains(f.tried, next) {
		retry = bot.RetryRun
	}
	if err := records.Answer(f.message, retry, f.tried); err != nil {
		s.log.Warn("a host's question of a retry was not answered", "bot", f.bot, "message", f.message, "error", err)
	}
}

// accountFailureLocked reads what the failed task says of the account it started on, and false where it
// is not known to have run on one. s.mu is held.
func (s *service) accountFailureLocked(decl *declaration.Bot, name, task, messageID string) (accountFailure, bool) {
	f := accountFailure{bot: name, message: messageID, harness: decl.Spec.Agent.Harness}
	if !s.accountEngine(f.harness) {
		return f, false
	}
	ran, ok := s.ranOn[name]
	delete(s.ranOn, name)
	if !ok || ran.task != task || !bot.ValidTaskID(messageID) {
		return f, false
	}
	records, err := s.recordsLocked(name)
	if err != nil {
		return f, false
	}
	record, err := records.Get(messageID)
	if err != nil {
		return f, false
	}
	said := record.Result
	if record.Retry == bot.RetryAsked {
		said = record.Said
	}
	f.account, f.tried = ran.account, append(slices.Clone(record.Tried), ran.account)
	f.verdict = accounts.Classify(f.harness, said, s.opts.Now())
	if ran.refusedUntil.After(s.opts.Now()) && f.verdict.Cause != accounts.CauseUnauthorized {
		// What the provider answered is surer than the engine's words of it.
		f.verdict = accounts.Verdict{Cause: accounts.CauseUsageLimit, ResumesAt: ran.refusedUntil}
	}
	f.renewed = ran.signIns != s.signInsToLocked(f.harness, ran.account)
	if s.guard == nil && f.verdict.Cause == accounts.CauseNone {
		// A sign-in ends no workspace here, so it is not what the task failed of.
		f.renewed = false
	}

	return f, true
}

// markFailureLocked rests or expires the account as the failure says, and answers whether it did. s.mu is
// held.
func (s *service) markFailureLocked(f accountFailure) bool {
	switch f.verdict.Cause {
	case accounts.CauseUsageLimit:
		until := f.verdict.ResumesAt
		if until.IsZero() {
			until = s.opts.Now().Add(accounts.DefaultRest)
		}
		if err := s.opts.Accounts.Rest(f.harness, f.account, until); err != nil {
			s.log.Warn("an account that reached its limit was not rested", "harness", f.harness, "account", f.account, "error", err)
			return false
		}
		s.log.Info("an engine account reached its usage limit", "bot", f.bot, "harness", f.harness, "account", f.account, "resumes", until.UTC().Format(time.RFC3339))
	case accounts.CauseUnauthorized:
		if err := s.opts.Accounts.Expire(f.harness, f.account); err != nil {
			s.log.Warn("an account its provider refused was not marked", "harness", f.harness, "account", f.account, "error", err)
			return false
		}
		s.log.Error("an engine account was refused by its provider and needs a new sign-in", "bot", f.bot, "harness", f.harness, "account", f.account)
	default:
		return false
	}
	s.changed(v1alpha1.ChangeLogin, f.harness)
	s.moveBotsLocked(f.harness)

	return true
}

// moveBotsLocked has each Bot of the harness that runs on an account that no longer can move to the
// next account of its list, seeding its running workspaces from it, and writes its condition. s.mu is
// held.
func (s *service) moveBotsLocked(harness string) {
	for _, o := range s.objects {
		bot, ok := o.value.(*declaration.Bot)
		if !ok || bot.Spec.Agent.Harness != harness {
			continue
		}
		s.moveBotLocked(bot)
		s.refreshLocked(o)
	}
}

// moveBotLocked moves the Bot that uses an account to the one it is to run on now, where that is
// another. s.mu is held.
func (s *service) moveBotLocked(bot *declaration.Bot) {
	using, ok := s.using[bot.Name]
	if !ok {
		return
	}
	choice, err := s.accountChoiceLocked(bot)
	if err == nil && choice.ID != "" && choice.ID != using {
		s.using[bot.Name] = choice.ID
		s.switchWorkspacesLocked(bot.Name, choice.ID)
	}
}

// switchWorkspacesLocked moves the workspaces of the Bot to the account id, in each provider that
// can: an engine's running workspaces are seeded from it, and a Claude workspace ends its run and
// starts on the account's folder at its next start (bot ADR 0077 decision 4). s.mu is held.
func (s *service) switchWorkspacesLocked(name, id string) {
	for _, p := range s.switchers {
		n, err := p.SwitchAccount(context.Background(), name, id)
		if err != nil {
			s.log.Warn("a workspace was not moved to the next account", "bot", name, "account", id, "error", err)
			continue
		}
		if n > 0 {
			s.log.Info("a Bot's workspaces moved to the next engine account", "bot", name, "account", id, "workspaces", n)
		}
	}
}

// refreshAccountBotsLocked writes the condition of each Bot whose engine is kept as accounts, so a
// rest that ended is no longer shown. s.mu is held.
func (s *service) refreshAccountBotsLocked() {
	if s.opts.Accounts == nil {
		return
	}
	for _, o := range s.objects {
		if bot, ok := o.value.(*declaration.Bot); ok && s.accountEngine(bot.Spec.Agent.Harness) {
			s.refreshLocked(o)
		}
	}
}

// accountView is an account as interface 12 answers it.
func accountView(a accounts.Account) v1alpha1.Account {
	view := v1alpha1.Account{ID: a.ID, Label: a.Label, Kind: string(a.Kind), State: string(a.State), RestUntil: a.RestUntil}
	for _, u := range a.Usage {
		view.Usage = append(view.Usage, v1alpha1.AccountUsage(u))
	}

	return view
}

// accountError is the daemon's refusal for the store's.
func accountError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, accounts.ErrNotFound):
		return fmt.Errorf("%w: %v", ErrNotFound, err)
	default:
		return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
}

// accountsOf is the store, or ErrNotFound where the place keeps no engine accounts or the harness has none.
func (s *service) accountsOf(harness string) (*accounts.Store, error) {
	if !s.accountEngine(harness) {
		return nil, fmt.Errorf("%w: the place keeps no accounts for harness %s", ErrNotFound, harness)
	}

	return s.opts.Accounts, nil
}

// Accounts lists the harness's accounts in the place's order (ACCT-1).
func (s *service) Accounts(harness string) ([]v1alpha1.Account, error) {
	store, err := s.accountsOf(harness)
	if err != nil {
		return nil, err
	}
	list, err := store.List(harness)
	if err != nil {
		return nil, accountError(err)
	}
	var signedIn map[string]string
	if harness == hostworkspace.ClaudeHarness {
		var asked []accounts.Account
		if asked, signedIn = s.claudeStatus(); signedIn != nil {
			s.setClaudeLogin(claudeState(asked, signedIn))
		}
	}
	waiting := s.waitingBots(harness)
	out := make([]v1alpha1.Account, 0, len(list))
	for _, a := range list {
		view := accountView(a)
		if st := signedIn[a.ID]; st == v1alpha1.LoginMissing || st == v1alpha1.LoginNotInstalled {
			view.State, view.RestUntil = v1alpha1.AccountMissing, nil
		}
		if a.State == accounts.StateExpired && s.neverSignedIn(harness, a.ID) {
			view.State = v1alpha1.AccountMissing
		}
		view.SignIn, view.WaitingBots = s.signInOf(harness, a), waiting[a.ID]
		out = append(out, view)
	}

	return out, nil
}

// SetAccountOrder sets the place's order of the harness's accounts (ACCT-2).
func (s *service) SetAccountOrder(harness string, ids []string) error {
	store, err := s.accountsOf(harness)
	if err != nil {
		return err
	}
	if err := store.SetOrder(harness, ids); err != nil {
		return accountError(err)
	}
	s.afterAccountChange(harness)

	return nil
}

// SetAccountLabel renames an account (ACCT-3).
func (s *service) SetAccountLabel(harness, id, label string) error {
	store, err := s.accountsOf(harness)
	if err != nil {
		return err
	}
	if err := store.Rename(harness, id, label); err != nil {
		return accountError(err)
	}
	s.afterAccountChange(harness)

	return nil
}

// RemoveAccount removes an account of the harness (ACCT-4). The default account is the engine's own
// login and stays.
func (s *service) RemoveAccount(harness, id string) error {
	store, err := s.accountsOf(harness)
	if err != nil {
		return err
	}
	s.mu.Lock()
	guard := s.guard
	s.mu.Unlock()
	remove := func() error { return store.Remove(harness, id) }
	if guard != nil {
		err = guard.forget(harness, id, remove)
	} else {
		err = remove()
	}
	if err != nil {
		return accountError(err)
	}
	s.afterAccountChange(harness)

	return nil
}

// afterAccountChange tells a watcher the harness's accounts changed, and has each Bot of the harness
// choose again.
func (s *service) afterAccountChange(harness string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changed(v1alpha1.ChangeLogin, harness)
	s.moveBotsLocked(harness)
}
