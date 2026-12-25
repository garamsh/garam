package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
)

// TeamService is the teams of the organizations on garam, as the Teams
// screen reads and changes them.
type TeamService struct {
	teams organization.TeamDirectory
}

// NewTeamService returns the service over teams.
func NewTeamService(teams organization.TeamDirectory) *TeamService {
	return &TeamService{teams: teams}
}

// Teams answers every team of the organization the account may read.
func (s *TeamService) Teams(ctx context.Context, org string) ([]organization.Team, error) {
	return s.teams.Teams(ctx, org)
}

// Members answers the GRNs of a team's members.
func (s *TeamService) Members(ctx context.Context, org, team string) ([]string, error) {
	return s.teams.TeamMembers(ctx, org, team)
}

// Bots answers the organization's bots and those registered with it.
func (s *TeamService) Bots(ctx context.Context, org string) ([]organization.TeamBot, error) {
	return s.teams.TeamBots(ctx, org)
}

// Presence answers who of the organization has reported a status.
func (s *TeamService) Presence(ctx context.Context, org string) ([]organization.Presence, error) {
	return s.teams.Presence(ctx, org)
}

// Abouts answers the line each of ids says of what it does.
func (s *TeamService) Abouts(ctx context.Context, org string, ids []string) (map[string]string, error) {
	return s.teams.Abouts(ctx, org, ids)
}

// Create makes a team, under the team whose GRN parent is where it is
// not empty.
func (s *TeamService) Create(ctx context.Context, org, name, parent string) (organization.Team, error) {
	return s.teams.CreateTeam(ctx, org, name, parent)
}

// Rename renames a team.
func (s *TeamService) Rename(ctx context.Context, org, team, name string) error {
	return s.teams.RenameTeam(ctx, org, team, name)
}

// Move puts a team under another, or at the top for an empty parent.
func (s *TeamService) Move(ctx context.Context, org, team, parent string) error {
	return s.teams.MoveTeam(ctx, org, team, parent)
}

// Delete deletes a team.
func (s *TeamService) Delete(ctx context.Context, org, team string) error {
	return s.teams.DeleteTeam(ctx, org, team)
}

// AddMember adds a member or a bot to a team.
func (s *TeamService) AddMember(ctx context.Context, org, team, member string) error {
	return s.teams.AddTeamMember(ctx, org, team, member)
}

// RemoveMember removes a member or a bot from a team.
func (s *TeamService) RemoveMember(ctx context.Context, org, team, member string) error {
	return s.teams.RemoveTeamMember(ctx, org, team, member)
}

// Mail writes to a team at its address.
func (s *TeamService) Mail(ctx context.Context, org, team, body string) error {
	return s.teams.MailTeam(ctx, org, team, body)
}

// AccountTeams is the signed-in account as the teams read it. A nil
// client is an account never signed in.
type AccountTeams struct {
	Client *account.Client
}

var _ organization.TeamDirectory = AccountTeams{}

// Teams implements organization.TeamDirectory.
func (a AccountTeams) Teams(ctx context.Context, org string) ([]organization.Team, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	teams, err := a.Client.Teams(ctx, org)
	if err != nil {
		return nil, err
	}
	out := make([]organization.Team, 0, len(teams))
	for _, t := range teams {
		out = append(out, organization.Team(t))
	}
	return out, nil
}

// TeamMembers implements organization.TeamDirectory.
func (a AccountTeams) TeamMembers(ctx context.Context, org, team string) ([]string, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	return a.Client.TeamMembers(ctx, org, team)
}

// TeamBots implements organization.TeamDirectory.
func (a AccountTeams) TeamBots(ctx context.Context, org string) ([]organization.TeamBot, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	bots, err := a.Client.TeamBots(ctx, org)
	if err != nil {
		return nil, err
	}
	out := make([]organization.TeamBot, 0, len(bots))
	for _, b := range bots {
		out = append(out, organization.TeamBot(b))
	}
	return out, nil
}

// Presence implements organization.TeamDirectory.
func (a AccountTeams) Presence(ctx context.Context, org string) ([]organization.Presence, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	entries, err := a.Client.Presence(ctx, org)
	if err != nil {
		return nil, err
	}
	out := make([]organization.Presence, 0, len(entries))
	for _, p := range entries {
		out = append(out, organization.Presence(p))
	}
	return out, nil
}

// Abouts implements organization.TeamDirectory.
func (a AccountTeams) Abouts(ctx context.Context, org string, ids []string) (map[string]string, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	return a.Client.Abouts(ctx, org, ids)
}

// CreateTeam implements organization.TeamDirectory.
func (a AccountTeams) CreateTeam(ctx context.Context, org, name, parent string) (organization.Team, error) {
	if a.Client == nil {
		return organization.Team{}, organization.ErrSignedOut
	}
	team, err := a.Client.CreateTeam(ctx, org, name, parent)
	return organization.Team(team), err
}

// RenameTeam implements organization.TeamDirectory.
func (a AccountTeams) RenameTeam(ctx context.Context, org, team, name string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.RenameTeam(ctx, org, team, name)
}

// MoveTeam implements organization.TeamDirectory.
func (a AccountTeams) MoveTeam(ctx context.Context, org, team, parent string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.MoveTeam(ctx, org, team, parent)
}

// DeleteTeam implements organization.TeamDirectory.
func (a AccountTeams) DeleteTeam(ctx context.Context, org, team string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.DeleteTeam(ctx, org, team)
}

// AddTeamMember implements organization.TeamDirectory.
func (a AccountTeams) AddTeamMember(ctx context.Context, org, team, member string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.AddTeamMember(ctx, org, team, member)
}

// RemoveTeamMember implements organization.TeamDirectory.
func (a AccountTeams) RemoveTeamMember(ctx context.Context, org, team, member string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.RemoveTeamMember(ctx, org, team, member)
}

// MailTeam implements organization.TeamDirectory.
func (a AccountTeams) MailTeam(ctx context.Context, org, team, body string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.MailTeam(ctx, org, team, body)
}
