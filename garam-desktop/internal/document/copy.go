package document

import (
	"context"
	"crypto/rand"
)

func (s *service) WriteCopy(ctx context.Context, author string, nc NewCopy) (Copy, error) {
	if _, err := s.writer(ctx, author); err != nil {
		return Copy{}, err
	}
	if err := validNote(nc.Note); err != nil {
		return Copy{}, err
	}
	if err := validContent(nc.Content); err != nil {
		return Copy{}, err
	}
	if nc.ID != "" {
		return s.changeCopy(ctx, author, nc)
	}
	latest, err := s.Get(ctx, nc.Document)
	if err != nil {
		return Copy{}, err
	}
	number := nc.Version
	if number == 0 {
		number = latest.Version
	}
	base, err := s.repository.Version(ctx, nc.Document, number)
	if err != nil {
		return Copy{}, err
	}
	now := s.now().UTC()
	made := Copy{
		ID: rand.Text(), Document: nc.Document, Author: author, Version: number, Note: nc.Note,
		State: StateOpen, Content: nc.Content, CreatedAt: now, ChangedAt: now,
	}
	if made.Content == "" {
		made.Content = base.Content
	}
	if err := s.repository.AddCopy(ctx, made); err != nil {
		return Copy{}, err
	}
	s.touched(nc.Document, author)
	return made, nil
}

// changeCopy replaces the content, the note or the version of author's
// own open copy, each where nc gives it.
func (s *service) changeCopy(ctx context.Context, author string, nc NewCopy) (Copy, error) {
	c, err := s.repository.Copy(ctx, nc.ID)
	if err != nil {
		return Copy{}, err
	}
	if c.Author != author {
		return Copy{}, ErrNotAuthor
	}
	if nc.Version != 0 {
		if _, err := s.repository.Version(ctx, c.Document, nc.Version); err != nil {
			return Copy{}, err
		}
	}
	changed, err := s.repository.ChangeCopy(ctx, nc.ID, func(c *Copy) error {
		if c.State != StateOpen {
			return ErrDecided
		}
		if nc.Version != 0 {
			c.Version = nc.Version
		}
		if nc.Content != "" {
			c.Content = nc.Content
		}
		if nc.Note != "" {
			c.Note = nc.Note
		}
		c.ChangedAt = s.now().UTC()
		return nil
	})
	if err != nil {
		return Copy{}, err
	}
	s.touched(c.Document, author)
	return changed, nil
}

func (s *service) Copies(ctx context.Context, id string) ([]Copy, error) {
	if _, err := s.repository.Head(ctx, id); err != nil {
		return nil, err
	}
	return s.repository.Copies(ctx, id)
}

func (s *service) ViewCopy(ctx context.Context, id string) (CopyView, error) {
	c, err := s.repository.Copy(ctx, id)
	if err != nil {
		return CopyView{}, err
	}
	latest, err := s.Get(ctx, c.Document)
	if err != nil {
		return CopyView{}, err
	}
	base, err := s.repository.Version(ctx, c.Document, c.Version)
	if err != nil {
		return CopyView{}, err
	}
	if merged, ok := rebase(base.Content, c.Content, latest.Content); ok {
		return CopyView{Copy: c, Merges: true, Diff: hunks(latest.Content, merged)}, nil
	}
	return CopyView{Copy: c, Diff: hunks(base.Content, c.Content)}, nil
}

func (s *service) DecideCopy(ctx context.Context, decider, id string, apply bool) (Copy, error) {
	c, err := s.repository.Copy(ctx, id)
	if err != nil {
		return Copy{}, err
	}
	if c.State != StateOpen {
		return Copy{}, ErrDecided
	}
	decision := Decision{Copy: id, State: StateAccepted, By: decider, At: s.now().UTC()}
	if !apply {
		if err := s.refuse(ctx, decider, c.Author, c.Document, &decision); err != nil {
			return Copy{}, err
		}
		return s.repository.Copy(ctx, id)
	}
	if err := s.mayEdit(ctx, decider, c.Document); err != nil {
		return Copy{}, err
	}
	base, err := s.repository.Version(ctx, c.Document, c.Version)
	if err != nil {
		return Copy{}, err
	}
	_, err = s.commit(ctx, c.Document, &decision, func(latest Version) (Version, error) {
		merged, ok := rebase(base.Content, c.Content, latest.Content)
		if !ok {
			return Version{}, ErrConflict
		}
		next := latest.next(KindCopy, decider)
		next.From, next.Source, next.Content = c.Author, c.ID, merged
		return next, nil
	})
	if err != nil {
		return Copy{}, err
	}
	return s.repository.Copy(ctx, id)
}
