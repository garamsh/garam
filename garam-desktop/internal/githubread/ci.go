package githubread

import (
	"context"
	"time"
)

// CI reads the checks of a commit and the runs of GitHub Actions. A
// state is always given, and of a fork's commit a name only where the
// default branch knows it. What a run printed is given only where every condition of ADR-0506 decision 3 is read
// and holds.
type CI interface {
	Checks(ctx context.Context, bot string, q CheckQuery) (CIAnswer, error)
	Runs(ctx context.Context, bot string, q RunQuery) (CIAnswer, error)
}

// CheckQuery asks for the checks of a pull request's head, by Number,
// or of a commit, by SHA. With Check it asks for that check's notes.
type CheckQuery struct {
	Repository string
	Number     int
	SHA        string
	Check      int64
	After      string
}

// RunQuery asks for the runs of a Branch or a SHA, or of all. With Run
// it asks for that run and its jobs, and with Job too for that job's log.
type RunQuery struct {
	Repository string
	Run        int64
	Job        int64
	Branch     string
	SHA        string
	After      string
}

// Check is one check of a commit, or one status set on it.
type Check struct {
	// ID is empty for a status, which has no notes.
	ID int64 `json:"id,omitempty"`
	// Name is empty for a fork's commit where the default branch has no
	// check of that name.
	Name       string `json:"name,omitempty"`
	App        string `json:"app,omitempty"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	// suite is the number of the checks of one run.
	suite int64
}

// Note is an annotation of a check on a line of a file.
type Note struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// Run is one run of a workflow. Workflow is its file, empty for a run of
// a fork, and Branch is empty where who began the run may not word it.
type Run struct {
	ID         int64     `json:"id"`
	Workflow   string    `json:"workflow,omitempty"`
	Event      string    `json:"event"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion,omitempty"`
	Branch     string    `json:"branch,omitempty"`
	SHA        string    `json:"sha"`
	Attempt    int       `json:"attempt,omitempty"`
	Created    time.Time `json:"created"`
	Fork       bool      `json:"fromFork,omitempty"`
}

// Job is one job of a run. Its steps are named only where the run's
// log may be read.
type Job struct {
	ID int64 `json:"id"`
	// Name is empty as a Check's is.
	Name       string `json:"name,omitempty"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	Steps      []Step `json:"steps,omitempty"`
}

// Step is one step of a job.
type Step struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
}

// CIAnswer is what a read of checks or runs is answered.
type CIAnswer struct {
	Checks []Check `json:"checks,omitempty"`
	Notes  []Note  `json:"notes,omitempty"`
	Runs   []Run   `json:"runs,omitempty"`
	Run    *Run    `json:"run,omitempty"`
	Jobs   []Job   `json:"jobs,omitempty"`
	// Log is the end of a job's log, and Next the After that reads
	// what stands before it.
	Log    string   `json:"log,omitempty"`
	Next   string   `json:"next,omitempty"`
	Hidden []Hidden `json:"hidden,omitempty"`
}

// The reasons a run's log and notes are hidden for, beside those of a
// text.
const (
	// ByEvent is a run that an event began which anyone may cause.
	ByEvent Reason = "the run was begun by an event that anyone may cause"
	// Unallowed is a run of a workflow the owner did not allow.
	Unallowed Reason = "your owner has not allowed that workflow"
	// ByApp is a check of an app the owner does not trust.
	ByApp Reason = "your owner does not trust the app of that check"
)
