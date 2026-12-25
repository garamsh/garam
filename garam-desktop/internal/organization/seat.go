package organization

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrUnanswered is a seat to make or a mail to send that garam gave
	// no answer for: it may have been done, so it is to be looked for
	// before it is asked again.
	ErrUnanswered = errorx.NewWithCode(errorx.KindUnavailable, "organization.unanswered",
		"garam did not answer, so this may have been done", nil)
	// ErrOtherAccount is a step asked for by an account that is no
	// longer the one signed in. Nothing was asked of garam.
	ErrOtherAccount = errorx.NewWithCode(errorx.KindFailedPrecondition, "organization.other_account",
		"another account is signed in now", nil)
	// ErrRightsLeft is a change of a seat's teams that was made while the
	// rights of a team it is not in are still listed, so a bot that takes
	// the seat would be given them.
	ErrRightsLeft = errorx.NewWithCode(errorx.KindAborted, "organization.rights_left",
		"the teams are set, but rights of a team left are still listed", nil)
)

// SeatState is who a seat waits for, or that a bot is in it.
type SeatState string

// Seat is a place an organization keeps for a member's bot (ADR-0394),
// as who keeps seats reads it.
type Seat struct {
	// ID is what the organization's paths name the seat by.
	ID    string    `json:"id"`
	State SeatState `json:"state"`
	// Version is the last version of its terms.
	Version int    `json:"version"`
	Name    string `json:"name"`
	Job     string `json:"job"`
	// Shown says every member may read the instructions while the seat
	// is open.
	Shown bool `json:"shown"`
	// Teams are the GRNs of its teams that the account may read.
	Teams []string `json:"teams"`
	// TeamsApart names each team that a filled seat or its bot is in
	// and the other is not.
	TeamsApart []string     `json:"teamsApart"`
	Bot        *SeatBot     `json:"bot,omitempty"`
	Request    *SeatRequest `json:"request,omitempty"`
	Waiting    *SeatWaiting `json:"waiting,omitempty"`
	// LeftOut is how many confirmed rights the bot was not given.
	LeftOut int `json:"leftOut"`
}

// SeatBot is the bot in a seat.
type SeatBot struct {
	GRN  string `json:"grn"`
	Name string `json:"name"`
	// Owner names the member who owns it.
	Owner           string `json:"owner"`
	AcceptedVersion int    `json:"acceptedVersion"`
	// DeclinedVersion is the later version the owner declined, 0 for
	// none.
	DeclinedVersion int `json:"declinedVersion,omitempty"`
	// Mine says the signed-in account owns it.
	Mine bool `json:"mine,omitempty"`
}

// SeatRequest is the live request or application of a seat.
type SeatRequest struct {
	ID string `json:"id"`
	// Member names who is asked or applies.
	Member  string `json:"member"`
	Version int    `json:"version"`
	// Mine says it names the signed-in account.
	Mine bool `json:"mine,omitempty"`
}

// SeatWaiting is how much waits for the next bot of a seat.
type SeatWaiting struct {
	Tasks    int `json:"tasks"`
	Messages int `json:"messages"`
}

// SeatTerms is one version of what a seat's bot is named, is for and
// is told.
type SeatTerms struct {
	Name string `json:"name"`
	Job  string `json:"job"`
	// Instructions is empty where the account may not read them.
	Instructions string `json:"instructions,omitempty"`
}

// SeatVersion is a seat's terms as one version of them.
type SeatVersion struct {
	Version int       `json:"version"`
	Terms   SeatTerms `json:"terms"`
}

// SeatDraft is a seat to make.
type SeatDraft struct {
	Terms SeatTerms `json:"terms"`
	// About is its introduction, one line, or empty.
	About string `json:"about"`
	// Teams are the GRNs of the teams it is in.
	Teams []string `json:"teams"`
}

// SeatMade is how making a seat went beside the seat.
type SeatMade struct {
	// TeamsFailed says the seat was made and not every team's rights
	// were added to what its bot may be given.
	TeamsFailed bool `json:"teamsFailed"`
}

// SeatRight is one entry of what a seat's bot may be given.
type SeatRight struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Name is what the resource is called, empty where the account may
	// not read it.
	Name string `json:"name,omitempty"`
	Role string `json:"role,omitempty"`
	// Givable says the account may give it now.
	Givable bool `json:"givable"`
}

// SeatDirectory is the seats of an organization as who keeps them reads
// and changes them. The platform decides what the account may do; a
// refusal is the error. Every seat and request is named by its ID, and
// every member, bot and team by its GRN.
//
// Each method takes the GRN of the account the screen shows, and is
// ErrOtherAccount where another one is signed in.
type SeatDirectory interface {
	// Seats answers every seat of org.
	Seats(ctx context.Context, account, org string) ([]Seat, error)
	// SeatTerms answers the last version of seat's terms.
	SeatTerms(ctx context.Context, account, org, seat string) (SeatVersion, error)
	// SeatRights answers what seat's bot may be given.
	SeatRights(ctx context.Context, account, org, seat string) ([]SeatRight, error)
	// CreateSeat makes an open seat in the draft's teams, and adds each
	// team's rights to what its bot may be given. An error says no seat
	// was made, but for ErrUnanswered.
	CreateSeat(ctx context.Context, account, org string, draft SeatDraft) (SeatMade, error)
	// ChangeSeatTerms writes the version after version, the one read.
	ChangeSeatTerms(ctx context.Context, account, org, seat string, version int, terms SeatTerms) error
	// ShowSeatInstructions says whether every member may read the
	// instructions while seat is open.
	ShowSeatInstructions(ctx context.Context, account, org, seat string, shown bool) error
	// SetSeatTeams puts seat in teams and in no other the account may
	// read, and makes the teams' rights of what its bot may be given
	// follow. ErrRightsLeft is a right of another team left listed,
	// which the same call takes off.
	SetSeatTeams(ctx context.Context, account, org, seat string, teams []string) error
	// AskForSeat asks member to take seat with the rights confirmed.
	AskForSeat(ctx context.Context, account, org, seat, member string, version int, rights []string) error
	// TakeBackSeatRequest ends a request of the organization's.
	TakeBackSeatRequest(ctx context.Context, account, org, request string, version int) error
	// ApproveSeatApplication approves a member's application with the
	// rights confirmed.
	ApproveSeatApplication(ctx context.Context, account, org, request string, version int, rights []string) error
	// RefuseSeatApplication declines a member's application.
	RefuseSeatApplication(ctx context.Context, account, org, request string, version int) error
	// RemoveSeatBot takes bot out of seat.
	RemoveSeatBot(ctx context.Context, account, org, seat, bot string) error
	// MailSeat writes body to the bot at seat, as the person. It is
	// ErrUnanswered where the mail may have been sent.
	MailSeat(ctx context.Context, account, org, seat, body string) error
	// DeleteSeat deletes seat as it was read: at version, with bot in
	// it, or with none where bot is empty.
	DeleteSeat(ctx context.Context, account, org, seat string, version int, bot string) error
}
