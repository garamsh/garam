package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// SharedWithAccount is what others shared with the signed-in account.
type SharedWithAccount interface {
	SharedWithMe(ctx context.Context) ([]document.SharedPage, error)
	SharedPage(ctx context.Context, share string) (document.SharedPage, error)
	ChangeSharedPage(ctx context.Context, share, body string, version int) (document.SharedPage, error)
	ExportSharedPage(ctx context.Context, share string, format document.ExportFormat) (document.ExportFile, error)
}

// SharedWithService answers the page's calls about what others shared
// with the signed-in account.
type SharedWithService struct {
	shared SharedWithAccount
}

// NewSharedWithService returns a service that reads shared through.
func NewSharedWithService(shared SharedWithAccount) *SharedWithService {
	return &SharedWithService{shared: shared}
}

// List answers the pages shared with the account, without their
// bodies: none where no account is signed in.
func (s *SharedWithService) List(ctx context.Context) ([]document.SharedPage, error) {
	pages, err := s.shared.SharedWithMe(ctx)
	if errorx.IsKind(err, errorx.KindUnauthenticated) {
		return nil, nil
	}
	return pages, err
}

// Page answers one shared page with its body.
func (s *SharedWithService) Page(ctx context.Context, share string) (document.SharedPage, error) {
	return s.shared.SharedPage(ctx, share)
}

// Export answers one shared page as a file.
func (s *SharedWithService) Export(ctx context.Context, share string, format document.ExportFormat) (document.ExportFile, error) {
	return s.shared.ExportSharedPage(ctx, share, format)
}

// Change writes the body of a shared page over version.
func (s *SharedWithService) Change(ctx context.Context, share, body string, version int) (document.SharedPage, error) {
	return s.shared.ChangeSharedPage(ctx, share, body, version)
}
