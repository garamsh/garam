package message

import "context"

// MarkTurn implements Service.
func (s *service) MarkTurn(ctx context.Context, bot, task string, marks Marks) error {
	return s.repository.MarkTurn(ctx, bot, task, marks)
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
