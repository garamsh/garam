package bottasks

import "github.com/garamsh/garam/bot/api/tasktool"

// TasksOf is the tasks of the bot grn names, as a call of its makes them.
func (s *Service) TasksOf(grn string) (tasktool.Tasks, error) { return s.as(grn) }
