// Package administration is what an administrator of an organization
// reads of it from garam: the permission rules in force, what the
// signed-in person may do there, and the bots and clusters it holds.
// It reads and changes nothing of this PC.
package administration

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrSignedOut is no account signed in, which has no organization to
// read.
var ErrSignedOut = errorx.NewWithCode(errorx.KindUnauthenticated, "organization.signed_out", "sign in to read the organization", nil)

// ErrNoRegistration is a registration the organization does not keep,
// or a server that keeps none anymore.
var ErrNoRegistration = errorx.NewWithCode(errorx.KindNotFound, "organization.registration_none", "the organization keeps no such registration", nil)

// Policy is one permission rule of the organization.
type Policy struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is permit, guardrail or role-link.
	Kind string `json:"kind"`
	// Status is active or draft.
	Status string `json:"status"`
	// Version is the version in force.
	Version int `json:"version"`
	// ManagedBy names what the platform wrote the rule for, empty on a
	// rule a person made.
	ManagedBy string `json:"managedBy"`
	// Choices is the version in force as picks, absent for one written
	// as code and for a role link.
	Choices *Choices `json:"choices"`
	// Link is a role link's say, absent on any other rule, and Text the
	// code of a permit or guardrail where the list answers it.
	Link *RoleLink `json:"link"`
	Text string    `json:"text"`
	// Resource is the one thing the rule's text is on, empty where it
	// names none.
	Resource string `json:"resource"`
	// DocumentRule is what a sharing setting's rule covers, where
	// choices cannot say it.
	DocumentRule *DocumentRule `json:"documentRule"`
	// UpdatedAt and UpdatedBy are when the rule last changed and who
	// wrote the version in force, empty where the list does not say.
	UpdatedAt *time.Time `json:"updatedAt"`
	UpdatedBy string     `json:"updatedBy"`
}

// DocumentRule is what a sharing setting's rule covers: its kind, the
// people and bots it names and the actions, by the text's names.
type DocumentRule struct {
	Kind       string   `json:"kind"`
	Principals []string `json:"principals"`
	Actions    []string `json:"actions"`
}

// Check is one action to ask whether the person may take, on the
// organization or on one of its resources.
type Check struct {
	Action string `json:"action"`
	// ResourceType and Resource name the resource, both empty for the
	// organization itself.
	ResourceType string `json:"resourceType"`
	Resource     string `json:"resource"`
}

// Decision is what enforcement would answer one check: allow, deny
// or unknown, where a delegation grant is left to decide.
type Decision struct {
	Check
	Decision string `json:"decision"`
}

// Bot is a bot record of the organization with its two reports.
type Bot struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Provisioning is pending, provisioned, ready or failed.
	Provisioning string `json:"provisioning"`
	// Runtime is connected, disconnected or unknown.
	Runtime string    `json:"runtime"`
	Since   time.Time `json:"since"`
}

// Cluster is an operator registered in the organization.
type Cluster struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Manager     string    `json:"manager"`
	Controlled  bool      `json:"controlled"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Computers is what the organization holds to run bots on.
type Computers struct {
	Clusters []Cluster `json:"clusters"`
	Bots     []Bot     `json:"bots"`
}
