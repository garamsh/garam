package administration

import (
	"context"
	"time"
)

// The statuses a check or a trial of a rule's text ends in. Only StatusOK
// carries an answer.
const (
	StatusOK = "ok"
	// StatusBusy is past the minute's bound of a person's checks.
	StatusBusy = "busy"
	// StatusNothing is a trial of something the person may not ask
	// about, whether or not it is there.
	StatusNothing = "nothing"
	StatusFailed  = "failed"
)

// RoleLink is a role given to someone over something.
type RoleLink struct {
	Principal string `json:"principal"`
	Role      string `json:"role"`
	Resource  string `json:"resource"`
	Scope     string `json:"scope"`
}

// RuleBody is what a rule's version says: a text, or a role link.
type RuleBody struct {
	// Kind is permit, guardrail or role-link.
	Kind     string    `json:"kind"`
	Text     string    `json:"text"`
	RoleLink *RoleLink `json:"roleLink"`
}

// RuleVersion is one stored version of a rule.
type RuleVersion struct {
	Version   int      `json:"version"`
	CreatedBy string   `json:"createdBy"`
	Body      RuleBody `json:"body"`
	// CreatedAt is when it was stored, absent where the service does not say.
	CreatedAt *time.Time `json:"createdAt"`
}

// Rule is one permission rule with its versions.
type Rule struct {
	Policy   Policy        `json:"policy"`
	Versions []RuleVersion `json:"versions"`
}

// Entity names one thing of the organization.
type Entity struct {
	Type string `json:"type"`
	GRN  string `json:"grn"`
}

// Target is who or where a rule reaches.
type Target struct {
	Entity *Entity `json:"entity"`
	Within *Entity `json:"within"`
	Kind   string  `json:"kind"`
}

// Condition is one key and value a rule waits on.
type Condition struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Choices is a permit or guardrail as the picks it reads as.
type Choices struct {
	Who     []Target    `json:"who"`
	Actions []string    `json:"actions"`
	Where   []Target    `json:"where"`
	When    []Condition `json:"when"`
}

// Problem is what is wrong with a text, at a line and column counted
// from one, zero where neither is known.
type Problem struct {
	Message string `json:"message"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
}

// Draft is a permit or guardrail to check: as its text, or as choices.
type Draft struct {
	Kind    string   `json:"kind"`
	Text    *string  `json:"text"`
	Choices *Choices `json:"choices"`
}

// Checked is what one check of a draft answers. Text is nil where the
// check writes none.
type Checked struct {
	Status   string    `json:"status"`
	Problems []Problem `json:"problems"`
	Choices  *Choices  `json:"choices"`
	Text     *string   `json:"text"`
}

// Trial is a text that is not in use, asked what some actions on one
// resource come to.
type Trial struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	// Policy is the stored rule the text would replace, empty for one
	// not yet made.
	Policy   string            `json:"policy"`
	Subject  Entity            `json:"subject"`
	Actions  []string          `json:"actions"`
	Resource Entity            `json:"resource"`
	Context  map[string]string `json:"context"`
}

// Decisions is what is decided now and once the text is in use, empty
// where nothing is decided.
type Decisions struct {
	Now     string `json:"now"`
	Applied string `json:"applied"`
}

// Tried is what one trial answers.
type Tried struct {
	Status   string    `json:"status"`
	Problems []Problem `json:"problems"`
	// Results are one for each action asked, in that order.
	Results []TriedAction `json:"results"`
}

// TriedAction is what one action of a trial is answered.
type TriedAction struct {
	Action string `json:"action"`
	// Needs are the context keys the question left out.
	Needs []string `json:"needs"`
	Decisions
	// ForOwner is set for a bot a person owns, where acting for them
	// decides something else.
	ForOwner *Decisions `json:"forOwner"`
	// Rules are those Now rests on, none for a denial no rule made, and
	// null where the person may not be told them.
	Rules []TriedRule `json:"rules"`
}

// TriedRule is a rule a decision rests on, without a name where it is one
// of the system's.
type TriedRule struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Named is a thing of the organization by the name a person knows it.
type Named struct {
	GRN  string `json:"grn"`
	Name string `json:"name"`
}

// CatalogueAction is an action of the catalogue with who may do it and
// to what.
type CatalogueAction struct {
	Name       string   `json:"name"`
	Principals []string `json:"principals"`
	Resources  []string `json:"resources"`
}

// Names is what a rule can be written from. A list the person may not
// read, or one not answered, is empty; the text can still be written.
type Names struct {
	Org           Named             `json:"org"`
	Members       []Named           `json:"members"`
	Teams         []Named           `json:"teams"`
	Bots          []Named           `json:"bots"`
	Projects      []Named           `json:"projects"`
	Installations []Named           `json:"installations"`
	Operators     []Named           `json:"operators"`
	Clusters      []Named           `json:"clusters"`
	Catalogue     []CatalogueAction `json:"catalogue"`
	// Unread is the lists that could not be read, whole or in part,
	// by their member's name, so one is not taken for empty.
	Unread []string `json:"unread"`
}

func (s *service) Rule(ctx context.Context, org, rule string) (Rule, error) {
	if !s.account.SignedIn(ctx) {
		return Rule{}, ErrSignedOut
	}
	return s.account.Rule(ctx, org, rule)
}

func (s *service) RuleNames(ctx context.Context, org string) (Names, error) {
	if !s.account.SignedIn(ctx) {
		return Names{}, ErrSignedOut
	}
	return s.account.RuleNames(ctx, org)
}

func (s *service) CheckRule(ctx context.Context, org string, draft Draft) (Checked, error) {
	if !s.account.SignedIn(ctx) {
		return Checked{}, ErrSignedOut
	}
	return s.account.CheckRule(ctx, org, draft)
}

func (s *service) TryRule(ctx context.Context, org string, trial Trial) (Tried, error) {
	if !s.account.SignedIn(ctx) {
		return Tried{}, ErrSignedOut
	}
	return s.account.TryRule(ctx, org, trial)
}

func (s *service) CreateRule(ctx context.Context, org, name, kind, text string) (string, error) {
	if !s.account.SignedIn(ctx) {
		return "", ErrSignedOut
	}
	return s.account.CreateRule(ctx, org, name, kind, text)
}

func (s *service) SaveRuleVersion(ctx context.Context, org, rule, kind, text string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.SaveRuleVersion(ctx, org, rule, kind, text)
}

func (s *service) ActivateRule(ctx context.Context, org, rule string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.ActivateRule(ctx, org, rule)
}

func (s *service) UseRuleVersion(ctx context.Context, org, rule string, version int) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.UseRuleVersion(ctx, org, rule, version)
}

func (s *service) DeleteRule(ctx context.Context, org, rule string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.DeleteRule(ctx, org, rule)
}

func (s *service) RuleHistory(ctx context.Context, org, rule, token string) (AuditPage, error) {
	if !s.account.SignedIn(ctx) {
		return AuditPage{}, ErrSignedOut
	}
	return s.account.RuleHistory(ctx, org, rule, token)
}
