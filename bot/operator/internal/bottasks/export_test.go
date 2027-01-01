package bottasks

import (
	"maps"
	"slices"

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
	return slices.Sorted(maps.Keys(kept))
}

// WriterOf is who is kept as the writer of the mail id that bot was shown.
func (s *Service) WriterOf(bot, id string) string { return s.writer(bot, id) }
