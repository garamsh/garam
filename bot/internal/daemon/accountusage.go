package daemon

import (
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// ReportUsage takes what the harness of one Bot's task said of its account's usage limits, and counts it to
// the account the task started on (USAGE-3). It is no word of a login the person signed in to since.
func (s *service) ReportUsage(instance, name, task string, said hosting.Usage) error {
	harness, err := s.usageReported(instance, name, task, said)
	if err != nil || harness == "" {
		return err
	}
	s.keepUsage(harness)

	return nil
}

// keepUsage writes down what the engine said of its accounts' usage. The caller holds no lock.
func (s *service) keepUsage(harness string) {
	if err := s.opts.Accounts.KeepUsage(harness); err != nil {
		s.log.Warn("what an engine said of its accounts' usage was not written down", "harness", harness, "error", err)
	}
}

// usageReported notes the report in memory and answers the harness of whose account it is, none where it
// is of none.
func (s *service) usageReported(instance, name, task string, said hosting.Usage) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.hostedLocked(instance, name); err != nil {
		return "", err
	}
	bot, held := s.botLocked(name)
	ran, ok := s.ranOn[name]
	if !ok || !held || ran.task != task {
		return "", nil
	}
	harness := bot.Spec.Agent.Harness
	if !s.accountEngine(harness) || ran.signIns != s.guard.signInsTo(harness, ran.account) {
		return "", nil
	}
	now := s.clock()
	ran.refusedUntil = refusedUntil(said, now)
	s.ranOn[name] = ran
	used := make([]accounts.Usage, 0, len(said.Limits))
	for _, l := range said.Limits {
		used = append(used, accounts.Usage{Window: l.Window, Percent: l.Percent, Limited: l.Limited, ResetsAt: l.ResetsAt, AsOf: now})
	}
	news, err := s.opts.Accounts.Used(harness, ran.account, used)
	if err != nil {
		s.log.Warn("what an engine said of its account's usage was not taken", "bot", name, "harness", harness, "account", ran.account, "error", err)
		return "", nil
	}
	if news {
		s.changed(v1alpha1.ChangeLogin, harness)
	}

	return harness, nil
}

// refusedUntil is when an account that is refused over one of its limits is to be tried again: when the
// engine said, no later than the window of the limit reached is long, and no time where the account is
// not refused over a limit of its own.
func refusedUntil(said hosting.Usage, now time.Time) time.Time {
	var longest time.Duration
	resumes := said.ResumesAt
	for _, l := range said.Limits {
		if length := accounts.WindowLength(l.Window); l.Limited && length > longest {
			longest = length
			if said.ResumesAt == nil {
				resumes = l.ResetsAt
			}
		}
	}
	if !said.Refused || longest == 0 {
		return time.Time{}
	}
	until := now.Add(accounts.DefaultRest)
	if resumes != nil {
		until = *resumes
	}
	if end := now.Add(longest); until.After(end) {
		return end
	}

	return until
}
