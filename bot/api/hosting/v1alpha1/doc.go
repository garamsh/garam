// Package v1alpha1 is version v1alpha1 of garam-bot's hosting interface, interface 9: the protocol by
// which a host of Bots, garam-bot run, takes the Bots its place assigns it and reports each one's
// availability and tasks. These are its names, bounds and bodies. README.md beside this file is the normative
// specification, and openapi.yaml its wire form.
package v1alpha1

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// SpecRelease is the release of v1alpha1's specification this package states (VER-1).
const SpecRelease = "0.13.0"

// Version is the version of the protocol these names speak.
const Version = "hosting/v1alpha1"

// PathPrefix is the prefix of every call (T-2).
const PathPrefix = "/" + Version + "/"

// ClusterAudience is the audience of the place credential at a cluster, a projected ServiceAccount
// token (CRED-1).
const ClusterAudience = "garam-hosting"

// Paths below PathPrefix (T-2).
const (
	// AssignmentPath is the assignment's long poll (ASSIGN-1).
	AssignmentPath = PathPrefix + "assignment"
	// BotsPath is followed by a bot's name and AvailabilitySuffix (REP-1), by its name, TasksSegment
	// and a task's identifier (TASK-1), or by its name, MessagesSegment, a message's identifier and
	// EnvironmentSuffix (ENV-1).
	BotsPath           = PathPrefix + "bots/"
	AvailabilitySuffix = "/availability"
	TasksSegment       = "/tasks/"
	// MessagesSegment and EnvironmentSuffix name a message's environment (ENV-1). Since 0.4.0.
	MessagesSegment   = "/messages/"
	EnvironmentSuffix = "/environment"
	// FilesSuffix names a message's files in place of EnvironmentSuffix (FILES-1). Since 0.5.0.
	FilesSuffix = "/files"
	// ItemsSegment follows a task's path and is followed by an item's identifier (ITEM-1). Since 0.6.0.
	ItemsSegment = "/items/"
	// UsageSuffix follows a task's path (USAGE-1). Since 0.7.0.
	UsageSuffix = "/usage"
	// SuggestionSuffix follows a message's path (SUGGEST-1). Since 0.11.0.
	SuggestionSuffix = "/suggestion"
	// StepsSuffix follows a task's path (STEPS-1). Since 0.12.0.
	StepsSuffix = "/steps"
)

// AttachmentsDir is the directory of the Bot's workspace a message's files are put in, a directory of
// the message's identifier under it (FILES-2). Since 0.5.0.
const AttachmentsDir = "/workspace/attachments/"

// The query parameters of the assignment (ASSIGN-2).
const (
	QueryAfter = "after"
	QueryWait  = "wait"
)

// The headers a call reads and answers.
const (
	// HeaderProof carries the client's DPoP proof (PROOF-1).
	HeaderProof = "DPoP"
	// HeaderAuthenticate carries the DPoP challenge of every 401 (PROOF-1).
	HeaderAuthenticate = "WWW-Authenticate"
	// HeaderRetryAfter carries how long to wait, in seconds (REN-1).
	HeaderRetryAfter = "Retry-After"
)

// The bounds the specification sets.
const (
	// MaxWait is the longest a server holds an assignment, and DefaultWait the hold a request that
	// names none asks for (ASSIGN-2).
	MaxWait     = 50 * time.Second
	DefaultWait = MaxWait
	// ReportEvery is the longest a client goes between two reports of one bot (REP-2).
	ReportEvery = 30 * time.Second
	// ReportStale is the age past which the place reads a bot's latest report as Unresponsive (REP-3).
	ReportStale = 60 * time.Second
	// ProofWindow is how far a proof's iat may be from the server's clock (PROOF-1).
	ProofWindow = 60 * time.Second
	// ProofMemory is how long a server remembers a proof's jti (PROOF-1).
	ProofMemory = 2 * ProofWindow
	// MaxCredentialLife bounds a credential's exp - iat (CRED-2).
	MaxCredentialLife = time.Hour
	// MaxMessageBytes is the most a report's message holds (REP-1).
	MaxMessageBytes = 1 << 10
	// MaxSummary is the most characters a task's summary holds (TASK-1).
	MaxSummary = daemon.MaxSummary
	// MaxLinks is the most links a task holds, and MaxLinkURL the most bytes of a link's URL (TASK-1).
	MaxLinks   = daemon.MaxLinks
	MaxLinkURL = daemon.MaxLinkURL
	// MaxItemSteps is the most steps an item holds, and MaxStep the most characters of one (ITEM-1).
	// Since 0.6.0.
	MaxItemSteps = daemon.MaxItemSteps
	MaxStep      = daemon.MaxStep
	// MaxUsageLimits is the most limits a usage report names (USAGE-1). Since 0.7.0.
	MaxUsageLimits = daemon.MaxUsageLimits
	// MaxStepsBody is the most bytes of a report of steps (STEPS-1). Since 0.12.0.
	MaxStepsBody = 1 << 20
)

// Code names a refusal (T-3).
type Code string

const (
	// CodeInvalid is a body, member, query or path the specification refuses.
	CodeInvalid Code = "invalid"
	// CodeInvalidCredential is a place credential CRED-2 refuses.
	CodeInvalidCredential Code = "invalid_credential"
	// CodeInvalidDPoPProof is a proof PROOF-1 refuses.
	CodeInvalidDPoPProof Code = "invalid_dpop_proof"
	// CodeInvalidKey is a proof signed by another key than the one pinned to the host instance (PIN-1).
	CodeInvalidKey Code = "invalid_key"
	// CodeUnknownHost is a credential naming no host instance the place runs (HOST-1).
	CodeUnknownHost Code = "unknown_host"
	// CodeUnknownBot is a report or a task of a bot the place has not assigned to the host instance (REP-1, TASK-1).
	CodeUnknownBot Code = "unknown_bot"
	// CodeNoHome is a message's files for a bot that has no workspace to put them in (FILES-3).
	CodeNoHome Code = "no_home"
	// CodeMessageDone is the environment of a message whose task ended (ENV-4). Since 0.9.0.
	CodeMessageDone Code = "message_done"
	// CodeNotFound is a call the protocol does not name.
	CodeNotFound Code = "not_found"
	// CodeTemporarilyUnavailable is a 429 past a limit, or a 503 the server cannot answer now.
	CodeTemporarilyUnavailable Code = "temporarily_unavailable"
)

// Codes is every code of Code, for a reader that checks an answer names one of them.
var Codes = []Code{
	CodeInvalid, CodeInvalidCredential, CodeInvalidDPoPProof, CodeInvalidKey, CodeUnknownHost,
	CodeUnknownBot, CodeNoHome, CodeMessageDone, CodeNotFound, CodeTemporarilyUnavailable,
}

// ErrorBody is every refusal's body (T-3).
type ErrorBody struct {
	Error       Code   `json:"error"`
	Description string `json:"error_description,omitempty"`
}

// Assignment is the assignment's answer (ASSIGN-1): every Bot the place assigns the host instance.
type Assignment struct {
	// Cursor names this assignment. An answer whose cursor is the one asked after carries the same Bots.
	Cursor string `json:"cursor"`
	// Namespace is the one namespace the host instance's Bots are of.
	Namespace string `json:"namespace"`
	// PC is true where the place is a PC, so the host sets interface 2's model.userLogin (PLACE-1).
	PC bool `json:"pc,omitempty"`
	// Bots is every Bot assigned, empty where none is, in name order.
	Bots []AssignedBot `json:"bots"`
}

// AssignedBot is one Bot of an assignment and what the place gives with it.
type AssignedBot struct {
	// Bot is the Bot in interface 1's file form, as JSON.
	Bot json.RawMessage `json:"bot"`
	// Binding is the controller binding the Bot's owner names, in the schema of interface 12's BIND-1,
	// present only for a Bot a controller declared.
	Binding json.RawMessage `json:"binding,omitempty"`
	// Drain is true while the bot is to take no new message and finish the one in hand (DRAIN-1).
	Drain bool `json:"drain,omitempty"`
	// Resume is, while Drain is true, the message of the task in hand, which the bot takes again where
	// another part or host took it before (DRAIN-3). Since 0.10.0.
	Resume string `json:"resume,omitempty"`
	// Wake grows each time the login the Bot's workspace was last refused for has come back, and is 0
	// while none has (ASSIGN-4). Since 0.8.0.
	Wake int64 `json:"wake,omitempty"`
	// StopMessages are the messages whose task the Bot is to stop, and never to begin (STEPS-4). Since
	// 0.12.0.
	StopMessages []string `json:"stopMessages,omitempty"`
}

// Report is one bot's availability, as its part reports it (REP-1).
type Report struct {
	Available bool `json:"available"`
	// Reason is Available where Available is true, and otherwise interface 1's STA-2 reason the part
	// holds.
	Reason string `json:"reason"`
	// Since is when the availability last changed, in RFC 3339.
	Since string `json:"since"`
	// ObservedGeneration is the generation of the Bot the part runs.
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
	// Message is display text, at most MaxMessageBytes.
	Message string `json:"message,omitempty"`
}

// ReasonAvailable is the one reason of an available bot (REP-1).
const ReasonAvailable = "Available"

// reasonForm is the form of a condition's reason, as Kubernetes holds it.
var reasonForm = regexp.MustCompile(`^[A-Za-z]([A-Za-z0-9_,:]*[A-Za-z0-9_])?$`)

// CheckReport refuses a report REP-1 does not take.
func CheckReport(r Report) error {
	since, err := time.Parse(time.RFC3339, r.Since)
	switch {
	case len(r.Reason) == 0 || len(r.Reason) > 1024 || !reasonForm.MatchString(r.Reason):
		return fmt.Errorf("reason %q is not a condition's reason", r.Reason)
	case r.Available != (r.Reason == ReasonAvailable):
		return errors.New("a report is available exactly where its reason is Available")
	case err != nil:
		return fmt.Errorf("since is not RFC 3339: %w", err)
	case since.IsZero():
		return errors.New("since is zero")
	case r.ObservedGeneration < 0:
		return errors.New("observedGeneration is negative")
	case len(r.Message) > MaxMessageBytes:
		return fmt.Errorf("the message holds more than %d bytes", MaxMessageBytes)
	}
	return nil
}

// Task is one task of a bot as its part reports it (TASK-1): in hand where Outcome is empty, and
// otherwise ended.
type Task struct {
	// Summary is one line of at most MaxSummary characters that names the task (TASK-2).
	Summary string `json:"summary"`
	// Outcome is how the task ended: done, failed or cancelled, an open enumeration.
	Outcome string `json:"outcome,omitempty"`
	// Links are what the bot's agent adapter reported of an ended task.
	Links []daemon.Link `json:"links,omitempty"`
	// Message is the identifier of the message the task handles, interface 12's MSG-1 id for a
	// message given over that API. Since 0.3.0.
	Message string `json:"message,omitempty"`
}

// Item is one item of a bot's task as its part reports it (ITEM-1): a worker or subagent the task's
// harness runs, running where Outcome is empty, and otherwise ended. Since 0.6.0.
type Item struct {
	// Summary is one line of at most MaxSummary characters that names the item (ITEM-2).
	Summary string `json:"summary"`
	// Outcome is how the item ended: done, failed or cancelled, an open enumeration.
	Outcome string `json:"outcome,omitempty"`
	// Steps name the tools the item called so far, oldest first, the newest MaxItemSteps alone.
	Steps []string `json:"steps,omitempty"`
}

// Usage is what a task's harness said of the usage limits of the account it runs on (USAGE-1), as
// interface 2's USE-1 reports it. Since 0.7.0.
type Usage struct {
	// Limits are the limits it named, each window once.
	Limits []UsageLimit `json:"limits"`
	// Refused is true where the provider refuses the account's requests over a limit, and ResumesAt when
	// it takes them again, where the harness named it.
	Refused   bool       `json:"refused,omitempty"`
	ResumesAt *time.Time `json:"resumesAt,omitempty"`
}

// MaxSuggestionBytes is the longest suggestion a host hands on (SUGGEST-1).
const MaxSuggestionBytes = 500

// Suggestion is what a task's harness suggests the person says after a message (SUGGEST-1), as
// interface 2's suggestion event carries it. It is what was said in a conversation: a place holds it in
// memory alone and puts it in no log line, status or refusal. Since 0.11.0.
type Suggestion struct {
	Text string `json:"text"`
}

// CheckSuggestion refuses a suggestion, of the message named, that SUGGEST-1 does not take. No refusal
// of it says the text.
func CheckSuggestion(message string, s Suggestion) error {
	switch {
	case !ValidMessageID(message):
		return errors.New("the message's identifier is not of MSG-1's form")
	case s.Text == "" || len(s.Text) > MaxSuggestionBytes:
		return fmt.Errorf("a suggestion is of 1 to %d bytes", MaxSuggestionBytes)
	case !agent.ShowableSuggestion(s.Text):
		return errors.New("a suggestion is one line of characters that show")
	}
	return nil
}

// StepsReport is what a task's steps became since the last report, each whole but for its output, which
// stands where a report names none (STEPS-1). An empty one says only that the task's harness was heard
// of. Since 0.12.0.
type StepsReport struct {
	Steps []daemon.StepContent `json:"steps"`
}

// StepsAnswer answers a report of steps: Watched is true while somebody reads the steps, so the host
// reports the output of a running step (STEPS-3). Since 0.12.0.
type StepsAnswer struct {
	Watched bool `json:"watched"`
}

// CheckSteps refuses a report of steps, under its task's identifier, that STEPS-1 does not take.
func CheckSteps(task string, r StepsReport) error {
	switch {
	case !taskIDForm.MatchString(task):
		return fmt.Errorf("the task's identifier %q is not a DNS label", task)
	case r.Steps == nil:
		return errors.New("a report has steps, none where it has nothing to say of one")
	case len(r.Steps) > daemon.MaxMessageSteps:
		return fmt.Errorf("a report names at most %d steps", daemon.MaxMessageSteps)
	}
	for _, step := range r.Steps {
		if err := daemon.CheckStep(step); err != nil {
			return err
		}
	}
	return nil
}

// UsageLimit is one of an account's usage limits.
type UsageLimit struct {
	// Window is what the limit counts over, fiveHour or week, an open enumeration.
	Window string `json:"window"`
	// Percent is how much of it is used, 0 to 100, absent where the harness named none.
	Percent *float64 `json:"percent,omitempty"`
	// Limited is true where the limit is reached.
	Limited bool `json:"limited,omitempty"`
	// ResetsAt is when the window begins anew, absent where the harness named none.
	ResetsAt *time.Time `json:"resetsAt,omitempty"`
}

var (
	// windowForm is the form of a usage limit's window.
	windowForm = regexp.MustCompile(`^[a-z][A-Za-z0-9]{0,31}$`)
	// taskIDForm is a DNS label.
	taskIDForm  = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
	outcomeForm = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	// messageForm is interface 12's MSG-1 form of a message's identifier.
	messageForm = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)
)

// MessageEnvironment is the answer of a message's environment (ENV-1): the variables the place holds
// for the message, by name, which the host gives the harness of the message's task alone (interface
// 2's ENV-1). Since 0.4.0.
type MessageEnvironment struct {
	Environment map[string]string `json:"environment"`
}

// MessageFiles is the answer of a message's files (FILES-1): the files the place put in the bot's
// workspace for the message, in the order the client gave them. Since 0.5.0.
type MessageFiles struct {
	Files []MessageFile `json:"files"`
}

// MessageFile is one file the place put in the workspace (FILES-2).
type MessageFile struct {
	// Name is the name the client gave the file, and Type its media type where it gave one.
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
	// Size is the file's length in bytes.
	Size int64 `json:"size"`
	// Path is where the file is in the workspace: AttachmentsDir, the message's identifier, and Name.
	Path string `json:"path"`
}

// FilePath is where the place puts the file name of the message message in the workspace (FILES-2).
func FilePath(message, name string) string { return AttachmentsDir + message + "/" + name }

// CheckItem refuses an item, under its task's identifier and its own, that ITEM-1 does not take.
func CheckItem(task, id string, it Item) error {
	switch {
	case !taskIDForm.MatchString(task):
		return fmt.Errorf("the task's identifier %q is not a DNS label", task)
	case !taskIDForm.MatchString(id):
		return fmt.Errorf("the item's identifier %q is not a DNS label", id)
	case !oneLine(it.Summary, MaxSummary):
		return fmt.Errorf("a summary is one line of 1 to %d characters", MaxSummary)
	case it.Outcome != "" && !outcomeForm.MatchString(it.Outcome):
		return fmt.Errorf("outcome %q is not an outcome", it.Outcome)
	case len(it.Steps) > MaxItemSteps:
		return fmt.Errorf("an item holds at most %d steps", MaxItemSteps)
	}
	for _, step := range it.Steps {
		if !oneLine(step, MaxStep) {
			return fmt.Errorf("a step is one line of 1 to %d characters", MaxStep)
		}
	}
	return nil
}

// CheckUsage refuses a usage report, under its task's identifier, that USAGE-1 does not take.
func CheckUsage(task string, u Usage) error {
	switch {
	case !taskIDForm.MatchString(task):
		return fmt.Errorf("the task's identifier %q is not a DNS label", task)
	case len(u.Limits) > MaxUsageLimits:
		return fmt.Errorf("a report names at most %d limits", MaxUsageLimits)
	case u.Limits == nil && !u.Refused:
		return errors.New("a report has limits, none of them where it says alone that requests are refused no longer")
	case u.ResumesAt != nil && !u.Refused:
		return errors.New("resumesAt is of requests that are refused")
	}
	seen := map[string]bool{}
	for _, l := range u.Limits {
		switch {
		case !windowForm.MatchString(l.Window):
			return fmt.Errorf("window %q is not a window", l.Window)
		case seen[l.Window]:
			return fmt.Errorf("window %q is named twice", l.Window)
		case l.Percent != nil && (*l.Percent < 0 || *l.Percent > 100):
			return errors.New("percent is not of 0 to 100")
		}
		seen[l.Window] = true
	}
	return nil
}

// oneLine says whether s is one line of 1 to most characters.
func oneLine(s string, most int) bool {
	return s != "" && !strings.ContainsAny(s, "\r\n") && utf8.RuneCountInString(s) <= most
}

// ValidMessageID says whether id is interface 12's MSG-1 form of a message's identifier (ENV-1).
func ValidMessageID(id string) bool { return messageForm.MatchString(id) }

// CheckTask refuses a task, under its identifier, that TASK-1 does not take.
func CheckTask(id string, t Task) error {
	switch {
	case !taskIDForm.MatchString(id):
		return fmt.Errorf("the task's identifier %q is not a DNS label", id)
	case t.Summary == "" || strings.ContainsAny(t.Summary, "\r\n") || utf8.RuneCountInString(t.Summary) > MaxSummary:
		return fmt.Errorf("a summary is one line of 1 to %d characters", MaxSummary)
	case t.Outcome != "" && !outcomeForm.MatchString(t.Outcome):
		return fmt.Errorf("outcome %q is not an outcome", t.Outcome)
	case t.Outcome == "" && len(t.Links) > 0:
		return errors.New("a task in hand has no links")
	case t.Message != "" && !messageForm.MatchString(t.Message):
		return fmt.Errorf("message %q is not a message's identifier", t.Message)
	case len(t.Links) > MaxLinks:
		return fmt.Errorf("a task holds at most %d links", MaxLinks)
	}
	for _, link := range t.Links {
		u, err := url.Parse(link.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || len(link.URL) > MaxLinkURL {
			return fmt.Errorf("a link is an http or https URL of at most %d bytes", MaxLinkURL)
		}
	}
	return nil
}
