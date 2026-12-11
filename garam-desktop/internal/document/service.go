package document

import (
	"context"
	"time"
)

// Service is what the hub does with documents. Every participant reads
// and writes every document (ADR-0219 decision 18); the writer is the
// caller's identity, a bot's or the owner's, and never the content's.
type Service interface {
	// Create keeps d as a new document written by author.
	Create(ctx context.Context, author string, d Draft) (Document, error)
	// List answers every document without its content, the one changed
	// last first.
	List(ctx context.Context) ([]Summary, error)
	// Get answers the document id with its content.
	Get(ctx context.Context, id string) (Document, error)
	// Change makes the document id what d says, as editor wrote it. Its
	// author stays the participant that created it.
	Change(ctx context.Context, editor, id string, d Draft) (Document, error)
	// Remove forgets the document id.
	Remove(ctx context.Context, id string) error
}

type service struct {
	repository   Repository
	participants Participants
	now          func() time.Time
}

// NewService returns the Service over its parts, which tells the time by
// now.
func NewService(repository Repository, participants Participants, now func() time.Time) Service {
	return &service{repository: repository, participants: participants, now: now}
}
