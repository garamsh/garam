package guest

// A repository goes from one home to another's as a bundle, which holds
// commits and refs and neither configuration nor hook (ADR 0158). Each
// step is a folder command in a sandbox that shows one home alone.

// BundleRequest asks for one branch of a repository of a home, as a
// bundle.
type BundleRequest struct {
	Home   string `json:"home"`
	Folder string `json:"folder"` // the repository, below Home
	Branch string `json:"branch"`
	Out    string `json:"out"` // the file to make
	// MaxBytes is the most the bundle may be, and MinFree what is left
	// free on the disk of Out.
	MaxBytes int64 `json:"maxBytes"`
	MinFree  int64 `json:"minFree"`
}

// BundleAnswer is the bundle made, or why none was.
type BundleAnswer struct {
	Refused Refusal `json:"refused,omitempty"`
	Base    string  `json:"base"`   // the branch's commit
	Origin  string  `json:"origin"` // the repository's, as it names it
	// Bytes is what a clone of it takes: the bundle and the branch's
	// files.
	Bytes int64 `json:"bytes"`
}

// CloneRequest asks for a clone of a bundle in a home, or, with Drop, that
// what a clone cut short left is removed.
type CloneRequest struct {
	Home   string `json:"home"`
	Bundle string `json:"bundle"`
	Name   string `json:"name"` // the clone's folder, below Home
	// Temp is the folder below Home the clone is made in before it takes
	// Name.
	Temp   string `json:"temp"`
	Branch string `json:"branch"` // the branch the bundle holds
	Work   string `json:"work"`   // the branch made of it
	Origin string `json:"origin,omitempty"`
	Bytes  int64  `json:"bytes"`
	// MaxBytes is the most the bundle may be to be opened.
	MaxBytes int64 `json:"maxBytes"`
	MinFree  int64 `json:"minFree"`
	Drop     bool  `json:"drop,omitempty"`
}

// CloneAnswer is empty where the clone was made.
type CloneAnswer struct {
	Refused Refusal `json:"refused,omitempty"`
}

// FetchRequest asks for the branch of a bundle to be the branch As of a
// repository of a home, made or moved forward.
type FetchRequest struct {
	Home   string `json:"home"`
	Folder string `json:"folder"`
	Bundle string `json:"bundle"`
	Branch string `json:"branch"` // the branch the bundle holds
	Commit string `json:"commit"` // and its commit
	As     string `json:"as"`
	// Check is a folder to check the bundle's objects in, made and removed
	// by the step.
	Check    string `json:"check"`
	MaxBytes int64  `json:"maxBytes"`
	MinFree  int64  `json:"minFree"`
}

// FetchAnswer is empty where the branch is there.
type FetchAnswer struct {
	Refused Refusal `json:"refused,omitempty"`
}

// PackRequest asks for files of a folder of a home, as one file.
type PackRequest struct {
	Home     string   `json:"home"`
	Folder   string   `json:"folder"`
	Files    []string `json:"files"` // below Folder
	Out      string   `json:"out"`
	MaxBytes int64    `json:"maxBytes"`
	MinFree  int64    `json:"minFree"`
}

// PackAnswer is empty where the file was made.
type PackAnswer struct {
	Refused Refusal `json:"refused,omitempty"`
}

// PlaceRequest asks for the files of a pack below Into of a home, none of
// them in the place of one that is there, or, with Drop, that what a
// placing cut short left is removed.
type PlaceRequest struct {
	Home string `json:"home"`
	Pack string `json:"pack"`
	Into string `json:"into"` // below Home
	// Temp is the folder below Home the files are written in before each
	// takes its name.
	Temp     string `json:"temp"`
	MaxBytes int64  `json:"maxBytes"`
	MinFree  int64  `json:"minFree"`
	Drop     bool   `json:"drop,omitempty"`
}

// PlaceAnswer is empty where every file is there.
type PlaceAnswer struct {
	Refused Refusal `json:"refused,omitempty"`
}

// Refusal is why a step did nothing.
type Refusal string

// The refusals of the steps.
const (
	RefusedNoRepository Refusal = "no-repository"
	RefusedNoBranch     Refusal = "no-branch"
	RefusedExists       Refusal = "exists"
	RefusedTooLarge     Refusal = "too-large"
	RefusedNoRoom       Refusal = "no-room"
	RefusedIncomplete   Refusal = "incomplete"
	RefusedCheckedOut   Refusal = "checked-out"
	RefusedRewritten    Refusal = "rewritten"
	RefusedNoFile       Refusal = "no-file"
	RefusedBadName      Refusal = "bad-name"
	RefusedBadObject    Refusal = "bad-object"
)
