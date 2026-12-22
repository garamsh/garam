// Package tasktool is the task tools a bot is served: their names, their input schemas, what a call
// does, and the form its answer takes (garam ADR-0377 decision 13). A program that serves a bot its
// tools (the desktop's hub, a cluster's connector) gives it a Tasks, the tasks of one Cowork as that
// bot, and hands each call to Call, so a bot reads and works a task the same way at every place. It
// is no interface of its own, and states no requirement.
//
// What others wrote reaches a bot only under an answer's `material`, quoted line by line: see
// material.go.
package tasktool

import (
	"context"
	"errors"
	"time"
)

// Standing is where the writer of something stands to the bot that reads it.
type Standing string

// The standings of a writer.
const (
	// StandingOwner is the owner of the PC the bot runs on, in a personal Cowork.
	StandingOwner Standing = "owner"
	// StandingOwnersBot is another bot of that owner's, on the same PC.
	StandingOwnersBot Standing = "owners_bot"
	// StandingInOrg is a member or a bot of the organization whose Cowork the task is in.
	StandingInOrg Standing = "in_org"
	// StandingUnknown is a writer nothing is known of.
	StandingUnknown Standing = "unknown"
)

// Person is a person or a bot a task names. ID is what the Cowork names them by.
type Person struct {
	ID string
	// Name is what they call themselves, so it is material as a title is.
	Name     string
	Bot      bool
	Standing Standing
}

// Button is an answer a question offers. Kind is primary, default or danger.
type Button struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Note  string `json:"note"`
}

// Ask is a question as a bot sends it.
type Ask struct {
	Text    string
	Buttons []Button
}

// Answer is the one answer to a question: a button by its place from 0, with its label, or words.
type Answer struct {
	Button *int
	Label  string
	Words  string
	By     Person
	At     time.Time
}

// Question is a question sent with a task, as the bot reads it.
type Question struct {
	ID      string
	Text    string
	Buttons []Button
	By      Person
	At      time.Time
	// Yours says it is open and the bot may answer it now.
	Yours     bool
	Withdrawn bool
	Answer    *Answer
}

// Move is one thing that happened to a task.
type Move struct {
	ID     string
	Move   string
	By     Person
	At     time.Time
	Status string
	To     *Person
	Note   string
	// Question is the ID of the one the move sent, answered or took back.
	Question string
}

// Task is a page with an assignee, as the bot reads it.
type Task struct {
	ID     string
	Title  string
	Status string
	Stage  string
	// Assignee is whom it is given to, and RequestedBy who asked for it.
	Assignee    Person
	RequestedBy Person
	Accountable *Person
	// Next is whom a task in review waits on.
	Next *Person
	Due  string
	// Last is the latest move, whose ID a write names; it is empty where there is none.
	Last Move
	// OpenQuestions is how many of its questions are open.
	OpenQuestions int
	// Moves are those the bot may make now.
	Moves []string
}

// Page is a task with its page and what happened to it.
type Page struct {
	Task Task
	Body string
	// Editor is who last wrote the page.
	Editor Person
	// Moves are the latest moves, the first first. More says there are earlier ones that were not read.
	Moves []Move
	More  bool
	// Questions are the page's, the first first.
	Questions []Question
}

// List is the tasks that name the bot. More says it left some out.
type List struct {
	Tasks []Task
	More  bool
}

// Draft is a new task. Assignee is whom it is given to, as the Cowork names them.
type Draft struct {
	Title    string
	Body     string
	Assignee string
	Due      string
	// Parent is the ID of the page it goes under, the top where empty.
	Parent string
	Ask    *Ask
}

// MoveDraft is a move the bot makes. Move is one of the Move constants.
type MoveDraft struct {
	Move string
	// Over is the ID of the task's last move as the bot read it.
	Over string
	// To is whom an assign gives the task to, or an ask asks; an ask of nobody asks who asked for the
	// task.
	To   string
	Note string
	Ask  *Ask
}

// The moves of the tools.
const (
	MoveAssign   = "assign"
	MoveTake     = "take"
	MoveProgress = "progress"
	MoveWait     = "wait"
	MoveAsk      = "ask"
	MoveReturn   = "return"
	MoveFinish   = "finish"
)

// AnswerDraft is the bot's answer to a question: a button by its place from 0, or words.
type AnswerDraft struct {
	// Over is the ID of the task's last move as the bot read it.
	Over   string
	Button *int
	Words  string
}

// ErrMoved is a write over a move that is no longer the task's last: something happened to the task
// since the bot read it, and nothing was written. A Tasks answers an error that wraps it.
var ErrMoved = errors.New("the task has moved since")

// Tasks is the tasks of one Cowork as one bot: each call acts as that bot, and the Cowork decides
// what it may. Its errors are in the words of whoever serves it, never in another writer's.
type Tasks interface {
	// Self answers how the Cowork names the bot.
	Self(ctx context.Context) (string, error)
	// List answers the open tasks that name the bot, or the done ones.
	List(ctx context.Context, done bool) (List, error)
	Read(ctx context.Context, id string) (Page, error)
	Give(ctx context.Context, d Draft) (Task, error)
	// Move makes one move on a task, or gives a page that is no task yet. It answers ErrMoved where
	// d.Over is not the task's last move.
	Move(ctx context.Context, id string, d MoveDraft) (Task, error)
	// Answer keeps the bot's answer to a question. It answers ErrMoved where d.Over is not the task's
	// last move.
	Answer(ctx context.Context, id, question string, d AnswerDraft) (Task, error)
}
