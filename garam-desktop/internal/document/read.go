package document

import "context"

func (s *service) List(ctx context.Context) ([]Summary, error) {
	return s.repository.List(ctx)
}

func (s *service) Get(ctx context.Context, id string) (Document, error) {
	return s.repository.Get(ctx, id)
}
