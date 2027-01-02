package guest

// Whether anything in a worker's folder is nowhere else (ADR 0158). The
// answer is "saved" only where every check of it passed.

// UnsavedRequest asks it of the folder Home.
type UnsavedRequest struct {
	Home string `json:"home"`
	// Kept are commits that are elsewhere: those the clones were made at
	// and those brought back.
	Kept []string `json:"kept,omitempty"`
}

// UnsavedAnswer is what is nowhere else, or could not be checked.
type UnsavedAnswer struct {
	// Proved reports that all of the folder was looked at and all of every
	// repository in it is elsewhere. It says nothing of Files.
	Proved       bool                `json:"proved"`
	Repositories []UnsavedRepository `json:"repositories,omitempty"`
	// Files are files outside every repository, some of them where More.
	Files []string `json:"files,omitempty"`
	More  bool     `json:"more,omitempty"`
	// Unreadable reports a part of the folder that could not be read.
	Unreadable bool  `json:"unreadable,omitempty"`
	Bytes      int64 `json:"bytes"` // of the folder's files
}

// UnsavedRepository is one repository, linked worktree or submodule of
// the folder, and why it is not proved: no reason where it is.
type UnsavedRepository struct {
	Path       string   `json:"path"` // below Home
	Reasons    []string `json:"reasons,omitempty"`
	Unreadable bool     `json:"unreadable,omitempty"`
}

// The reasons a repository is not proved.
const (
	UnsavedChanges  = "uncommitted changes"
	UnsavedCommits  = "commits that are nowhere else"
	UnsavedStash    = "a stash"
	UnsavedBusy     = "a git operation that did not end"
	UnsavedShape    = "settings or a store that cannot be checked"
	UnsavedWorktree = "a worktree outside the folder, or gone"
)
