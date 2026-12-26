package organization

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Account is the signed-in account on garam.sh, as far as joining reads
// it.
type Account interface {
	// SignedIn reports whether an account is signed in.
	SignedIn(ctx context.Context) bool
	// KeyringLocked reports whether a locked keyring holds that answer.
	KeyringLocked(ctx context.Context) bool
	// Owner answers the signed-in person's name, empty where garam holds
	// none or does not answer.
	Owner(ctx context.Context) string
	// Organizations answers the signed-in account's organizations.
	Organizations(ctx context.Context) ([]Organization, error)
	// Role answers the role the account holds in id, empty while the
	// organization does not list it.
	Role(ctx context.Context, id string) (string, error)
	// BotUsage answers the stops of id's bots this month.
	BotUsage(ctx context.Context, id string) (BotUsage, error)
	// Members answers id's people with their roles.
	Members(ctx context.Context, id string) ([]Member, error)
	// SetMemberRole changes a member's role in id.
	SetMemberRole(ctx context.Context, id, member, role string) error
	// RemoveMember removes a member from id.
	RemoveMember(ctx context.Context, id, member string) error
	// TransferOwnership hands the account's ownership of id to member.
	TransferOwnership(ctx context.Context, id, member string) error
	// LeaveOrg ends the account's membership of id.
	LeaveOrg(ctx context.Context, id string) error
	// Profile answers what garam says of id.
	Profile(ctx context.Context, id string) (Profile, error)
	// RenameOrg gives id another name.
	RenameOrg(ctx context.Context, id, name string) error
	// SetErrands turns id's members' errands on or off.
	SetErrands(ctx context.Context, id string, on bool) error
}

// Participants is who can be shown to an organization.
type Participants interface {
	// List answers every participant, ordered by identifier.
	List(ctx context.Context) ([]participant.Participant, error)
}

// Service is what the app does with organizations.
type Service interface {
	// Overview answers the current organization and the joined ones as
	// this PC keeps them. It reads no list of the account's.
	Overview(ctx context.Context) (Overview, error)
	// Current answers the organization the app works in, empty for this
	// PC only. It reads no account.
	Current(ctx context.Context) (string, error)
	// IDs answers the identifiers of the joined organizations, in the
	// order they were joined. It reads no account.
	IDs(ctx context.Context) ([]string, error)
	// Named answers the name of the joined organization id, ErrUnknown
	// for one not joined. It reads no account.
	Named(ctx context.Context, id string) (string, error)
	// Follow reads the signed-in account's organizations, adds and
	// renames them on this PC, chooses one where none is current, and
	// answers the kept ones the list no longer holds, which the caller
	// takes out with Leave. Signed out, or where the list is not read
	// whole, it changes nothing.
	Follow(ctx context.Context) (gone []string, err error)
	// Confirmed says the kept list was read for the account signed in
	// now.
	Confirmed(ctx context.Context) (bool, error)
	// Unconfirm says the account may have changed: a sign-in or a
	// sign-out.
	Unconfirm(ctx context.Context) error
	// Choose makes id current, empty for this PC only.
	Choose(ctx context.Context, id string) error
	// SetRegistered registers exactly bots with id.
	SetRegistered(ctx context.Context, id string, bots []string) (Joined, error)
	// EndRegistration ends bot's registration with id, which its owner
	// may do at any time: the organization no longer lists it, and the
	// bot, its chats and its memory stay on this PC. A bot not
	// registered is left as it is.
	EndRegistration(ctx context.Context, id, bot string) (Joined, error)
	// Showing answers the identifiers of the joined organizations bot
	// is shown to, as a registered bot, in the
	// order they were joined. It reads no account.
	Showing(ctx context.Context, bot string) ([]string, error)
	// Leave forgets id and chooses another where it was current. This
	// PC's bots and documents stay.
	Leave(ctx context.Context, id string) error
	// Role answers the role the signed-in account holds in id: owner,
	// admin or member, empty while the organization does not list it.
	Role(ctx context.Context, id string) (string, error)
	// BotUsage answers the stops of id's bots this month, for a
	// signed-in account that belongs to it.
	BotUsage(ctx context.Context, id string) (BotUsage, error)
	// Members answers id's people with their roles, for a signed-in
	// account that belongs to it.
	Members(ctx context.Context, id string) ([]Member, error)
	// SetMemberRole changes a member's role in id. The platform
	// decides what the account may change.
	SetMemberRole(ctx context.Context, id, member, role string) error
	// RemoveMember removes a member from id, with their teams and
	// projects there.
	RemoveMember(ctx context.Context, id, member string) error
	// TransferOwnership hands the account's ownership of id to member.
	TransferOwnership(ctx context.Context, id, member string) error
	// LeaveMembership ends the account's membership of id on the
	// platform only. Leave then forgets id on this PC; the two are
	// apart so a failed forget is retried without leaving again.
	LeaveMembership(ctx context.Context, id string) error
	// Profile answers what garam says of id.
	Profile(ctx context.Context, id string) (Profile, error)
	// Rename gives id another name, on the platform and then on this
	// PC. The platform decides what the account may change.
	Rename(ctx context.Context, id, name string) error
	// SetErrands turns id's members' errands on or off.
	SetErrands(ctx context.Context, id string, on bool) error
}

type service struct {
	repository   Repository
	participants Participants
	account      Account
	now          func() time.Time

	// changing guards changes, and holds a change of account off while
	// a list read of the one before is kept.
	changing sync.Mutex
	changes  int
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(repository Repository, participants Participants, account Account, now func() time.Time) Service {
	return &service{repository: repository, participants: participants, account: account, now: now}
}

func (s *service) Current(ctx context.Context) (string, error) {
	return s.repository.Current(ctx)
}

func (s *service) Showing(ctx context.Context, bot string) ([]string, error) {
	joined, err := s.joined(ctx)
	if err != nil {
		return nil, err
	}
	shown := []string{}
	for _, j := range joined {
		if slices.Contains(j.Registered, bot) {
			shown = append(shown, j.ID)
		}
	}
	return shown, nil
}

func (s *service) IDs(ctx context.Context) ([]string, error) {
	records, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.ID)
	}
	return ids, nil
}

func (s *service) Named(ctx context.Context, id string) (string, error) {
	records, err := s.repository.List(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(records, func(r Record) bool { return r.ID == id })
	if i < 0 {
		return "", ErrUnknown
	}
	return records[i].Name, nil
}

func (s *service) Role(ctx context.Context, id string) (string, error) {
	if !s.account.SignedIn(ctx) {
		return "", ErrSignedOut
	}
	return s.account.Role(ctx, id)
}

func (s *service) BotUsage(ctx context.Context, id string) (BotUsage, error) {
	if !s.account.SignedIn(ctx) {
		return BotUsage{}, ErrSignedOut
	}
	return s.account.BotUsage(ctx, id)
}

func (s *service) Members(ctx context.Context, id string) ([]Member, error) {
	if !s.account.SignedIn(ctx) {
		return nil, ErrSignedOut
	}
	return s.account.Members(ctx, id)
}

func (s *service) SetMemberRole(ctx context.Context, id, member, role string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.SetMemberRole(ctx, id, member, role)
}

func (s *service) RemoveMember(ctx context.Context, id, member string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.RemoveMember(ctx, id, member)
}

func (s *service) TransferOwnership(ctx context.Context, id, member string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.TransferOwnership(ctx, id, member)
}

func (s *service) LeaveMembership(ctx context.Context, id string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.LeaveOrg(ctx, id)
}

func (s *service) Profile(ctx context.Context, id string) (Profile, error) {
	if !s.account.SignedIn(ctx) {
		return Profile{}, ErrSignedOut
	}
	return s.account.Profile(ctx, id)
}

func (s *service) Rename(ctx context.Context, id, name string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	if err := s.account.RenameOrg(ctx, id, name); err != nil {
		return err
	}
	return s.repository.Rename(ctx, id, name)
}

func (s *service) SetErrands(ctx context.Context, id string, on bool) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.SetErrands(ctx, id, on)
}

func (s *service) Overview(ctx context.Context) (Overview, error) {
	current, err := s.repository.Current(ctx)
	if err != nil {
		return Overview{}, err
	}
	joined, err := s.joined(ctx)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{Current: current, Joined: joined}
	if !s.account.SignedIn(ctx) {
		o.KeyringLocked = s.account.KeyringLocked(ctx)
		return o, nil
	}
	o.SignedIn = true
	o.Owner = s.account.Owner(ctx)
	return o, nil
}

func (s *service) Follow(ctx context.Context) ([]string, error) {
	before := s.accountChanges()
	if !s.account.SignedIn(ctx) {
		return nil, nil
	}
	orgs, err := s.account.Organizations(ctx)
	if err != nil {
		return nil, err
	}
	// The account changed while its list was read: what was read is the
	// one before's, and is dropped.
	s.changing.Lock()
	defer s.changing.Unlock()
	if s.changes != before {
		return nil, nil
	}
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	records := make([]Record, 0, len(orgs))
	for _, o := range orgs {
		records = append(records, Record{ID: o.ID, Name: o.Name, JoinedAt: s.now()})
	}
	if err := s.repository.Add(ctx, records); err != nil {
		return nil, err
	}
	var gone []string
	for _, r := range kept {
		if !slices.ContainsFunc(orgs, func(o Organization) bool { return o.ID == r.ID }) {
			gone = append(gone, r.ID)
		}
	}
	return gone, s.repository.Settle(ctx)
}

func (s *service) Confirmed(ctx context.Context) (bool, error) {
	return s.repository.Confirmed(ctx)
}

// accountChanges counts the sign-ins and sign-outs seen.
func (s *service) accountChanges() int {
	s.changing.Lock()
	defer s.changing.Unlock()
	return s.changes
}

func (s *service) Unconfirm(ctx context.Context) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	s.changes++
	return s.repository.Unconfirm(ctx)
}

func (s *service) Choose(ctx context.Context, id string) error {
	return s.repository.SetCurrent(ctx, id)
}

func (s *service) SetRegistered(ctx context.Context, id string, registered []string) (Joined, error) {
	bots, err := s.bots(ctx)
	if err != nil {
		return Joined{}, err
	}
	kept := []string{}
	for _, bot := range registered {
		if !slices.ContainsFunc(bots, func(p participant.Participant) bool { return p.ID == bot }) {
			return Joined{}, ErrBot
		}
		if !slices.Contains(kept, bot) {
			kept = append(kept, bot)
		}
	}
	slices.Sort(kept)
	if err := s.repository.SetRegistered(ctx, id, kept); err != nil {
		return Joined{}, err
	}
	return s.one(ctx, id)
}

func (s *service) EndRegistration(ctx context.Context, id, bot string) (Joined, error) {
	if err := s.repository.EndRegistered(ctx, id, bot); err != nil {
		return Joined{}, err
	}
	return s.one(ctx, id)
}

func (s *service) Leave(ctx context.Context, id string) error {
	if err := s.repository.Leave(ctx, id); err != nil {
		return err
	}
	return s.repository.Settle(ctx)
}

// one answers the joined organization id.
func (s *service) one(ctx context.Context, id string) (Joined, error) {
	joined, err := s.joined(ctx)
	if err != nil {
		return Joined{}, err
	}
	i := slices.IndexFunc(joined, func(j Joined) bool { return j.ID == id })
	if i < 0 {
		return Joined{}, ErrUnknown
	}
	return joined[i], nil
}

// joined answers every joined organization, each with the bots
// registered with it. A bot is shown to an organization only when it is
// a registered bot, made from a SOUL its owner offered or its
// organization asked for (ADR-0258).
func (s *service) joined(ctx context.Context) ([]Joined, error) {
	records, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	joined := make([]Joined, 0, len(records))
	for _, r := range records {
		j := Joined{ID: r.ID, Name: r.Name, JoinedAt: r.JoinedAt, Registered: slices.Clone(r.Registered)}
		if j.Registered == nil {
			j.Registered = []string{}
		}
		joined = append(joined, j)
	}
	return joined, nil
}

// bots answers this PC's bots, ordered by identifier.
func (s *service) bots(ctx context.Context) ([]participant.Participant, error) {
	all, err := s.participants.List(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(p participant.Participant) bool { return p.Kind != participant.KindBot }), nil
}
