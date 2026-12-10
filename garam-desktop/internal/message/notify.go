package message

import (
	"context"
	"errors"
	"fmt"
)

// Notify implements Service.
func (s *service) Notify(ctx context.Context, tell func(Message) error) error {
	replies, err := s.repository.Unnotified(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, reply := range replies {
		claimed, err := s.repository.Notified(ctx, reply.ID)
		if err != nil {
			return errors.Join(append(failed, err)...)
		}
		if !claimed {
			continue
		}
		if err := tell(reply); err != nil {
			failed = append(failed, fmt.Errorf("tell of the reply %s: %w", reply.ID, err))
		}
	}
	return errors.Join(failed...)
}
