package v1alpha1

// CloneRequest asks for a repository of the Bot a worker works for as a clone in the worker's work
// folder (WFIL-2). Since 0.69.0.
type CloneRequest struct {
	// Folder is the repository, below the home of the Bot worked for.
	Folder string `json:"folder"`
	// Branch is the one branch the clone holds.
	Branch string `json:"branch"`
	// Name is the clone's folder, below the worker's home.
	Name string `json:"name"`
}

// CloneAnswer is the commit a clone begins at (WFIL-2).
type CloneAnswer struct {
	Base string `json:"base"`
}

// TakeRequest asks for a branch or files of a clone to be brought to the Bot worked for (WFIL-3).
// Exactly one of Branch and Files is set.
type TakeRequest struct {
	Clone  string   `json:"clone"`
	Branch string   `json:"branch,omitempty"`
	Files  []string `json:"files,omitempty"`
	// As names what arrives: the branch worker/As, or the folder from-workers/As.
	As string `json:"as"`
}

// TakeAnswer is what was brought (WFIL-3): the commit the clone was made at, and the branch's, empty
// for files.
type TakeAnswer struct {
	Base   string `json:"base"`
	Commit string `json:"commit,omitempty"`
}

// Unsaved is what in a worker's home is nowhere else (WFIL-4). Proved is set only where every
// repository was checked and holds nothing that is nowhere else.
type Unsaved struct {
	Proved       bool                `json:"proved"`
	Repositories []UnsavedRepository `json:"repositories,omitempty"`
	// Files are those outside every repository, and More says that there are more than are named.
	Files      []string `json:"files,omitempty"`
	More       bool     `json:"more,omitempty"`
	Unreadable bool     `json:"unreadable,omitempty"`
	Bytes      int64    `json:"bytes"`
	// Checked names this answer to CheckedRemoval. It is opaque.
	Checked string `json:"checked,omitempty"`
}

// UnsavedRepository is one repository of a worker's home, and why it is not proved: no reason where
// it is.
type UnsavedRepository struct {
	Path       string   `json:"path"`
	Reasons    []string `json:"reasons,omitempty"`
	Unreadable bool     `json:"unreadable,omitempty"`
}

// CheckedRemoval removes a worker's home where nothing ran since the check it names (WFIL-5).
type CheckedRemoval struct {
	Checked string `json:"checked"`
}

// The error codes of the workers' files (WFIL-6). Since 0.69.0.
const (
	ErrNoRepository     = "no_repository"
	ErrNoBranch         = "no_branch"
	ErrNoClone          = "no_clone"
	ErrNoFile           = "no_file"
	ErrCloneExists      = "clone_exists"
	ErrCloneTooLarge    = "clone_too_large"
	ErrNoRoom           = "no_room"
	ErrBadHistory       = "bad_history"
	ErrBranchCheckedOut = "branch_checked_out"
	ErrBranchRewritten  = "branch_rewritten"
	ErrFolderChanged    = "folder_changed"
)
