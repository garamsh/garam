package guest

// A repository passes between GitHub and a home as a bundle (garam ADR-0506 decision 1). The step that
// holds the sign-in shows no home, and the step that shows a home holds no sign-in and no network.

// GitHubDownloadRequest asks for branches of a repository of GitHub's, as a bundle.
type GitHubDownloadRequest struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	// Branches are those to take. The default branch is taken beside them.
	Branches []string `json:"branches"`
	Out      string   `json:"out"`  // the bundle to make
	Work     string   `json:"work"` // a folder to make and fetch in
	// MaxBytes is the most the download and the bundle each may be, and MinFree what is left free on
	// the disk.
	MaxBytes int64 `json:"maxBytes"`
	MinFree  int64 `json:"minFree"`
}

// GitHubDownloadAnswer is the bundle made, or why none was.
type GitHubDownloadAnswer struct {
	Refused       Refusal        `json:"refused,omitempty"`
	DefaultBranch string         `json:"defaultBranch"`
	Branches      []GitHubBranch `json:"branches"`
	// Bytes is what a clone of it takes: the bundle and the default branch's files.
	Bytes int64 `json:"bytes"`
}

// GitHubBranch is one branch and its commit.
type GitHubBranch struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

// GitHubApplyRequest asks for the branches of a bundle to be the remote's branches of a repository of a
// home, which is cloned where there is none, or, with Drop, that what a clone cut short left is removed.
type GitHubApplyRequest struct {
	Home   string `json:"home"`
	Folder string `json:"folder"` // below Home
	Bundle string `json:"bundle"`
	Origin string `json:"origin"` // the clone's
	// Temp is the folder below Home a clone is made in before it takes Folder.
	Temp          string `json:"temp"`
	DefaultBranch string `json:"defaultBranch"`
	Bytes         int64  `json:"bytes"`
	MaxBytes      int64  `json:"maxBytes"`
	MinFree       int64  `json:"minFree"`
	Drop          bool   `json:"drop,omitempty"`
}

// GitHubApplyAnswer is empty where the branches are there.
type GitHubApplyAnswer struct {
	Refused Refusal `json:"refused,omitempty"`
}

// GitHubUploadRequest asks for the branch of a bundle to be pushed to GitHub.
type GitHubUploadRequest struct {
	URL    string `json:"url"`
	Token  string `json:"token"`
	Bundle string `json:"bundle"`
	Branch string `json:"branch"`
	// Commit is the one the branch is pushed at, and at no other.
	Commit string `json:"commit"`
	// Replaces is the commit of GitHub's branch that this one takes the place of, empty for a push
	// that only makes the branch or moves it forward.
	Replaces string `json:"replaces,omitempty"`
	Work     string `json:"work"`
	MaxBytes int64  `json:"maxBytes"`
	MinFree  int64  `json:"minFree"`
}

// GitHubUploadAnswer is empty where the branch was pushed.
type GitHubUploadAnswer struct {
	Refused Refusal `json:"refused,omitempty"`
}

// The refusals of the steps that reach GitHub.
const (
	RefusedGitHubRefused       Refusal = "github-refused"
	RefusedGitHubNotFound      Refusal = "github-not-found"
	RefusedGitHubUnreachable   Refusal = "github-unreachable"
	RefusedGitHubDefaultBranch Refusal = "github-default-branch"
	RefusedGitHubPushRejected  Refusal = "github-push-rejected"
	RefusedGitHubBranchClash   Refusal = "github-branch-clash"
)
