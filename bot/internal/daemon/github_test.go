package daemon_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// refusingGitHub refuses each request with the error its branch names.
type refusingGitHub map[string]error

func (g refusingGitHub) Fetch(_ context.Context, _ string, r v1alpha1.GitHubFetchRequest) (v1alpha1.GitHubFetched, error) {
	return v1alpha1.GitHubFetched{}, g[r.Folder]
}

func (g refusingGitHub) Push(_ context.Context, _ string, r v1alpha1.GitHubPushRequest) (v1alpha1.GitHubPushed, error) {
	return v1alpha1.GitHubPushed{}, g[r.Folder]
}

func TestGitHubRoutes_AreThePlaceOwnersAloneAndAnswerTheirCodes_GIT1_GIT6(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{hostworkspace.ErrNoSandbox, http.StatusConflict, v1alpha1.ErrGitHubNoSandbox},
		{hostworkspace.ErrGitHubRefused, http.StatusForbidden, v1alpha1.ErrGitHubRefused},
		{hostworkspace.ErrGitHubNotFound, http.StatusNotFound, v1alpha1.ErrGitHubNotFound},
		{hostworkspace.ErrGitHubUnreachable, http.StatusBadGateway, v1alpha1.ErrGitHubUnreachable},
		{hostworkspace.ErrGitHubDefaultBranch, http.StatusConflict, v1alpha1.ErrGitHubDefaultBranch},
		{hostworkspace.ErrGitHubPushRejected, http.StatusConflict, v1alpha1.ErrGitHubPushRejected},
		{hostworkspace.ErrGitHubBranchClash, http.StatusConflict, v1alpha1.ErrGitHubBranchClash},
	}
	answers := refusingGitHub{}
	for _, c := range cases {
		answers[c.code] = c.err
	}
	others := daemon.NewHandler(svc, ownUID, nil, f.opts.Logger, daemon.WithGitHub(answers))
	owner := daemon.NewHandler(svc, ownUID, ownUID(), f.opts.Logger, daemon.WithGitHub(answers))
	for _, route := range []string{"fetch", "push"} {
		path := v1alpha1.Prefix + "/objects/Bot/fix/github/" + route
		for _, c := range cases {
			body := []byte(`{"folder":"` + c.code + `","repository":"o/r","token":"t"}`)

			refused := serve(t, others, http.MethodPost, path, body)
			assert.Equal(t, http.StatusForbidden, refused.status, route)
			assert.Equal(t, v1alpha1.ErrGitHubForbidden, refused.body.Error, route)
			answered := serve(t, owner, http.MethodPost, path, body)
			assert.Equal(t, c.status, answered.status, route+" "+answered.raw)
			assert.Equal(t, c.code, answered.body.Error, route)
		}
	}
}
