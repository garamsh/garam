package bottasks

import (
	"maps"
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// TasksOf is the tasks of the bot grn names, as a call of its makes them.
func (s *Service) TasksOf(grn string) (tasktool.Tasks, error) { return s.as(grn, "", false) }

// Kept are the bots anything is kept of, sorted.
func (s *Service) Kept() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := maps.Clone(s.given)
	for bot := range s.shown {
		kept[bot] = nil
	}
	for bot := range s.connected {
		kept[bot] = nil
	}
	for bot := range s.emails {
		kept[bot] = nil
	}
	return slices.Sorted(maps.Keys(kept))
}

// WriterOf is who is kept as the writer of the mail id that bot was shown.
func (s *Service) WriterOf(bot, id string) string { return s.writer(bot, id) }

// WaitFor sets how long a call of a connection with no answer yet waits before it is asked again, and how long it
// takes in all.
func (s *Service) WaitFor(first, within time.Duration) { s.firstWait, s.callWithin = first, within }
