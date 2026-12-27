package message

import "context"

// MarkTurn implements Service.
func (s *service) MarkTurn(ctx context.Context, bot, task string) error {
	return s.repository.MarkTurn(ctx, bot, task, MarkOutside)
}

// TurnMarked implements Service.
func (s *service) TurnMarked(ctx context.Context, bot, task string) (bool, error) {
	marks, err := s.repository.TurnMarks(ctx, bot, task)
	return marks != 0, err
}

// MarkItems implements Service.
func (s *service) MarkItems(ctx context.Context, items []string) error {
	return s.repository.MarkItems(ctx, items, MarkOutside)
}

// ItemsMarked implements Service.
func (s *service) ItemsMarked(ctx context.Context, items []string) (bool, error) {
	return s.repository.ItemsMarked(ctx, items)
}
