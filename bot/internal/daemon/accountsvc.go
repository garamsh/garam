package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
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

// taskModel is the model the Bot's tasks run on, empty for the engine's own default (bot ADR 0071).
func taskModel(bot *declaration.Bot) string {
	return cmp.Or(bot.Spec.Agent.WorkerModel, bot.Spec.Agent.Model)
}

// accountChoiceLocked is the account the Bot runs on now, from its declared list and the place's
// order, and when the first resting one resumes where none is usable. s.mu is held.
func (s *service) accountChoiceLocked(bot *declaration.Bot) (accounts.Choice, error) {
	order, err := s.opts.Accounts.Ordered(bot.Spec.Agent.Harness, s.wantedLocked(bot), taskModel(bot))
	if err != nil {
		return accounts.Choice{}, err
	}
	reach, err := s.opts.Accounts.Reach(bot.Spec.Agent.Harness, s.wantedLocked(bot))
	if err != nil {
		return accounts.Choice{}, err
	}
	if s.heldBackLocked(bot, order) != "" {
		return accounts.Choice{}, nil
	}
	if s.guard != nil {
		for _, a := range reach {
			// It may be what changed the login, and waits for the answer there.
			if s.guard.unsure(bot.Spec.Agent.Harness, a.ID, bot.Name) {
				return accounts.Choice{ID: a.ID}, nil
			}
		}
	}

	return s.opts.Accounts.Choose(bot.Spec.Agent.Harness, s.wantedLocked(bot), bot.Spec.Agent.PaidKeys, taskModel(bot))
}

// EngineAccount chooses the account the Bot's workspace is seeded from, and remembers it as the
// account the Bot uses. ID is empty where the Bot's engine is not kept as accounts. Where the engine
// is and none is usable it answers ErrAuthExhausted with when one resumes.
func (s *service) EngineAccount(name string) (EngineAccount, error) {
	account, err := s.engineAccount(name)
	if err != nil || account.ID == "" {
		return account, err
	}
	s.mu.Lock()
	guard, harness := s.guard, ""
	if bot, ok := s.botLocked(name); ok {
		harness = bot.Spec.Agent.Harness
	}
	s.mu.Unlock()
	goods := guard.goodsOf(harness, account.ID)
	if why, login := s.loginWaits(context.Background(), name, account.ID); why != "" {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.heldLocked(name, true)
		if login {
			s.loginWaiters[name] = true
		}
		moved := s.movedOnLocked(name, account.ID)
		if moved {
			s.loginWaiters[name] = true
		}
		if moved || guard.goodsOf(harness, account.ID) != goods || login && s.confinedByNowLocked(name) {
			// The answer, a sign-in, a switch or a look at the engine came after the account was asked about and before the Bot
			// was noted, so nothing else would wake it.
			s.wakeLocked(harness)
		}
		return EngineAccount{Message: why}, ErrAuthExhausted
	}

	return account, nil
}

// movedOnLocked reports whether the Bot is to run on another account than the one it was given. s.mu is held.
func (s *service) movedOnLocked(name, account string) bool {
	bot, ok := s.botLocked(name)
	if !ok {
		return false
	}
	choice, err := s.accountChoiceLocked(bot)

	return err == nil && choice.ID != "" && choice.ID != account
}

func (s *service) engineAccount(name string) (EngineAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	bot, ok := s.botLocked(name)
	if !ok {
		return EngineAccount{}, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	if !s.accountEngine(bot.Spec.Agent.Harness) {
		return EngineAccount{}, nil
	}
	choice, err := s.accountChoiceLocked(bot)
	if err != nil {
		return EngineAccount{}, err
	}
	s.heldLocked(name, choice.ID == "")
	if choice.ID == "" {
		message, ok := s.authExhaustedLocked(bot)
		if !ok {
			message = "the place holds no usable account of this engine"
		}
		if s.lacksLoginLocked(bot) {
			s.loginWaiters[name] = true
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

// WorkspaceOnKey notes whether the Bot's workspace was asked for on a model key.
func (s *service) WorkspaceOnKey(name string, onKey bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !onKey {
		delete(s.onKey, name)
		return
	}
	s.onKey[name] = true
}

// EngineAccount is the account a Bot's workspace runs its engine on.
type EngineAccount struct {
	// ID is the account, empty where the Bot's engine is not kept as accounts.
	ID string
	// Message says why none is usable ("auth exhausted, resumes 2026-12-23T11:00:00Z"), with ErrAuthExhausted.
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
	if s.lacksOwnLoginLocked(bot) {
		return ownLoginNeeded, true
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
	if choice.ResumesAt != nil && choice.ResumesGuessed {
		// No engine named the time, so none is said.
		return "auth exhausted, reset unknown", true
	}
	if choice.ResumesAt != nil {
		return "auth exhausted, resumes " + choice.ResumesAt.UTC().Format(time.RFC3339), true
	}
	list, err := s.opts.Accounts.List(bot.Spec.Agent.Harness)
	// Another Bot's own login that expired says nothing of this one.
	mine, _ := s.ownLoginLocked(bot)
	if err != nil || !slices.ContainsFunc(list, func(a accounts.Account) bool { return a.Bot == mine && a.State == accounts.StateExpired }) {
		return "", false
	}

	return "auth expired, the account needs a new sign-in", true
}

// ownLoginNeeded says why a Bot with no login of its own yet does no work (garam ADR-0451 decision 9).
const ownLoginNeeded = "this bot runs unisolated and needs a sign-in of its own"

// taskAccount is the account a Bot's task started on.
type taskAccount struct {
	task, account string
	// model is the one the task runs on, empty for the engine's own default.
	model string
	// signIns is how many sign-ins to the account the guard had seen when the task was let run.
	signIns int
	// letRun is set once the guard let the task run, and no longer once the Bot was found to wait.
	letRun bool
	// refused is set while the engine's last word is that the account's requests are refused over a limit
	// (interface 9's USAGE-1), and refusedUntil is when it is to be tried again, zero where it said no time.
	refused      bool
	refusedUntil time.Time
}

// taskStartedLocked notes the account the Bot's task starts on: a limit or a refusal the task meets
// is that account's, though the Bot may have moved to another before the task ends. A Bot that runs
// on no account notes none. s.mu is held.
func (s *service) taskStartedLocked(name, task string) {
	decl, held := s.botLocked(name)
	runs := s.goesOnUnreportedLocked(name)
	s.endUnreportedLocked(name)
	if id, ok := s.using[name]; ok && held {
		// The host asks for no login for a task that its workspace runs already.
		s.ranOn[name] = taskAccount{task: task, account: id, model: taskModel(decl), signIns: s.guard.signInsTo(decl.Spec.Agent.Harness, id), letRun: runs}
		s.keepTaskAccountLocked(name, id, taskModel(decl))
		return
	}
	delete(s.ranOn, name)
}

// keepTaskAccountLocked keeps with the Bot's message in hand the account and model its task runs on, so that
// its end is that account's also where the daemon was started again meanwhile. s.mu is held.
func (s *service) keepTaskAccountLocked(name, account, model string) {
	id := s.activity[name].message()
	if !bot.ValidTaskID(id) {
		return
	}
	records, err := s.recordsLocked(name)
	if err == nil {
		err = records.TaskStarts(id, account, model)
	}
	if err != nil {
		s.log.Warn("the account a task runs on was not kept", "bot", name, "message", id, "error", err)
	}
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
		confirm := guard.Suspect(f.harness, f.account, f.verdict.Cause == accounts.CauseUnauthorized)
		guard.work.Go(func() { s.confirmFailure(confirm, f) })
		return
	}
	s.answerRetryLocked(f, ok && s.markFailureLocked(f))
}

// taskDoneLocked notes that the Bot's task of the message was done: its account answers again, and a Bot that
// had gone back to its own is back. s.mu is held.
func (s *service) taskDoneLocked(name, task, messageID string) {
	decl, held := s.botLocked(name)
	if !held || !s.accountEngine(decl.Spec.Agent.Harness) {
		return
	}
	// The model the task started on: the Bot may name another by now.
	account, model := "", taskModel(decl)
	if ran, ok := s.ranOn[name]; ok && ran.task == task {
		account, model = ran.account, ran.model
	}
	if bot.ValidTaskID(messageID) {
		records, err := s.recordsLocked(name)
		if err == nil {
			var kept bot.TaskStart
			var ok bool
			if kept, ok, err = records.TaskStarted(messageID); ok {
				account = kept.Account
				if kept.HasModel {
					model = kept.Model
				}
			}
			err = errors.Join(err, records.Returned(messageID))
		}
		if err != nil {
			s.log.Warn("that a Bot's message was done was not noted", "bot", name, "message", messageID, "error", err)
		}
	}
	if account == "" {
		return
	}
	if err := s.opts.Accounts.Answered(decl.Spec.Agent.Harness, account, model); err != nil {
		s.log.Warn("that an account answered was not kept", "bot", name, "account", account, "error", err)
	}
}

// accountFailure is a failed task's word of the account it started on.
type accountFailure struct {
	bot, message, harness, account, model string
	// tried are the accounts the message ran on, account last.
	tried   []string
	verdict accounts.Verdict
	// renewed is set where the login the task failed on is not the one a login folder holds: the person
	// signed in since, has to, or removed the account.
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
	if next, ok := s.using[f.bot]; f.renewed || moved && (ok && !slices.Contains(f.tried, next) || s.restsLocked(f.bot)) {
		retry = bot.RetryRun
	}
	if err := records.Answer(f.message, retry, f.tried); err != nil {
		s.log.Warn("a host's question of a retry was not answered", "bot", f.bot, "message", f.message, "error", err)
	}
}

// restsLocked reports whether the Bot waits for a usage limit to end, with no other account to run on, so
// that a task given to it is held until then (LoginWaits). s.mu is held.
func (s *service) restsLocked(name string) bool {
	decl, ok := s.botLocked(name)
	if !ok || s.guard == nil {
		return false
	}
	choice, err := s.accountChoiceLocked(decl)

	return err == nil && choice.ID == "" && choice.ResumesAt != nil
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
	f.account, f.model, f.tried = ran.account, ran.model, append(slices.Clone(record.Tried), ran.account)
	f.verdict = accounts.Classify(f.harness, said, s.opts.Now())
	if ran.refused && (ran.refusedUntil.IsZero() || ran.refusedUntil.After(s.opts.Now())) && f.verdict.Cause != accounts.CauseUnauthorized {
		// What the provider answered is surer than the engine's words of it.
		f.verdict = accounts.Verdict{Cause: accounts.CauseUsageLimit, ResumesAt: ran.refusedUntil}
	}
	f.renewed = ran.signIns != s.guard.signInsTo(f.harness, ran.account) || s.guard != nil && s.removedLocked(f.harness, ran.account)

	return f, true
}

// removedLocked reports whether the place holds the account no longer. s.mu is held.
func (s *service) removedLocked(harness, account string) bool {
	list, err := s.opts.Accounts.List(harness)

	return err == nil && !slices.ContainsFunc(list, func(a accounts.Account) bool { return a.ID == account })
}

// markFailureLocked rests or expires the account as the failure says, and answers whether it did. s.mu is
// held.
func (s *service) markFailureLocked(f accountFailure) bool {
	switch f.verdict.Cause {
	case accounts.CauseUsageLimit:
		until := f.verdict.ResumesAt
		rest := func() error { return s.opts.Accounts.Rest(f.harness, f.account, until) }
		if of := f.verdict.Model; of != "" {
			rest = func() error { return s.opts.Accounts.RestModel(f.harness, f.account, of, f.model, until) }
		}
		if err := rest(); err != nil {
			s.log.Warn("an account that reached its limit was not rested", "harness", f.harness, "account", f.account, "error", err)
			return false
		}
		s.log.Info("an engine account reached its usage limit", "bot", f.bot, "harness", f.harness, "account", f.account, "models", f.verdict.Model, "resetNamed", !until.IsZero())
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

// moveBotsLocked has each Bot of the harness move to the account it is to run on now, one with a task that
// runs after it (ReportTask), and writes its condition. s.mu is held.
func (s *service) moveBotsLocked(harness string) {
	for _, o := range s.objects {
		bot, ok := o.value.(*declaration.Bot)
		if !ok || bot.Spec.Agent.Harness != harness {
			continue
		}
		if !s.worksLocked(bot.Name) {
			s.moveBotLocked(bot)
		}
		s.refreshLocked(o)
	}
}

func (s *service) WorkspaceGoesOn(name, account string, works bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if account != "" {
		// The one chosen for it now is for its next workspace.
		s.using[name] = account
		delete(s.onKey, name)
	}
	if !works {
		return
	}
	if !s.activity[name].busy() {
		s.goesOn[name] = s.opts.Now()
	} else if ran, ok := s.ranOn[name]; ok {
		// Also where its next workspace was just refused for its login.
		ran.letRun = true
		s.ranOn[name] = ran
	}
}

// goesOnUnreportedLocked reports whether the Bot's workspace runs a task that its host has yet to report. One
// that is not reported in time was of a message that came no more. s.mu is held.
func (s *service) goesOnUnreportedLocked(name string) bool {
	since, ok := s.goesOn[name]

	return ok && s.opts.Now().Sub(since) < awaitedMost
}

// unreportedLocked reports whether the Bot runs a task that its host has yet to report. s.mu is held.
func (s *service) unreportedLocked(name string) bool {
	return !s.activity[name].busy() && s.goesOnUnreportedLocked(name)
}

// taskAwaited is how many calls wait for the report of a Bot's task, and what each report closes and replaces.
type taskAwaited struct {
	calls    int
	reported chan struct{}
}

func (s *service) AwaitTask(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.unreportedLocked(name) {
		return ctx.Err()
	}
	w := s.awaiting[name]
	if w == nil {
		w = &taskAwaited{reported: make(chan struct{})}
		s.awaiting[name] = w
	}
	if w.calls >= v1alpha1.MaxOpenToolCalls {
		return ErrTooManyCalls
	}
	w.calls++
	defer func() {
		if w.calls--; w.calls == 0 {
			delete(s.awaiting, name)
		}
	}()
	for s.unreportedLocked(name) {
		reported, late := w.reported, time.NewTimer(awaitedMost-s.opts.Now().Sub(s.goesOn[name]))
		s.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-reported:
		case <-late.C:
		}
		late.Stop()
		s.mu.Lock()
		if err := ctx.Err(); err != nil {
			return err
		}
	}

	return nil
}

// endUnreportedLocked forgets that the Bot has a task its host is to report, and wakes the calls that wait for
// it. s.mu is held.
func (s *service) endUnreportedLocked(name string) {
	delete(s.goesOn, name)
	if w := s.awaiting[name]; w != nil {
		close(w.reported)
		w.reported = make(chan struct{})
	}
}

// worksLocked reports whether the Bot has a task in hand that runs, or may: one of a message whose host
// has yet to ask for the login (LoginWaits) does not. s.mu is held.
func (s *service) worksLocked(name string) bool {
	a := s.activity[name]

	return s.unreportedLocked(name) || a.busy() && (s.guard == nil || s.ranOn[name].letRun || !bot.ValidTaskID(a.message()))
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
	view := v1alpha1.Account{ID: a.ID, Label: a.Label, Kind: string(a.Kind), State: string(a.State), RestUntil: a.RestUntil, RestGuessed: a.RestGuessed, BotIdentity: a.Bot}
	for _, u := range a.Usage {
		view.Usage = append(view.Usage, v1alpha1.AccountUsage(u))
	}
	if a.Console {
		view.Method = v1alpha1.MethodConsole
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
	use, err := store.InUse(harness)
	if err != nil {
		return nil, accountError(err)
	}
	waiting, bots := s.waitingBots(harness), s.botsByAccount(harness)
	out := make([]v1alpha1.Account, 0, len(list))
	for _, a := range list {
		view := accountView(a)
		if a.State == accounts.StateExpired && s.neverSignedIn(harness, a.ID) {
			view.State = v1alpha1.AccountMissing
		}
		view.SignIn, view.WaitingBots = s.signInOf(harness, a), waiting[a.ID]
		view.InUse, view.Bots = a.ID == use, bots[a.ID]
		out = append(out, view)
	}

	return out, nil
}

// botsByAccount are the Bots of the harness by the account each one's next task runs on, or waits for
// (ACCT-10), sorted.
func (s *service) botsByAccount(harness string) map[string][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	on := map[string][]string{}
	for _, o := range s.objects {
		bot, ok := o.value.(*declaration.Bot)
		if !ok || bot.Spec.Agent.Harness != harness || !s.usesLoginLocked(bot) {
			continue
		}
		account := s.signInWaitLocked(bot)
		if choice, err := s.accountChoiceLocked(bot); account == "" && err == nil {
			account = choice.ID
		}
		if account == "" {
			// It waits for a limit to end: its first account's, where the person looks for it.
			order, err := s.opts.Accounts.Ordered(harness, s.wantedLocked(bot), taskModel(bot))
			if err != nil || len(order) == 0 {
				continue
			}
			account = order[0].ID
		}
		on[account] = append(on[account], bot.Name)
	}
	for _, bots := range on {
		slices.Sort(bots)
	}

	return on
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

// UseAccount has the harness's Bots run on the account (ACCT-10). The Bots that wait for a sign-in, or for
// the engine to say whose a login is, go too, and so does one whose login is refused as it ends its task: the
// person said where they are to go on.
func (s *service) UseAccount(harness, id string) error {
	store, err := s.accountsOf(harness)
	if err != nil {
		return err
	}
	// At once, so that no Bot is let run on the account it is to leave in between.
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := store.Use(harness, id); err != nil {
		return accountError(err)
	}
	s.log.Info("the person chose the account that Bots run on", "harness", harness, "account", id)
	s.afterAccountChangeLocked(harness)

	return nil
}

// AccountAuto reports whether a Bot goes on with another account at a
// usage limit (ACCT-11).
func (s *service) AccountAuto() v1alpha1.AccountSwitching {
	out := v1alpha1.AccountSwitching{Claude: v1alpha1.ClaudeUnset}
	store := s.opts.Accounts
	if store == nil {
		return out
	}
	out.Codex = store.Auto("codex")
	if !store.ClaudeUnset() {
		out.Claude = v1alpha1.ClaudeOff
		if store.Auto("claude-code") {
			out.Claude, out.Auto = v1alpha1.ClaudeOn, out.Codex
		}
	}

	return out
}

// SetAccountAuto sets AccountAuto.
func (s *service) SetAccountAuto(w v1alpha1.AccountSwitchingWrite) error {
	store := s.opts.Accounts
	if store == nil {
		return fmt.Errorf("%w: the place keeps no accounts", ErrNotFound)
	}
	claude, codex := w.Claude, w.Codex
	if w.Auto != nil {
		claude, codex = w.Auto, w.Auto
	}
	if err := store.SetAuto(claude, codex, w.IfUnset); err != nil {
		return err
	}
	for harness := range hostworkspace.Profiles {
		if !store.Keeps(harness) {
			continue
		}
		if !store.Auto(harness) {
			s.broughtBack(harness)
		}
		s.afterAccountChange(harness)
	}

	return nil
}

// broughtBack notes with each Bot that the person ends the moves at a usage limit.
func (s *service) broughtBack(harness string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.objects {
		decl, ok := o.value.(*declaration.Bot)
		if !ok || decl.Spec.Agent.Harness != harness {
			continue
		}
		records, err := s.recordsLocked(decl.Name)
		if err == nil {
			err = records.BroughtBack()
		}
		if err != nil {
			s.log.Warn("that the person brought a Bot back was not noted", "bot", decl.Name, "error", err)
		}
	}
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
	if guard != nil {
		signOutOwn(store, guard, harness, id)
	}
	remove := func() error { return store.Remove(harness, id) }
	if guard != nil {
		err = guard.forget(harness, id, remove)
	} else {
		err = remove()
	}
	if err != nil {
		return accountError(err)
	}
	if guard != nil {
		s.settleInUse(harness, guard, "")
	}
	s.afterAccountChange(harness)

	return nil
}

// signOutWait is the longest an engine's logout is given.
const signOutWait = 30 * time.Second

// signOutOwn has the engine log out of the account where it is a Bot's own, before its folder goes. A
// logout that fails holds no removal.
func signOutOwn(store *accounts.Store, guard *LoginGuard, harness, id string) {
	list, err := store.List(harness)
	if err != nil || !slices.ContainsFunc(list, func(a accounts.Account) bool { return a.ID == id && a.Bot != "" }) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), signOutWait)
	defer cancel()
	if err := guard.opts.Engine.SignOut(ctx, harness, id); err != nil {
		slog.Warn("an engine did not log out of a Bot's own login", "harness", harness, "account", id, "error", err)
	}
}

// afterAccountChange tells a watcher the harness's accounts changed, and has each Bot of the harness
// choose again.
func (s *service) afterAccountChange(harness string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.afterAccountChangeLocked(harness)
}

func (s *service) afterAccountChangeLocked(harness string) {
	s.changed(v1alpha1.ChangeLogin, harness)
	s.moveBotsLocked(harness)
	s.wakeLocked(harness)
}

// WorkspaceAsked forgets that the Bot's workspace was refused because of a login.
func (s *service) WorkspaceAsked(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.loginWaiters, name)
}

// lacksLoginLocked reports whether an account of the Bot needs a sign-in or was refused, so a login that
// comes back may be what the Bot, refused an account, waits for. s.mu is held.
func (s *service) lacksLoginLocked(bot *declaration.Bot) bool {
	order, err := s.opts.Accounts.Ordered(bot.Spec.Agent.Harness, s.wantedLocked(bot), taskModel(bot))
	if err != nil {
		return false
	}

	return s.lacksOwnLoginLocked(bot) || s.heldBackLocked(bot, order) != "" ||
		slices.ContainsFunc(order, func(a accounts.Account) bool { return a.State == accounts.StateExpired })
}

// wakeLocked has the host ask again at once for the workspace of each Bot of the harness that was
// refused because of a login and has a good one now (interface 9's ASSIGN-4). s.mu is held.
func (s *service) wakeLocked(harness string) {
	for name := range s.loginWaiters {
		bot, ok := s.botLocked(name)
		if !ok || bot.Spec.Agent.Harness != harness {
			continue
		}
		choice, err := s.accountChoiceLocked(bot)
		if err != nil || choice.ID == "" || s.guard.asking(harness, choice.ID) || s.confinedReasonLocked(bot) != "" {
			continue
		}
		delete(s.loginWaiters, name)
		s.wakes[name]++
		s.changed(v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+name)
	}
}
