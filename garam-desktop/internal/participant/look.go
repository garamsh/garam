package participant

import "context"

func (s *service) SetLook(ctx context.Context, id, look string) error {
	if len(look) > LookMax {
		return ErrLongLook
	}
	p, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if p.Kind != KindBot {
		return ErrNotBot
	}
	return s.repository.SetLook(ctx, id, look)
}
