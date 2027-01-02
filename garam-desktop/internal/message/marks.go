package message

import "context"

// MarkTurn implements Service.
func (s *service) MarkTurn(ctx context.Context, bot, task string, marks Marks) error {
	// Told first: once the words are in the turn it may not be unmarked at
	// garam.
	if marks.Outside() && s.runs != nil {
		if err := s.runs.Outside(ctx, bot, task); err != nil {
			return err
		}
	}
	return s.repository.MarkTurn(ctx, bot, task, marks)
}

// MarkWriters implements Service.
func (s *service) MarkWriters(ctx context.Context, bot, task string, repository int64) error {
	// A narrow mark is one of outside words to garam too.
	if s.runs != nil {
		if err := s.runs.Outside(ctx, bot, task); err != nil {
			return err
		}
	}
	return s.repository.MarkWriters(ctx, bot, task, repository)
}

// TurnBearing implements Service.
func (s *service) TurnBearing(ctx context.Context, bot, task string) (Bearing, error) {
	return s.repository.TurnBearing(ctx, bot, task)
}

// TurnMarked implements Service.
func (s *service) TurnMarked(ctx context.Context, bot, task string) (Marks, error) {
	return s.repository.TurnMarks(ctx, bot, task)
}

// MarkItems implements Service.
func (s *service) MarkItems(ctx context.Context, items []string, marks Marks) error {
	return s.repository.MarkItems(ctx, items, marks)
}

// ItemsMarked implements Service.
func (s *service) ItemsMarked(ctx context.Context, items []string) (Marks, error) {
	return s.repository.ItemsMarked(ctx, items)
}
