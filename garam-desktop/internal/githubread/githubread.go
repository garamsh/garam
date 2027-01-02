// Package githubread reads and writes the repositories the owner picked,
// with the sign-in the GitHub connector keeps. It gives a text only
// where everyone who wrote it may write to the repository (ADR-0506
// decisions 1 to 3, 5 and 6).
package githubread

import "time"

// Pick is a repository the owner picked for the tools, as owner/name,
// with GitHub's number of it, and the apps they trust to write in it.
type Pick struct {
	Repository string
	// ID is read from GitHub as the repository is picked. A read is
	// answered only where the name still leads to it.
	ID   int64
	Apps []App
	// Workflows is the paths of the workflows whose logs may be read.
	// Nil, as the owner picks, takes those that only events of
	// ADR-0506 decision 3 begin, a scheduled one left out.
	Workflows []string
	// Switches are the heavy writes the owner turned on.
	Switches Switches
}

// Switches is what of a picked repository a bot may do that is hard to
// take back, as the owner turned on for it (ADR-0506 decision 6). All
// are off as a repository is picked.
type Switches struct {
	// Merge is a merge, an entry of the merge queue and an approval.
	Merge bool
	// Workflows is the start of a workflow.
	Workflows bool
	// Releases is a release.
	Releases bool
}

// Picked is what a pick left out.
type Picked struct {
	// WorkflowsUnread counts the workflows past what a pick looks at,
	// none of which is allowed.
	WorkflowsUnread int
}

// App is an app the owner trusts. The owner names its slug; its numbers
// are read from GitHub as the repository is picked, and stay with the
// app where its slug passes to another.
type App struct {
	Slug string
	// Bot is the number of the account the app writes as.
	Bot int64
	// ID is the app's own number, zero where GitHub does not show it.
	ID int64
}

// Part is what of a pull request or an issue is read.
type Part string

// The parts. An issue has Overview and Comments alone.
const (
	Overview Part = "overview"
	Comments Part = "comments"
	Reviews  Part = "reviews"
	Threads  Part = "threads"
	Commits  Part = "commits"
	Files    Part = "files"
	Diff     Part = "diff"
)

// State chooses what a list holds.
type State string

// The states of a list. Merged is of pull requests alone.
const (
	Open   State = "open"
	Closed State = "closed"
	Merged State = "merged"
)

// Query is one read. With no Number it lists those of State.
type Query struct {
	Repository string
	Number     int
	Part       Part
	State      State
	// After is the Next of the answer before, of a list or of a part.
	After string
}

// Item is a pull request or an issue. A member that was hidden, or
// that the read does not give, is empty.
type Item struct {
	Number int      `json:"number"`
	State  string   `json:"state"`
	Draft  bool     `json:"draft,omitempty"`
	Title  string   `json:"title,omitempty"`
	Author string   `json:"author,omitempty"`
	Body   string   `json:"body,omitempty"`
	Labels []string `json:"labels,omitempty"`
	// Base and Head name a pull request's branches. Head is empty for
	// one of a fork, and HeadSHA is its commit either way.
	Base    string    `json:"base,omitempty"`
	Head    string    `json:"head,omitempty"`
	HeadSHA string    `json:"headSha,omitempty"`
	Fork    bool      `json:"fromFork,omitempty"`
	Updated time.Time `json:"updated"`
}

// Totals is all that is given of the files a fork's pull request
// changes: a path is words its writer chose.
type Totals struct {
	Files     int `json:"files"`
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
}

// Post is a comment, a review or a commit's message.
type Post struct {
	Author string    `json:"author,omitempty"`
	At     time.Time `json:"at"`
	Body   string    `json:"body,omitempty"`
	// State is a review's verdict.
	State string `json:"state,omitempty"`
	// Path and Line place a comment of a review thread, Resolved says
	// the thread is closed, and Commit is the commit's SHA.
	Path     string `json:"path,omitempty"`
	Line     int    `json:"line,omitempty"`
	Resolved bool   `json:"resolved,omitempty"`
	Commit   string `json:"commit,omitempty"`
}

// File is one file a pull request changes.
type File struct {
	Path      string `json:"path"`
	Change    string `json:"change"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

// Reason is why something was hidden.
type Reason string

// The reasons.
const (
	// ByOthers is a text that someone who may not write to the
	// repository wrote, edited or renamed.
	ByOthers Reason = "written by someone who may not write to the repository"
	// Untold is a text of which GitHub does not tell everyone who wrote it.
	Untold Reason = "GitHub does not tell everyone who wrote it"
	// Unasked is a text by someone whose right to write GitHub does not
	// tell the owner's sign-in.
	Unasked Reason = "GitHub does not tell the owner's sign-in who may write"
	// Limited is a text whose writer could not be asked about for the
	// rate limit.
	Limited Reason = "GitHub's rate limit is reached, so who may write was not read"
	// Cut is what lies past what one read gives of a list inside another.
	Cut Reason = "past what one read gives"
	// TooMany is a text whose writer one answer did not get to asking
	// about.
	TooMany Reason = "more people wrote than one read asks about"
	// OfFork is what comes of a branch in another repository.
	OfFork Reason = "the branch is in a fork"
	// OfQueue is a branch a merge queue made.
	OfQueue Reason = "the branch is the merge queue's, and holds changes not landed"
)

// Hidden counts what was hidden for one reason, with no word or name
// of it.
type Hidden struct {
	Count  int    `json:"count"`
	Reason Reason `json:"reason"`
}

// Answer is what a read is answered.
type Answer struct {
	Items []Item `json:"items,omitempty"`
	Item  *Item  `json:"item,omitempty"`
	Posts []Post `json:"posts,omitempty"`
	Files []File `json:"files,omitempty"`
	// Totals stands for the files of a fork's pull request.
	Totals *Totals `json:"totals,omitempty"`
	Diff   string  `json:"diff,omitempty"`
	// Next is the After that reads on, empty at the end.
	Next   string   `json:"next,omitempty"`
	Hidden []Hidden `json:"hidden,omitempty"`
}
