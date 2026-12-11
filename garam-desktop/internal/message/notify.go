package message

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/lib/errorx"
)

// Notify implements Service.
func (s *service) Notify(ctx context.Context, tell func(Message) error) error {
	unnotified, err := s.repository.Unnotified(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, m := range unnotified {
		claimed, err := s.repository.Notified(ctx, m.ID)
		if err != nil {
			return errors.Join(append(failed, err)...)
		}
		if !claimed {
			continue
		}
		if err := tell(m); err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("tell of the message %s", m.ID)))
		}
	}
	return errors.Join(failed...)
}
