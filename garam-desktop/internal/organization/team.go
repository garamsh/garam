package organization

import "github.com/garamsh/garam/garam-desktop/internal/document"

// Team is one of an organization's teams, which the platform calls a
// group. It is no group of this PC's hub.
type Team struct {
	// ID is what the organization's paths name the team by.
	ID  string `json:"id"`
	GRN string `json:"grn"`
	// Name is what the organization calls it.
	Name string `json:"name"`
	// Parent is the GRN of the team it stands directly under, empty at
	// the top and where the account may not read that team.
	Parent string `json:"parent"`
	// About is what the team does, in one line.
	About string `json:"about"`
	// Contact is the address of who receives the team's mail, empty
	// where it names nobody and where the account may not change it.
	Contact string `json:"contact"`
}

// TeamBot is a bot of an organization, as a team may hold it: one it
// runs, or a personal bot registered with it.
type TeamBot struct {
	// ID is the bot's GRN.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Look is how a registered bot's owner draws it, nil where garam
	// answers none.
	Look *document.Look `json:"look,omitempty"`
}

// Presence is what a member or a bot of an organization last reported
// of itself.
type Presence struct {
	// Who is the GRN of the member or the bot.
	Who string `json:"who"`
	// Status is online, away or offline.
	Status string `json:"status"`
	// Doing is the title of the page a bot is working on.
	Doing string `json:"doing"`
	// Judged and Reason are what garam judges of a bot on a cluster;
	// empty for anyone else.
	Judged string `json:"judged"`
	Reason string `json:"reason"`
}
