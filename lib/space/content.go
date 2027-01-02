package space

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"
)

// Page is the content of a page: a document, a canvas, a folder or a
// file. A device keeps and writes again every field it does not know.
type Page struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Place  Place  `json:"place"`
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
	// Properties are the values by property ID and Sheet what the page
	// says of the pages under it, both in lib/cowork's form.
	Properties map[string]json.RawMessage `json:"properties,omitempty"`
	Sheet      json.RawMessage            `json:"sheet,omitempty"`
	OwnSheet   bool                       `json:"ownSheet,omitempty"`
	TrashedAt  *time.Time                 `json:"trashedAt,omitempty"`
	File       *File                      `json:"file,omitempty"`
	Author     Who                        `json:"author"`
	Editor     Who                        `json:"editor"`
	CreatedAt  time.Time                  `json:"createdAt"`
	ChangedAt  time.Time                  `json:"changedAt"`
	// Outside names the parts that hold outside words, as the PC that
	// marked them does. No merge takes one away.
	Outside []string `json:"outside,omitempty"`
}

// Place is where a page stands: under Parent, or at the top where it is
// empty, and among its siblings by At, a position [Between] answers.
type Place struct {
	Parent string `json:"parent"`
	At     string `json:"at"`
}

// File is the file of a page. ID is garam's of the finished file, and
// Digest the SHA-256 of its bytes in hexadecimal.
type File struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	Bytes     int64  `json:"bytes"`
	Digest    string `json:"digest"`
}

// Comment is the content of a comment.
type Comment struct {
	Format   int        `json:"format"`
	By       Who        `json:"by"`
	Body     string     `json:"body"`
	At       time.Time  `json:"at"`
	EditedAt *time.Time `json:"editedAt,omitempty"`
	// Talk is the ID of the comment this one answers, Words what of the
	// page's body the conversation is held to, and ClosedAt when it was
	// resolved.
	Talk     string          `json:"talk,omitempty"`
	Words    json.RawMessage `json:"words,omitempty"`
	ClosedAt *time.Time      `json:"closedAt,omitempty"`
	Outside  []string        `json:"outside,omitempty"`
}

// Task is the content of a task. People and bots are named by [Who].
type Task struct {
	Format      int        `json:"format"`
	Title       string     `json:"title"`
	Text        string     `json:"text,omitempty"`
	Status      string     `json:"status"`
	Assignee    Who        `json:"assignee"`
	Accountable Who        `json:"accountable,omitempty"`
	Next        Who        `json:"next,omitempty"`
	RequestedBy Who        `json:"requestedBy"`
	DoneAt      *time.Time `json:"doneAt,omitempty"`
	Due         *Due       `json:"due,omitempty"`
	Origin      string     `json:"origin,omitempty"`
	Links       []string   `json:"links,omitempty"`
	Readers     []Who      `json:"readers,omitempty"`
	Moves       []Move     `json:"moves,omitempty"`
	Questions   []Question `json:"questions,omitempty"`
	// Later and Notices are by [Who].
	Later     map[string]time.Time       `json:"later,omitempty"`
	Notices   map[string]json.RawMessage `json:"notices,omitempty"`
	CreatedAt time.Time                  `json:"createdAt"`
	ChangedAt time.Time                  `json:"changedAt"`
	Outside   []string                   `json:"outside,omitempty"`
}

// Due is a day or a time a task is due, with its end where it has one.
type Due struct {
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
}

// Move is one thing that happened to a task, under an ID its writer
// drew.
type Move struct {
	ID       string    `json:"id"`
	Move     string    `json:"move"`
	By       Who       `json:"by"`
	At       time.Time `json:"at"`
	Status   string    `json:"status"`
	To       Who       `json:"to,omitempty"`
	Note     string    `json:"note,omitempty"`
	Question string    `json:"question,omitempty"`
}

// Question is a question as it was sent and what became of it. Question
// and Answer are in the form personal tasks keep them.
type Question struct {
	ID          string          `json:"id"`
	Question    json.RawMessage `json:"question"`
	By          Who             `json:"by"`
	To          Who             `json:"to,omitempty"`
	At          time.Time       `json:"at"`
	WithdrawnAt *time.Time      `json:"withdrawnAt,omitempty"`
	Answer      json.RawMessage `json:"answer,omitempty"`
}

// Skill is the content of a skill of the person's own (ADR-0431), or of
// an organization's they turned on for bots of theirs, which holds none
// of its words.
type Skill struct {
	Format  int             `json:"format"`
	Kind    string          `json:"kind"`
	Name    string          `json:"name,omitempty"`
	Summary string          `json:"summary,omitempty"`
	Body    string          `json:"body,omitempty"`
	Source  json.RawMessage `json:"source,omitempty"`
	// Reference is set on an organization's alone.
	Reference *Reference `json:"reference,omitempty"`
	// AllBots gives it to every personal bot of the person, on whichever
	// PC, and Bots to those alone. AllOff turns off one given to all.
	AllBots   bool      `json:"allBots"`
	Bots      []Who     `json:"bots,omitempty"`
	AllOff    bool      `json:"allOff,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
	Outside   []string  `json:"outside,omitempty"`
}

// Reaches says whether the skill is given to the bot who.
func (s Skill) Reaches(who Who) bool {
	if _, _, ok := who.Bot(); !ok {
		return false
	}
	return s.AllBots && !s.AllOff || !s.AllBots && slices.Contains(s.Bots, who)
}

// Reference is an organization's skill and the version the person
// accepted.
type Reference struct {
	Org     string `json:"org"`
	Skill   string `json:"skill"`
	Version int64  `json:"version"`
}

// ID is the ID of the item that holds the reference, so that the same
// skill turned on at two PCs is one item.
func (r Reference) ID() string {
	sum := sha256.Sum256([]byte(r.Org + "\n" + r.Skill))
	return "r-" + hex.EncodeToString(sum[:16])
}
