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
	// A sender's later letter goes behind one of theirs that waits on.
	held := map[string]bool{}
	for _, m := range waiting {
		if held[m.Sender] {
			continue
		}
		waits, err := s.sendOne(ctx, m)
		held[m.Sender] = waits || err != nil
		if err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("send the letter %s that waited", m.ID)))
		}
	}
	return errors.Join(failed...)
}

// sendOne sends m, or ends its wait some other way, and answers whether
// it waits on.
func (s *service) sendOne(ctx context.Context, m Message) (waits bool, err error) {
	about, err := s.about(ctx, m)
	if err != nil {
		return false, err
	}
	about.Waited = true
	answer, err := s.permission.Check(ctx, m.Sender, permission.ActionMailSend, m.Recipient, about)
	if err != nil {
		return false, err
	}
	switch answer {
	case permission.AnswerAllow:
		return false, s.repository.SendQueued(ctx, m.ID, s.now())
	case permission.AnswerNeedsGrant:
		return false, s.repository.Unqueue(ctx, m.ID, s.now())
	case permission.AnswerWait:
		return true, nil
	}
	return false, s.repository.DropQueued(ctx, m.ID, s.now())
}
