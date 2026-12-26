package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

// SkillAdminService is the skills of the organizations on garam
// (ADR-0429), as who applies them and who accepts them for a bot in a
// seat reads and changes them. Each method passes the platform's answer
// on, its refusal included.
//
// account is the ID of the Person the screen shows: a step for another
// than the one signed in is refused.
type SkillAdminService struct {
	skills organization.SkillDirectory
}

// NewSkillAdminService returns the service over skills.
func NewSkillAdminService(skills organization.SkillDirectory) *SkillAdminService {
	return &SkillAdminService{skills: skills}
}

// Skills answers every skill of the organization the account may read.
func (s *SkillAdminService) Skills(ctx context.Context, account, org string) (organization.SkillList, error) {
	return s.skills.Skills(ctx, account, org)
}

// Skill answers a skill with what applying it now would give.
func (s *SkillAdminService) Skill(ctx context.Context, account, org, skill string) (organization.SkillDetail, error) {
	return s.skills.Skill(ctx, account, org, skill)
}

// Version answers an applied version.
func (s *SkillAdminService) Version(ctx context.Context, account, org, skill string, version int) (organization.SkillText, error) {
	return s.skills.SkillVersion(ctx, account, org, skill, version)
}

// Create makes a skill's page and answers its ID.
func (s *SkillAdminService) Create(ctx context.Context, account, org, title string) (string, error) {
	return s.skills.CreateSkill(ctx, account, org, title)
}

// Apply puts the page's text in use.
func (s *SkillAdminService) Apply(ctx context.Context, account, org, skill string, of organization.SkillApplication) error {
	return s.skills.ApplySkill(ctx, account, org, skill, of)
}

// Change switches a skill, chooses who gets it or takes up an earlier
// version.
func (s *SkillAdminService) Change(ctx context.Context, account, org, skill string, change organization.SkillChange) error {
	return s.skills.ChangeSkill(ctx, account, org, skill, change)
}

// Remove deletes a skill whose page is deleted for good.
func (s *SkillAdminService) Remove(ctx context.Context, account, org, skill string) error {
	return s.skills.RemoveSkill(ctx, account, org, skill)
}

// Waiting answers what waits for the owner of the bot in seat.
func (s *SkillAdminService) Waiting(ctx context.Context, account, org, seat string) ([]organization.WaitingSkill, error) {
	return s.skills.SeatSkills(ctx, account, org, seat)
}

// Accept accepts a skill for the bot in seat, at the version shown.
func (s *SkillAdminService) Accept(ctx context.Context, account, org, seat, skill string, version int) error {
	return s.skills.AcceptSeatSkill(ctx, account, org, seat, skill, version)
}
