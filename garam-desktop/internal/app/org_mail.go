package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// OrgMails is what the signed-in account answers of the mail an
// organization's administrator sent to every member.
type OrgMails interface {
	MyOrgMail(ctx context.Context, only, pageToken string) (account.OrgMailPage, error)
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

// List answers the newest page of the mail sent to the signed-in
// person; its mail is never nil.
func (s *OrgMailService) List(ctx context.Context) (account.OrgMailPage, error) {
	return s.page(ctx, "", "")
}

// Older answers the page of older mail that pageToken, the token the
// last page read answered, names.
func (s *OrgMailService) Older(ctx context.Context, pageToken string) (account.OrgMailPage, error) {
	return s.page(ctx, "", pageToken)
}

// OfOrg answers the newest page of one organization's mail, which
// "Try again" reads where the list of every organization lacks it.
func (s *OrgMailService) OfOrg(ctx context.Context, org string) (account.OrgMailPage, error) {
	return s.page(ctx, org, "")
}

func (s *OrgMailService) page(ctx context.Context, org, pageToken string) (account.OrgMailPage, error) {
	page, err := s.mail.MyOrgMail(ctx, org, pageToken)
	if err != nil {
		return account.OrgMailPage{}, err
	}
	if page.Mail == nil {
		page.Mail = []account.OrgMail{}
	}
	return page, nil
}
