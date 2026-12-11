package document

import "context"

func (s *service) List(ctx context.Context) ([]Summary, error) {
	return s.repository.List(ctx)
}

func (s *service) Get(ctx context.Context, id string) (Document, error) {
	if err := s.Checkpoint(ctx, id); err != nil {
		return Document{}, err
	}
	return s.repository.Get(ctx, id)
}
