package organization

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
}

// TeamBot is a bot of an organization, as a team may hold it: one it
// runs, or a personal bot registered with it.
type TeamBot struct {
	// ID is the bot's GRN.
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Presence is what a member or a bot of an organization last reported
// of itself.
type Presence struct {
	// Who is the GRN of the member or the bot.
	Who string `json:"who"`
	// Status is online, away or offline.
	Status string `json:"status"`
}
