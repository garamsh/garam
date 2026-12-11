package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// DocumentService is the hub's documents as the owner reads and writes
// them: what the page writes is the owner's.
type DocumentService struct {
	documents document.Service
}

// NewDocumentService returns the service over documents.
func NewDocumentService(documents document.Service) *DocumentService {
	return &DocumentService{documents: documents}
}

// Documents lists the documents without their content, the one changed
// last first.
func (s *DocumentService) Documents(ctx context.Context) ([]document.Summary, error) {
	return s.documents.List(ctx)
}

// Document answers one document with its content.
func (s *DocumentService) Document(ctx context.Context, id string) (document.Document, error) {
	return s.documents.Get(ctx, id)
}

// DocumentHTML answers one document's content as the HTML the page shows
// in its sandboxed frame, kept to what may neither run, load from
// elsewhere nor navigate (ADR-0221).
func (s *DocumentService) DocumentHTML(ctx context.Context, id string) (string, error) {
	d, err := s.documents.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return document.HTML(d)
}

// CreateDocument keeps a new document the owner wrote.
func (s *DocumentService) CreateDocument(ctx context.Context, draft document.Draft) (document.Document, error) {
	return s.documents.Create(ctx, participant.OwnerID, draft)
}

// ChangeDocument makes the document what the owner wrote.
func (s *DocumentService) ChangeDocument(
	ctx context.Context, id string, draft document.Draft,
) (document.Document, error) {
	return s.documents.Change(ctx, participant.OwnerID, id, draft)
}

// RemoveDocument forgets the document.
func (s *DocumentService) RemoveDocument(ctx context.Context, id string) error {
	return s.documents.Remove(ctx, id)
}
