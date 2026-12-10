package message

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/lib/errorx"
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
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("tell of the reply %s", reply.ID)))
		}
	}
	return errors.Join(failed...)
}
