package material

import (
	"context"
	"time"
)

// Service records what bots handle and answers whose it was.
type Service interface {
	// Message records a mail or chat for each bot it passes between: the
	// organization of a registered bot on the side of the other bot, and
	// on its own. A message between two bots of no organization, or with
	// a person, records nothing.
	Message(ctx context.Context, kind Kind, id, sender, recipient string) error
	// Document records the document id for bot, under the organization
	// of the bot that made it. A document of a bot of no organization
	// records nothing.
	Document(ctx context.Context, bot, id string) error
	// Organizations answers the organizations of what bot handled.
	Organizations(ctx context.Context, bot string) ([]string, error)
	// Tagged answers the organization of each item of kind that any bot
	// handled, in one read for a list of items. An item no bot handled,
	// or one of no organization, has no tag.
	Tagged(ctx context.Context, kind Kind) ([]Tag, error)
}

type service struct {
	repository Repository
	principals Principals
	authors    Authors
	now        func() time.Time
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(repository Repository, principals Principals, authors Authors, now func() time.Time) Service {
	return &service{repository: repository, principals: principals, authors: authors, now: now}
}

func (s *service) Message(ctx context.Context, kind Kind, id, sender, recipient string) error {
	from, fromBot, err := s.principals.Standing(ctx, sender)
	if err != nil {
		return err
	}
	to, toBot, err := s.principals.Standing(ctx, recipient)
	if err != nil {
		return err
	}
	if fromBot {
		if err := s.keep(ctx, sender, kind, id, from, to); err != nil {
			return err
		}
	}
	if toBot {
		return s.keep(ctx, recipient, kind, id, to, from)
	}
	return nil
}

// keep records item for bot under each of the organizations given that
// is one.
func (s *service) keep(ctx context.Context, bot string, kind Kind, item string, organizations ...string) error {
	for _, org := range organizations {
		if org == "" {
			continue
		}
		if err := s.repository.Add(ctx, Record{Bot: bot, Kind: kind, Item: item, Organization: org, At: s.now().UTC()}); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) Document(ctx context.Context, bot, id string) error {
	author, err := s.authors.Author(ctx, id)
	if err != nil {
		return err
	}
	org, _, err := s.principals.Standing(ctx, author)
	if err != nil {
		return err
	}
	return s.keep(ctx, bot, KindDocument, id, org)
}

func (s *service) Organizations(ctx context.Context, bot string) ([]string, error) {
	return s.repository.Organizations(ctx, bot)
}

func (s *service) Tagged(ctx context.Context, kind Kind) ([]Tag, error) {
	return s.repository.Tagged(ctx, kind)
}
