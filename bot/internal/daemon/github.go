package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// ErrGitHubForbidden is a peer that is admitted but is not the place owner (GIT-1).
var ErrGitHubForbidden = errors.New("the sign-in to GitHub is the place owner's")

// gitHubProvider is a workspace provider that reaches GitHub for a home in a sandbox of its own
// (hostworkspace.Provider is one).
type gitHubProvider interface {
	FetchGitHub(ctx context.Context, name workspace.Name, f hostworkspace.GitHubFetch) (hostworkspace.GitHubFetched, error)
	PushGitHub(ctx context.Context, name workspace.Name, p hostworkspace.GitHubPush) (string, error)
}

// GitHub fetches repositories of GitHub's into the Bots' homes and pushes their branches (GIT-1 to
// GIT-6).
type GitHub interface {
	Fetch(ctx context.Context, bot string, r v1alpha1.GitHubFetchRequest) (v1alpha1.GitHubFetched, error)
	Push(ctx context.Context, bot string, r v1alpha1.GitHubPushRequest) (v1alpha1.GitHubPushed, error)
}

// NewGitHub is GitHub for the Bots of svc, which providers hold.
func NewGitHub(svc Service, providers []WorkspaceProvider) GitHub {
	g := &gitHub{homes: workFiles{svc: svc, providers: map[string]WorkspaceProvider{}}}
	for _, p := range providers {
		g.homes.providers[p.Name] = p
	}
	return g
}

// WithGitHub has the handler serve the repositories on GitHub.
func WithGitHub(g GitHub) HandlerOption {
	return func(h *handler) { h.gitHub = g }
}

type gitHub struct{ homes workFiles }

// home is the home of bot and the provider that reaches GitHub for it.
func (g *gitHub) home(ctx context.Context, bot string) (gitHubProvider, workspace.Name, error) {
	info, err := g.homes.svc.DeclaredBot(bot)
	if err != nil {
		return nil, "", err
	}
	providerName, _, err := homeNameOf(g.homes.svc, bot, info, false)
	if err != nil {
		return nil, "", err
	}
	if p, ok := g.homes.providers[providerName]; ok {
		if _, ok := p.Provider.(gitHubProvider); !ok {
			return nil, "", hostworkspace.ErrNoSandbox
		}
	}
	h, err := g.homes.leadHome(ctx, bot)
	if err != nil {
		return nil, "", err
	}
	reaches, ok := h.provider.(gitHubProvider)
	if !ok {
		return nil, "", hostworkspace.ErrNoSandbox
	}
	return reaches, h.name, nil
}

// Fetch implements GitHub.
func (g *gitHub) Fetch(ctx context.Context, bot string, r v1alpha1.GitHubFetchRequest) (v1alpha1.GitHubFetched, error) {
	out := v1alpha1.GitHubFetched{Branches: []v1alpha1.GitHubBranch{}}
	p, name, err := g.home(ctx, bot)
	if err != nil {
		return out, err
	}
	got, err := p.FetchGitHub(ctx, name, hostworkspace.GitHubFetch{
		Folder: r.Folder, Repository: r.Repository, Branches: r.Branches, Token: r.Token,
	})
	out.DefaultBranch = got.DefaultBranch
	for _, b := range got.Branches {
		out.Branches = append(out.Branches, v1alpha1.GitHubBranch(b))
	}
	return out, asRefusal(err)
}

// Push implements GitHub.
func (g *gitHub) Push(ctx context.Context, bot string, r v1alpha1.GitHubPushRequest) (v1alpha1.GitHubPushed, error) {
	p, name, err := g.home(ctx, bot)
	if err != nil {
		return v1alpha1.GitHubPushed{}, err
	}
	commit, err := p.PushGitHub(ctx, name, hostworkspace.GitHubPush{
		Folder: r.Folder, Repository: r.Repository, Branch: r.Branch, Commit: r.Commit, Replaces: r.Replaces, Token: r.Token,
	})
	return v1alpha1.GitHubPushed{Commit: commit}, asRefusal(err)
}

// gitHubOwner serves a route of GitHub to the uids that name the place owner alone (GIT-1).
func (h *handler) gitHubOwner(owners []int, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			h.fail(w, r, ErrGitHubForbidden)
			return
		}
		next(w, r)
	}
}

// serveGitHub decodes a request of the repositories on GitHub and answers what serve did.
func serveGitHub[Q, A any](h *handler, serve func(GitHub, context.Context, string, Q) (A, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q Q
		if h.gitHub == nil {
			h.fail(w, r, fmt.Errorf("%w: the daemon holds no workspace", ErrNoHome))
			return
		}
		if err := decode(r, &q); err != nil {
			h.fail(w, r, err)
			return
		}
		a, err := serve(h.gitHub, r.Context(), r.PathValue("name"), q)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		answer(w, http.StatusOK, a)
	}
}
