package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// OrgKeyReads is what the signed-in account answers of the
// organizations' API keys: their names alone.
type OrgKeyReads interface {
	SignedIn(ctx context.Context) bool
	Orgs(ctx context.Context) ([]account.Org, error)
	OrgKeys(ctx context.Context, org string) ([]account.OrgKey, error)
}

var _ OrgKeyReads = (*account.Client)(nil)

// OrgKeyService shows, on the Secrets screen, the API keys of each
// organization the signed-in person belongs to, by name and read only.
// It has no method that takes a value: an organization registers its
// keys on its own cluster, and garam knows their names alone (ADR-0324).
type OrgKeyService struct {
	reads OrgKeyReads
}

// NewOrgKeyService returns the service over reads.
func NewOrgKeyService(reads OrgKeyReads) *OrgKeyService {
	return &OrgKeyService{reads: reads}
}

// OrgKeys is one organization's API keys. Failure is why they could not
// be read, the others' still shown; Keys is then empty.
type OrgKeys struct {
	Org     string           `json:"org"`
	OrgName string           `json:"orgName"`
	Keys    []account.OrgKey `json:"keys"`
	Failure string           `json:"failure,omitempty"`
}

// List answers each organization's keys, none while no account is
// signed in.
func (s *OrgKeyService) List(ctx context.Context) ([]OrgKeys, error) {
	listed := []OrgKeys{}
	if s.reads == nil || !s.reads.SignedIn(ctx) {
		return listed, nil
	}
	orgs, err := s.reads.Orgs(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range orgs {
		one := OrgKeys{Org: o.ID, OrgName: o.Name, Keys: []account.OrgKey{}}
		keys, err := s.reads.OrgKeys(ctx, o.ID)
		if err != nil {
			one.Failure = err.Error()
		} else {
			one.Keys = keys
		}
		listed = append(listed, one)
	}
	return listed, nil
}
