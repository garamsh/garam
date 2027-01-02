package organization

import (
	"context"
	"strconv"

	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrSkillChanged is a step over a skill whose page or version in use
	// changed since it was read. Nothing was written.
	ErrSkillChanged = errorx.NewWithCode(errorx.KindFailedPrecondition, "organization.skill_changed",
		"the skill changed since it was read", nil)
	// ErrSkillsFull is a skill to switch on past the most an
	// organization has on.
	ErrSkillsFull = errorx.NewWithCode(errorx.KindFailedPrecondition, "organization.skill_too_many",
		"no more skills can be switched on", nil)
	// ErrSkillPageKept is a skill to delete whose page is still there.
	ErrSkillPageKept = errorx.NewWithCode(errorx.KindFailedPrecondition, "organization.skill_page_exists",
		"the skill's page is still there", nil)
	// ErrSkillExists is a public skill the organization has already.
	ErrSkillExists = errorx.NewWithCode(errorx.KindFailedPrecondition, "organization.skill_exists",
		"the organization has this skill already", nil)
	// ErrSkillText is a page whose text cannot be given to a bot.
	ErrSkillText = errorx.NewWithCode(errorx.KindInvalidArgument, "organization.skill_text",
		"the page's text cannot be applied", nil)
)

// SkillLineError is ErrSkillText for a character on a line of the text,
// counted from 1.
func SkillLineError(line int) error {
	return errorx.NewWithCode(errorx.KindInvalidArgument, "organization.skill_line",
		"the page's text holds a character that cannot be applied",
		map[string]string{"line": strconv.Itoa(line)})
}

// SkillList is an organization's skills (ADR-0429) as an account reads
// them.
type SkillList struct {
	// MayApply says the account may apply, change and delete them.
	MayApply bool    `json:"mayApply"`
	Items    []Skill `json:"items"`
}

// Skill is a page whose text reaches bots as an administrator applied
// it.
type Skill struct {
	// ID is its page's.
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	// Page is `here`, `trash` or `gone`.
	Page string `json:"page"`
	On   bool   `json:"on"`
	// Target and Version are absent where it was never applied.
	Target  *SkillTarget `json:"target,omitempty"`
	Version int          `json:"version,omitempty"`
	// Changed says the page differs from the version in use, ChangedBy
	// is the GRN of who last changed it and ChangedAt when.
	Changed   bool   `json:"changed,omitempty"`
	ChangedBy string `json:"changedBy,omitempty"`
	ChangedAt string `json:"changedAt,omitempty"`
}

// SkillTarget is who gets a skill: every bot of the organization, or
// the bots in the teams whose GRNs Teams are.
type SkillTarget struct {
	All   bool     `json:"all,omitempty"`
	Teams []string `json:"teams,omitempty"`
	// Bots are those named by themselves.
	Bots []string `json:"bots,omitempty"`
	// Others says there are teams the account may not read, which a
	// change leaves.
	Others bool `json:"others,omitempty"`
}

// SkillText is what a bot is given of a version.
type SkillText struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
}

// SkillDraft is what applying the page now would give.
type SkillDraft struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
	// PageVersion is the page's version the text is of.
	PageVersion int `json:"pageVersion"`
	// Left is how many files and pictures bots are not given.
	Left int `json:"left"`
}

// SkillApplied is a version and who applied it when.
type SkillApplied struct {
	Version   int    `json:"version"`
	AppliedBy string `json:"appliedBy"`
	AppliedAt string `json:"appliedAt"`
}

// SkillDetail is a skill with what applying it would give.
type SkillDetail struct {
	Skill
	// Draft is absent where the account may not read the page.
	Draft *SkillDraft `json:"draft,omitempty"`
	// Empty, and present, for who may apply a skill never applied.
	Versions []SkillApplied `json:"versions,omitzero"`
}

// SkillApplication puts the page's text in use. Seen is the version in
// use the account saw, 0 where there was none.
type SkillApplication struct {
	PageVersion int `json:"pageVersion"`
	Seen        int `json:"seen"`
	// Target is named by the first application.
	Target *SkillTarget `json:"target,omitempty"`
}

// SkillChange switches a skill, chooses who gets it or takes up an
// earlier version. Switching off names On alone; every other change
// names Seen.
type SkillChange struct {
	Seen    *int         `json:"seen,omitempty"`
	On      *bool        `json:"on,omitempty"`
	Target  *SkillTarget `json:"target,omitempty"`
	Version *int         `json:"version,omitempty"`
}

// WaitingSkill is a skill that waits for the owner of a seat's bot.
type WaitingSkill struct {
	Skill string `json:"skill"`
	// Version is the one in use.
	Version   int    `json:"version"`
	Name      string `json:"name"`
	Body      string `json:"body"`
	AppliedBy string `json:"appliedBy"`
	AppliedAt string `json:"appliedAt"`
	// Accepted is what the bot is given now; absent where none.
	Accepted *AcceptedSkill `json:"accepted,omitempty"`
}

// AcceptedSkill is the version of a skill a bot is given.
type AcceptedSkill struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Body    string `json:"body"`
}

// SkillDirectory is the skills of an organization. The platform decides
// what the account may do; a refusal is the error.
//
// Each method takes the GRN of the account the screen shows, and is
// ErrOtherAccount where another one is signed in. A skill's name and
// text are in no error.
type SkillDirectory interface {
	Skills(ctx context.Context, account, org string) (SkillList, error)
	Skill(ctx context.Context, account, org, skill string) (SkillDetail, error)
	SkillVersion(ctx context.Context, account, org, skill string, version int) (SkillText, error)
	// CreateSkill makes a skill's page titled title, and answers its ID.
	// An error says none was made, but for ErrUnanswered.
	CreateSkill(ctx context.Context, account, org, title string) (string, error)
	ApplySkill(ctx context.Context, account, org, skill string, of SkillApplication) error
	ChangeSkill(ctx context.Context, account, org, skill string, change SkillChange) error
	// RemoveSkill deletes a skill whose page is deleted for good.
	RemoveSkill(ctx context.Context, account, org, skill string) error
	// SeatSkills answers what waits for the owner of the bot in seat.
	SeatSkills(ctx context.Context, account, org, seat string) ([]WaitingSkill, error)
	// AcceptSeatSkill accepts one skill at the version that was shown.
	AcceptSeatSkill(ctx context.Context, account, org, seat, skill string, version int) error
}

// PublicAddition is a skill of garam's public list as it was shown, to
// be applied to an organization. The platform takes the text from its
// own copy of the list and compares it by Version and SHA256.
type PublicAddition struct {
	Skill   string
	Version int
	// SHA256 is that of the body.
	SHA256 string
	// Language is `ko` or `en`, which names the skill.
	Language string
	Target   SkillTarget
}

// PublicSkillDirectory is garam's public list as an organization takes
// from it (ADR-0431 decision 12). account is as in SkillDirectory.
type PublicSkillDirectory interface {
	// TakesPublic says whether the server has the public list's routes.
	// A server that does not answers false and no error.
	TakesPublic(ctx context.Context, account string) (bool, error)
	AddPublic(ctx context.Context, account, org string, of PublicAddition) error
}
