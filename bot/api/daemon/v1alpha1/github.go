package v1alpha1

// GitHubFetchRequest asks for branches of a repository of GitHub's to be fetched into a Bot's home
// (GIT-4). Since 0.71.0.
type GitHubFetchRequest struct {
	// Folder is the repository, below the Bot's home: one is made there where there is none.
	Folder string `json:"folder"`
	// Repository is `owner/name` of github.com's.
	Repository string `json:"repository"`
	// Branches are those to fetch, one at least.
	Branches []string `json:"branches"`
	// Token is the sign-in for this request alone (GIT-2).
	Token string `json:"token"`
}

// GitHubFetched is what a fetch wrote (GIT-4).
type GitHubFetched struct {
	Branches      []GitHubBranch `json:"branches"`
	DefaultBranch string         `json:"defaultBranch"`
}

// GitHubBranch is one branch and the commit it is at.
type GitHubBranch struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

// GitHubPushRequest asks for a branch of a repository in a Bot's home to be pushed (GIT-5).
type GitHubPushRequest struct {
	Folder     string `json:"folder"`
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
	// Commit is the one commit to push, empty for the one the branch is at when it is read.
	Commit string `json:"commit,omitempty"`
	// Replaces is the commit of the repository's branch that a forced push replaces, empty for a push
	// that only makes the branch or moves it forward.
	Replaces string `json:"replaces,omitempty"`
	// Token is the sign-in for this request alone (GIT-2).
	Token string `json:"token"`
}

// GitHubPushed is the commit a pushed branch is now at (GIT-5).
type GitHubPushed struct {
	Commit string `json:"commit"`
}

// The error codes of the repositories on GitHub (GIT-1, GIT-6). Since 0.71.0.
const (
	ErrGitHubForbidden     = "github_forbidden"
	ErrGitHubRefused       = "github_refused"
	ErrGitHubNotFound      = "github_not_found"
	ErrGitHubNoSandbox     = "github_no_sandbox"
	ErrGitHubDefaultBranch = "github_default_branch"
	ErrGitHubBranchClash   = "github_branch_clash"
	ErrGitHubPushRejected  = "github_push_rejected"
	ErrGitHubUnreachable   = "github_unreachable"
)
