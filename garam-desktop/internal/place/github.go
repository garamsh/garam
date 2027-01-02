package place

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/lib/errorx"
)

// gitHubSince is the release that fetches and pushes a repository of
// GitHub's (GIT-1).
const gitHubSince = "0.71.0"

// What the daemon refuses of a fetch or a push (GIT-6). None is
// connectors.ErrSignInAgain, so a request is sent once.
var gitHubRefusals = map[string]string{
	v1alpha1.ErrGitHubForbidden:     "this computer's daemon does not take the request from this account",
	v1alpha1.ErrGitHubRefused:       "GitHub refuses that to the owner's sign-in",
	v1alpha1.ErrGitHubNotFound:      "GitHub does not show that repository to the owner's sign-in",
	v1alpha1.ErrGitHubNoSandbox:     "a bot with no sandbox does not fetch or push",
	v1alpha1.ErrGitHubDefaultBranch: "nothing is pushed to the default branch",
	v1alpha1.ErrGitHubBranchClash:   "a branch in the folder and one that comes cannot both be kept",
	v1alpha1.ErrGitHubPushRejected:  "the branch is not where the push expects it, or GitHub's rules keep it",
	v1alpha1.ErrNoRepository:        "the folder holds no repository",
	v1alpha1.ErrNoBranch:            "there is no such branch",
	v1alpha1.ErrNoFile:              "there is no such folder",
	v1alpha1.ErrBranchCheckedOut:    "a branch that would move is checked out in the folder",
	v1alpha1.ErrFolderChanged:       "the folder changed while the request was made",
	v1alpha1.ErrNoRoom:              "the disk has too little room",
	v1alpha1.ErrBadHistory:          "the history fails git's checks",
	v1alpha1.ErrCloneTooLarge:       "the repository or the branch is too large",
}

// FetchGitHub implements githubread.Transfers.
func (c *Client) FetchGitHub(
	ctx context.Context, bot string, f githubread.Fetch, token string,
) (githubread.Fetched, error) {
	var got v1alpha1.GitHubFetched
	err := c.gitHub(ctx, bot, "/github/fetch", v1alpha1.GitHubFetchRequest{
		Folder: f.Folder, Repository: f.Repository, Branches: f.Branches, Token: token,
	}, &got)
	// A refused fetch leaves the home as it was.
	if errors.Is(err, githubread.ErrUnsettled) {
		err = errorx.New(errorx.KindUnavailable, "the fetch did not end; try again")
	}
	fetched := githubread.Fetched{DefaultBranch: got.DefaultBranch}
	for _, b := range got.Branches {
		fetched.Branches = append(fetched.Branches, githubread.Branch{Name: b.Name, Commit: b.Commit})
	}
	return fetched, err
}

// PushGitHub implements githubread.Transfers.
func (c *Client) PushGitHub(
	ctx context.Context, bot string, p githubread.Push, token string,
) (githubread.Pushed, error) {
	var got v1alpha1.GitHubPushed
	err := c.gitHub(ctx, bot, "/github/push", v1alpha1.GitHubPushRequest{
		Folder: p.Folder, Repository: p.Repository, Branch: p.Branch,
		Commit: p.Commit, Replaces: p.Replaces, Token: token,
	}, &got)
	return githubread.Pushed{Branch: p.Branch, Commit: got.Commit}, err
}

// gitHub asks the daemon once. An error that wraps
// githubread.ErrUnsettled names no refusal, and the request may have been
// acted on.
func (c *Client) gitHub(ctx context.Context, bot, route string, body, into any) error {
	if err := c.requires(ctx, gitHubSince); err != nil {
		return err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return errorx.Wrap(err, "write the request")
	}
	path := objectPath(v1alpha1.KindBot, bot) + route
	a, err := sendBody(ctx, http.MethodPost, path, nil, nil, data)
	if err != nil {
		return fmt.Errorf("%w: %w", githubread.ErrUnsettled, err)
	}
	if a.status != http.StatusOK {
		var refused v1alpha1.Error
		_ = json.Unmarshal(a.body, &refused)
		if said, ok := gitHubRefusals[refused.Error]; ok {
			return errorx.New(errorx.KindFailedPrecondition, said)
		}
		// Any other refusal the daemon names is of a request it did not
		// take up.
		if refused.Error != "" && refused.Error != v1alpha1.ErrGitHubUnreachable &&
			a.status < http.StatusInternalServerError {
			return errorx.New(errorx.KindFailedPrecondition,
				"this computer's daemon did not take the request: "+refused.Error)
		}
		return fmt.Errorf("%w: %w", githubread.ErrUnsettled, a.failure(http.MethodPost, path))
	}
	if err := json.Unmarshal(a.body, into); err != nil {
		return fmt.Errorf("%w: %w", githubread.ErrUnsettled, err)
	}
	return nil
}
