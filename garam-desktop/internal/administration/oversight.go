package administration

import "time"

// Registration is a member's bot the organization holds or was offered.
type Registration struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	// State is requested, active or ended.
	State string `json:"state"`
	// Owner is the member's GRN and OwnerName their name.
	Owner     string `json:"owner"`
	OwnerName string `json:"ownerName"`
	// Soul is the text of the version the organization read, answered
	// by Registration alone and not by the list.
	Soul        string `json:"soul"`
	SoulVersion int    `json:"soulVersion"`
	// Isolation is isolated or on_this_pc, and empty where the
	// registration holds none yet.
	Isolation string    `json:"isolation"`
	CreatedAt time.Time `json:"createdAt"`
}

// BotAccess is one time the owner of a computer, or the owner's own
// bot, opened a registered bot running there.
type BotAccess struct {
	ID string `json:"id"`
	// Bot is the registration's slug and BotName its name.
	Bot     string `json:"bot"`
	BotName string `json:"botName"`
	// Actor is owner or personal_bot; Target is mailbox, chat or
	// credential.
	Actor    string    `json:"actor"`
	Target   string    `json:"target"`
	OpenedAt time.Time `json:"openedAt"`
}

// AccessLog is the access log of an organization's registered bots, as
// the organization answered it in one read: newest first, at most
// AccessLimit.
type AccessLog struct {
	Entries []BotAccess `json:"entries"`
}

// AuditRecord is one decision the organization's policy service kept.
type AuditRecord struct {
	ID       int64  `json:"id"`
	Action   string `json:"action"`
	Subject  string `json:"subject"`
	Resource string `json:"resource"`
	// Outcome is what the policy decided; Kind says whether it was
	// a decision or a change of a rule.
	Outcome string    `json:"outcome"`
	Kind    string    `json:"kind"`
	Count   int64     `json:"count"`
	LastAt  time.Time `json:"lastAt"`
	FirstAt time.Time `json:"firstAt"`
	// The versions a write moved between and the names a rename did,
	// zero and empty on any other record.
	VersionFrom int    `json:"versionFrom"`
	VersionTo   int    `json:"versionTo"`
	NameFrom    string `json:"nameFrom"`
	NameTo      string `json:"nameTo"`
}

// AuditPage is a page of audit records, newest first.
type AuditPage struct {
	Records []AuditRecord `json:"records"`
	// Next is the token that reads the page after this one, empty at
	// the last.
	Next string `json:"next"`
}

// Invitation is an invitation to the organization nobody used yet. It
// holds no token: a token is shown once, by Invited.
type Invitation struct {
	ID string `json:"id"`
	// Role is admin or member.
	Role string `json:"role"`
	// CreatedBy is the GRN of the member who made it.
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Invited is the invitation just made, with the token that joins the
// organization. The token is a bearer secret and is answered only
// here.
type Invited struct {
	Token     string    `json:"token"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expiresAt"`
}
