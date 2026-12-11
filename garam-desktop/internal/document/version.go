package document

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func (s *service) History(ctx context.Context, id string) ([]Version, error) {
	if err := s.Checkpoint(ctx, id); err != nil {
		return nil, err
	}
	all, err := s.repository.Versions(ctx, id)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].AuthorKind, err = s.kindOf(ctx, all[i].Author); err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (s *service) Version(ctx context.Context, id string, number int) (Version, error) {
	if err := s.Checkpoint(ctx, id); err != nil {
		return Version{}, err
	}
	v, err := s.repository.Version(ctx, id, number)
	if err != nil {
		return Version{}, err
	}
	v.AuthorKind, err = s.kindOf(ctx, v.Author)
	return v, err
}

// Undo carries the inverse of what version number changed onto the
// latest content, and puts back each of the title, description and
// format it changed that nobody has changed since.
func (s *service) Undo(ctx context.Context, editor, id string, number int) (Document, error) {
	if err := s.mayEdit(ctx, editor, id); err != nil {
		return Document{}, err
	}
	if number == 1 {
		return Document{}, ErrFirstVersion
	}
	after, err := s.repository.Version(ctx, id, number)
	if err != nil {
		return Document{}, err
	}
	before, err := s.repository.Version(ctx, id, number-1)
	if err != nil {
		return Document{}, err
	}
	return s.commit(ctx, id, nil, func(latest Version) (Version, error) {
		merged, ok := rebase(after.Content, before.Content, latest.Content)
		if !ok {
			return Version{}, ErrConflict
		}
		next := latest.next(KindUndo, editor)
		next.Undoes, next.Content = number, merged
		if latest.Title == after.Title {
			next.Title = before.Title
		}
		if latest.Description == after.Description {
			next.Description = before.Description
		}
		if latest.Format == after.Format {
			next.Format = before.Format
		}
		return next, nil
	})
}

// next is the version after v, made by author: v's title,
// description, format and content, for the change to alter.
func (v Version) next(kind Kind, author string) Version {
	return Version{
		Kind: kind, Author: author,
		Title: v.Title, Description: v.Description, Format: v.Format, Content: v.Content,
	}
}

// kindOf answers whether the participant id is a person or a bot, as a
// history shows it. One no longer known is a bot: the owner always is.
func (s *service) kindOf(ctx context.Context, id string) (string, error) {
	p, err := s.participants.Resolve(ctx, id)
	if errors.Is(err, participant.ErrUnknown) {
		return string(participant.KindBot), nil
	}
	if err != nil {
		return "", err
	}
	return string(p.Kind), nil
}
