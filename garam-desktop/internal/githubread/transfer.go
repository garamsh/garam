package githubread

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/lib/errorx"
)

// Transfers is the daemon's fetch and push between a bot's home and
// GitHub (GIT-4, GIT-5). A push's error wraps ErrUnsettled where it may
// have been made.
type Transfers interface {
	// FetchGitHub and PushGitHub take the sign-in for the one request.
	FetchGitHub(ctx context.Context, bot string, f Fetch, token string) (Fetched, error)
	PushGitHub(ctx context.Context, bot string, p Push, token string) (Pushed, error)
}

// Fetch asks for branches of a repository in a folder of the bot's home.
type Fetch struct {
	Repository, Folder string
	Branches           []string
}

// Fetched is the branches a fetch wrote.
type Fetched struct {
	Branches      []Branch `json:"branches"`
	DefaultBranch string   `json:"defaultBranch"`
}

// Branch is one branch and the commit it is at.
type Branch struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

// Push asks for the branch of a folder to be pushed at Commit. With
// Replaces it is forced over that commit of GitHub's branch.
type Push struct {
	Repository, Folder string
	Branch, Commit     string
	Replaces           string
	// OwnOnly refuses a branch that is there and is not the bot's own.
	OwnOnly bool
}

// Pushed is where a pushed branch is now.
type Pushed struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
}

// fetchLimit is the most branches one fetch names, each of which is
// judged by itself.
const fetchLimit = 20

var (
	errBranches = errorx.New(errorx.KindInvalidArgument, "name 1 to 20 branches to fetch")
	errPush     = errorx.New(errorx.KindInvalidArgument,
		"a push names a folder, a branch and the commit as 40 hexadecimal digits, and replaces is such a commit too")
	errDefaultPush = errorx.New(errorx.KindPermissionDenied, "nothing is pushed to the default branch")
	errForce       = errorx.New(errorx.KindPermissionDenied,
		"a forced push goes only to a branch that you made by push_branch and that is still where you left it")
	errOthersBranch = errorx.New(errorx.KindPermissionDenied,
		"this turn pushes only to a new branch, or one you made by push_branch that nobody else moved")
	errProtected = errorx.New(errorx.KindPermissionDenied, "a protected branch is not pushed to by force")
	errNoDaemon  = errorx.New(errorx.KindUnavailable, "this computer cannot fetch or push")
)

// Fetch implements Writes. A branch that may not be read is not fetched.
func (s *service) Fetch(ctx context.Context, bot string, f Fetch) (Fetched, error) {
	if len(f.Branches) == 0 || len(f.Branches) > fetchLimit || f.Folder == "" {
		return Fetched{}, errBranches
	}
	if s.transfers == nil {
		return Fetched{}, errNoDaemon
	}
	j, found, err := s.writing(ctx, bot, f.Repository)
	if err != nil {
		return Fetched{}, err
	}
	for _, branch := range f.Branches {
		if _, err := checkBranch(branch); err != nil {
			return Fetched{}, err
		}
		if branch != found.Default {
			if err := j.mayRead(ctx, branch); err != nil {
				return Fetched{}, err
			}
		}
	}
	f.Repository = j.pick.Repository
	var got Fetched
	err = s.connectors.WithToken(ctx, j.connector, func(token connectors.Token) error {
		got, err = s.transfers.FetchGitHub(ctx, bot, f, string(token))
		return err
	})
	if err != nil {
		return Fetched{}, err
	}
	return got, nil
}

// checkBranch answers the parts of a branch's name in an address. A branch
// of a merge queue is neither read nor written.
func checkBranch(branch string) ([]string, error) {
	if strings.HasPrefix(branch, ofQueue) {
		return nil, errBranch
	}
	parts, ok := segments(branch)
	if !ok || strings.HasPrefix(branch, "refs/") || strings.ContainsAny(branch, ":~^?*[\\ ") {
		return nil, errRef
	}
	return parts, nil
}

// Push implements Writes.
func (s *service) Push(ctx context.Context, bot string, p Push) (Pushed, error) {
	if p.Folder == "" || !sha.MatchString(p.Commit) || p.Replaces != "" && !sha.MatchString(p.Replaces) {
		return Pushed{}, errPush
	}
	parts, err := checkBranch(p.Branch)
	if err != nil {
		return Pushed{}, err
	}
	if s.transfers == nil {
		return Pushed{}, errNoDaemon
	}
	j, found, err := s.writing(ctx, bot, p.Repository)
	if err != nil {
		return Pushed{}, err
	}
	if p.Branch == found.Default {
		return Pushed{}, errDefaultPush
	}
	// The commit the bot left the branch at, and the one it is at.
	own, err := s.repository.Own(ctx, bot, j.pick.ID, p.Branch)
	if err != nil {
		return Pushed{}, err
	}
	head, err := j.head(ctx, p.Branch, parts)
	if err != nil {
		return Pushed{}, err
	}
	mine := own != "" && own == head
	if p.OwnOnly && head != "" && !mine {
		return Pushed{}, errOthersBranch
	}
	if p.Replaces != "" {
		if !mine || p.Replaces != head {
			return Pushed{}, errForce
		}
		if err := j.unprotected(ctx, parts); err != nil {
			return Pushed{}, err
		}
	}
	p.Repository = j.pick.Repository
	var got Pushed
	err = s.connectors.WithToken(ctx, j.connector, func(token connectors.Token) error {
		got, err = s.transfers.PushGitHub(ctx, bot, p, string(token))
		return err
	})
	if err != nil {
		return Pushed{}, err
	}
	// A branch the bot made, or moved from where it had left it, is its
	// own. One another moved meanwhile is not.
	if head == "" || mine {
		if err := s.repository.SetOwn(ctx, bot, j.pick.ID, p.Branch, got.Commit); err != nil {
			return Pushed{}, after(err)
		}
	}
	return Pushed{Branch: p.Branch, Commit: got.Commit}, nil
}

// head is the commit of GitHub's branch, empty where there is none.
func (j *judge) head(ctx context.Context, branch string, parts []string) (string, error) {
	var ref object
	err := j.read(ctx, &ref, of(j.pick.Repository, append([]string{"git", "ref", "heads"}, parts...)...), nil)
	switch {
	case errors.Is(err, errUnshown):
		return "", nil
	case err != nil:
		return "", err
	case ref.Ref != "refs/heads/"+branch || ref.Object.SHA == "":
		return "", errLater
	}
	return ref.Object.SHA, nil
}

// unprotected answers nil where GitHub shows neither a protection of the
// branch nor a rule of it. The sign-in may pass them, so they are judged
// here.
func (j *judge) unprotected(ctx context.Context, parts []string) error {
	var branch struct {
		Protected *bool `json:"protected"`
	}
	if err := j.read(ctx, &branch, of(j.pick.Repository, append([]string{"branches"}, parts...)...), nil); err != nil {
		return err
	}
	if branch.Protected == nil || *branch.Protected {
		return errProtected
	}
	got, _, cut, err := j.ask(ctx, http.MethodGet,
		of(j.pick.Repository, append([]string{"rules", "branches"}, parts...)...), jsonAnswer, nil)
	if err != nil {
		return err
	}
	if cut || strings.TrimSpace(string(got)) != "[]" {
		return errProtected
	}
	return nil
}
