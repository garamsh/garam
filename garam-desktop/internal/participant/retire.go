package participant

import "context"

func (s *service) Retire(ctx context.Context, id string) error {
	p, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if p.Kind != KindBot {
		return ErrNotBot
	}
	return s.bots.Remove(ctx, id)
}
