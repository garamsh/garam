package participant

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// Group is participants with exactly one lead, through whom it acts
// (ADR-0219 decision 5).
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Lead string `json:"lead"`
	// Members are the participants in the group, its lead among them,
	// ordered by ID.
	Members []string `json:"members"`
}

// GRN is the group's resource name.
func (g Group) GRN() grn.GRN {
	return grn.NewIn(organization, "iam", "group", g.ID)
}

// NewGroup is what a person gives to create a group.
type NewGroup struct {
	// Name is the display name, which the identifier is made from.
	Name    string   `json:"name"`
	Lead    string   `json:"lead"`
	Members []string `json:"members"`
}

var (
	// ErrNoGroupName is a group without a display name.
	ErrNoGroupName = errorx.New(errorx.KindInvalidArgument, "a group needs a name")
	// ErrUnknown is an identifier of no participant and no group.
	ErrUnknown = errorx.New(errorx.KindNotFound, "no such participant or group")
)

// CreateGroup takes the first identifier made from the display name
// that no group and no participant holds, so that an identifier names
// one recipient.
func (s *service) CreateGroup(ctx context.Context, group NewGroup) (Group, error) {
	name := strings.TrimSpace(group.Name)
	if name == "" {
		return Group{}, ErrNoGroupName
	}
	members := append(slices.Clone(group.Members), group.Lead)
	slices.Sort(members)
	members = slices.Compact(members)
	for _, id := range members {
		if _, err := s.repository.Get(ctx, id); err != nil {
			return Group{}, fmt.Errorf("the member %q: %w", id, err)
		}
	}
	base := Slug(name, "group")
	for n := 1; n <= suffixes; n++ {
		g := Group{ID: Suffixed(base, n), Name: name, Lead: group.Lead, Members: members}
		err := s.repository.AddGroup(ctx, g)
		switch {
		case errors.Is(err, ErrTaken):
		case err != nil:
			return Group{}, err
		default:
			return g, nil
		}
	}
	return Group{}, fmt.Errorf("no identifier is free for %q: %w", name, ErrTaken)
}

func (s *service) Groups(ctx context.Context) ([]Group, error) {
	return s.repository.Groups(ctx)
}

// Resolve answers the participant id names, which is a group's lead.
func (s *service) Resolve(ctx context.Context, id string) (Participant, error) {
	p, err := s.repository.Get(ctx, id)
	if !errors.Is(err, ErrUnknown) {
		return p, err
	}
	g, err := s.repository.Group(ctx, id)
	if err != nil {
		return Participant{}, err
	}
	return s.repository.Get(ctx, g.Lead)
}

// Leads reports whether lead leads a group member is in.
func (s *service) Leads(ctx context.Context, lead, member string) (bool, error) {
	return s.repository.Leads(ctx, lead, member)
}
