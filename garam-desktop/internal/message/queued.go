package message

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// sendWaiting sends each letter that waited for its sender's hour, the
// oldest first, where the hour now allows it (ADR-0450 decision 19). Each
// is checked again as it stands now: one that needs the owner's allow by
// now waits for that instead.
func (s *service) sendWaiting(ctx context.Context) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	waiting, err := s.repository.Queued(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, m := range waiting {
		if err := s.sendOne(ctx, m); err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("send the letter %s that waited", m.ID)))
		}
	}
	return errors.Join(failed...)
}

func (s *service) sendOne(ctx context.Context, m Message) error {
	about, err := s.about(ctx, m)
	if err != nil {
		return err
	}
	answer, err := s.permission.Check(ctx, m.Sender, permission.ActionMailSend, m.Recipient, about)
	if err != nil {
		return err
	}
	switch answer {
	case permission.AnswerAllow:
		return s.repository.SendQueued(ctx, m.ID, s.now())
	case permission.AnswerNeedsGrant:
		return s.repository.Unqueue(ctx, m.ID, s.now())
	case permission.AnswerWait:
		return nil
	}
	if err := s.repository.Unqueue(ctx, m.ID, s.now()); err != nil {
		return err
	}
	_, err = s.repository.Refuse(ctx, m.ID)
	return err
}
