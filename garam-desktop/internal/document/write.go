package document

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) Create(ctx context.Context, author string, d Draft) (Document, error) {
	d, err := s.valid(ctx, author, d)
	if err != nil {
		return Document{}, err
	}
	now := s.now().UTC()
	doc := Document{
		Summary: Summary{
			ID: rand.Text(), Title: d.Title, Description: d.Description, Format: d.Format,
			Author: author, Editor: author, CreatedAt: now, ChangedAt: now,
		},
		Content: d.Content,
	}
	if err := s.repository.Add(ctx, doc); err != nil {
		return Document{}, err
	}
	return doc, nil
}

func (s *service) Change(ctx context.Context, editor, id string, d Draft) (Document, error) {
	d, err := s.valid(ctx, editor, d)
	if err != nil {
		return Document{}, err
	}
	return s.repository.Update(ctx, id, func(doc *Document) {
		doc.Title, doc.Description, doc.Format, doc.Content = d.Title, d.Description, d.Format, d.Content
		doc.Editor, doc.ChangedAt = editor, s.now().UTC()
	})
}

func (s *service) Remove(ctx context.Context, id string) error {
	return s.repository.Remove(ctx, id)
}

// valid answers d as it is kept, or why writer may not keep it.
func (s *service) valid(ctx context.Context, writer string, d Draft) (Draft, error) {
	d, err := d.valid()
	if err != nil {
		return Draft{}, err
	}
	p, err := s.participants.Resolve(ctx, writer)
	if errors.Is(err, participant.ErrUnknown) {
		return Draft{}, fmt.Errorf("%w: %q is none", ErrAuthor, writer)
	}
	if err != nil {
		return Draft{}, errorx.Wrap(err, fmt.Sprintf("find the writer %q", writer))
	}
	// A group resolves to its lead, which is not who wrote.
	if p.ID != writer {
		return Draft{}, fmt.Errorf("%w: %q is a group", ErrAuthor, writer)
	}
	return d, nil
}
