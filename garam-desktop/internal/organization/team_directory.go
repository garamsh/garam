package organization

import "context"

// TeamDirectory is the teams of an organization as the signed-in
// account reads and changes them. The platform decides what the account
// may do; a refusal is the error.
type TeamDirectory interface {
	// Teams answers every team of org the account may read.
	Teams(ctx context.Context, org string) ([]Team, error)
	// TeamMembers answers the GRNs of team's members.
	TeamMembers(ctx context.Context, org, team string) ([]string, error)
	// TeamBots answers org's bots and the bots registered with it.
	TeamBots(ctx context.Context, org string) ([]TeamBot, error)
	// Presence answers who of org has reported a status.
	Presence(ctx context.Context, org string) ([]Presence, error)
	// Abouts answers what each of ids, by GRN, says it does, for those
	// that say it.
	Abouts(ctx context.Context, org string, ids []string) (map[string]string, error)
	// CreateTeam makes a team under the team whose GRN parent is, at
	// the top where parent is empty.
	CreateTeam(ctx context.Context, org, name, parent string) (Team, error)
	// RenameTeam renames team.
	RenameTeam(ctx context.Context, org, team, name string) error
	// MoveTeam puts team under the team whose GRN parent is, at the
	// top where parent is empty.
	MoveTeam(ctx context.Context, org, team, parent string) error
	// DeleteTeam deletes team.
	DeleteTeam(ctx context.Context, org, team string) error
	// AddTeamMember adds the member or bot whose GRN member is.
	AddTeamMember(ctx context.Context, org, team, member string) error
	// RemoveTeamMember removes the member or bot from team.
	RemoveTeamMember(ctx context.Context, org, team, member string) error
	// MailTeam writes body to team at its address, as the person.
	MailTeam(ctx context.Context, org, team, body string) error
}
