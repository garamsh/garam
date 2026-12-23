package daemon

import (
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// ReportUsage takes what the harness of one Bot's task said of its account's usage limits, and counts it to
// the account the task started on (USAGE-3). It is no word of a login the person signed in to since.
func (s *service) ReportUsage(instance, name, task string, said hosting.Usage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.hostedLocked(instance, name); err != nil {
		return err
	}
	bot, held := s.botLocked(name)
	ran, ok := s.ranOn[name]
	if !ok || !held || ran.task != task {
		return nil
	}
	harness := bot.Spec.Agent.Harness
	if !s.accountEngine(harness) || ran.signIns != s.guard.signInsTo(harness, ran.account) {
		return nil
	}
	ran.refused, ran.resumesAt = said.Refused, said.ResumesAt
	s.ranOn[name] = ran
	now := s.clock()
	used := make([]accounts.Usage, 0, len(said.Limits))
	for _, l := range said.Limits {
		used = append(used, accounts.Usage{Window: l.Window, Percent: l.Percent, Limited: l.Limited, ResetsAt: l.ResetsAt, AsOf: now})
	}
	news, err := s.opts.Accounts.Used(harness, ran.account, used)
	if err != nil {
		s.log.Warn("what an engine said of its account's usage was not kept", "bot", name, "harness", harness, "account", ran.account, "error", err)
		return nil
	}
	if news {
		s.changed(v1alpha1.ChangeLogin, harness)
	}

	return nil
}
