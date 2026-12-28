package automation

import (
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
)

// Spec is what the owner says of an automation: the bot it chats to,
// when it fires, whether it is on, which signals wake it and what the
// task it gives may do. Each is a line of the head of its file.
type Spec struct {
	Bot string `json:"bot"`
	// Schedule is when it fires on its own; nil for none.
	Schedule *Schedule `json:"schedule"`
	// Webhook has a signed request from outside start it in place of a
	// schedule (ADR-0428). An automation has one of the two.
	Webhook bool `json:"webhook,omitempty"`
	// GitHub has a pull request or a CI run start it, once, in place of a
	// schedule (ADR-0474). An automation has one of the three.
	GitHub *GitHubEvent `json:"github,omitempty"`
	On     bool         `json:"on"`
	// When is the condition a message would have to meet to wake it. It
	// is read and kept, and no message is offered to it in the first
	// release (ADR-0320 §Errata).
	When Condition `json:"when"`
	// Allow is what the task a firing gives may call, nothing where it
	// is empty.
	Allow Allow `json:"allow"`
}

// GitHubEvent is what of GitHub's starts an automation: the pull request
// PullRequest of Repository closing or merging, or with Checks the CI of
// that pull request, or of the commit, branch or tag Ref, finishing. The
// automation is turned off once it has started, or once Days have passed
// since it was turned on without it.
type GitHubEvent struct {
	Repository  string `json:"repository"`
	PullRequest int    `json:"pullRequest,omitempty"`
	Ref         string `json:"ref,omitempty"`
	Checks      bool   `json:"checks,omitempty"`
	Days        int    `json:"days"`
}

// Status is what the hub records of an automation, kept apart from its
// spec.
type Status struct {
	// LastFiredAt is when it last fired, nil for one that never did.
	LastFiredAt *time.Time `json:"lastFiredAt"`
	// NextAt is when it fires next on its schedule, nil for one held or turned
	// off or with none: its first due time after it last fired or was
	// set, or the time it was read at where that has come. The hub
	// answers it and keeps none.
	NextAt *time.Time `json:"nextAt"`
	// Error is why its last firing failed, or why its file cannot be
	// read; empty for none.
	Error string `json:"error"`
	// Held says it is on and sends nothing: a webhook's bot does not run
	// on an API key (ADR-0377), or a schedule's has yet to start on the
	// key it was given. The hub answers it and keeps none.
	Held bool `json:"held"`
	// Unchecked says it is held because how its bot signs in could not
	// be read, for no other reason.
	Unchecked bool `json:"unchecked"`
	// Restart says it is held until its bot is started again: the bot
	// was given a model key, and its engine still runs on a login.
	Restart bool `json:"restart"`
	// CheckKey says it is held as the bot cannot run on the model key it
	// was given: the key allows no model, or its value is gone.
	CheckKey bool `json:"checkKey"`
	// Address is where a webhook's requests are sent; empty for none and
	// where garam could not be read. The hub answers it and keeps none.
	Address string `json:"address"`
	// Until is when a GitHub automation that is on gives up; nil for
	// every other. The hub answers it and keeps none.
	Until *time.Time `json:"until,omitempty"`
	// Waiting is the word for why a webhook's requests are not taken,
	// empty for none.
	Waiting string `json:"waiting"`
}

// Resource is one automation: its spec, its status, and the instruction
// the owner wrote in plain words, the body of its file.
type Resource struct {
	ID          string `json:"id"`
	Spec        Spec   `json:"spec"`
	Status      Status `json:"status"`
	Instruction string `json:"instruction"`
	// Since is the instant after which a due time is still to be fired:
	// the last due time fired, or when the schedule was set or turned on.
	Since time.Time `json:"-"`
	// Requests are the IDs of the last requests from outside taken for
	// it.
	Requests []string `json:"-"`
	// HookedBy is the ID of the PC that made its webhook, empty for
	// none.
	HookedBy string `json:"-"`
	// Read is what GitHub last answered about a GitHub automation's
	// event.
	Read githubwait.Reading `json:"-"`
	// Created orders the automations as they were made.
	Created time.Time `json:"-"`
}

// Draft is what the owner says of an automation: its spec and its
// instruction.
type Draft struct {
	Spec        Spec   `json:"spec"`
	Instruction string `json:"instruction"`
}
