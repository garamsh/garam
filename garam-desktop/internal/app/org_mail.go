package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// OrgMails is what the signed-in account answers of the mail an
// organization's administrator sent to every member.
type OrgMails interface {
	MyOrgMail(ctx context.Context, before time.Time, beforeID string) ([]account.OrgMail, error)
}

var _ OrgMails = (*account.Client)(nil)

// OrgMailService is the person's read of what organizations mailed every
// member, shown in the Inbox among its notifications (ADR-0282).
type OrgMailService struct {
	mail OrgMails
}

// NewOrgMailService returns the service over mail.
func NewOrgMailService(mail OrgMails) *OrgMailService {
	return &OrgMailService{mail: mail}
}

// List answers the newest mail sent to the signed-in person, at most
// account.OrgMailLimit; the list is never nil.
func (s *OrgMailService) List(ctx context.Context) ([]account.OrgMail, error) {
	return s.page(ctx, time.Time{}, "")
}

// Older answers the mail older than the one sent at before with id
// beforeID, the oldest the reader holds, under the same limit.
func (s *OrgMailService) Older(ctx context.Context, before time.Time, beforeID string) ([]account.OrgMail, error) {
	return s.page(ctx, before, beforeID)
}

func (s *OrgMailService) page(ctx context.Context, before time.Time, beforeID string) ([]account.OrgMail, error) {
	mail, err := s.mail.MyOrgMail(ctx, before, beforeID)
	if err != nil {
		return nil, err
	}
	if mail == nil {
		return []account.OrgMail{}, nil
	}
	return mail, nil
}
