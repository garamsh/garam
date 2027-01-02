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

type changedFiles struct{ daemon.WorkFiles }

func (changedFiles) Clone(context.Context, string, v1alpha1.CloneRequest) (v1alpha1.CloneAnswer, error) {
	return v1alpha1.CloneAnswer{}, hostworkspace.ErrNoBranch
}

func (changedFiles) Take(context.Context, string, v1alpha1.TakeRequest) (v1alpha1.TakeAnswer, error) {
	return v1alpha1.TakeAnswer{}, hostworkspace.ErrRewritten
}

func (changedFiles) Unsaved(context.Context, string) (v1alpha1.Unsaved, error) {
	return v1alpha1.Unsaved{}, nil
}

func (changedFiles) Remove(context.Context, string, v1alpha1.CheckedRemoval) error {
	return hostworkspace.ErrChanged
}

func TestWorkFilesRoutes_AreThePlaceOwnersAlone_WFIL1(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	routes := []struct {
		method, path, body, code string
		status                   int
	}{
		{http.MethodPost, "clones", `{"folder":"a","branch":"b","name":"c"}`, v1alpha1.ErrNoBranch, http.StatusNotFound},
		{http.MethodPost, "take", `{"clone":"c"}`, v1alpha1.ErrBranchRewritten, http.StatusConflict},
		{http.MethodGet, "unsaved", "", "", http.StatusOK},
		{http.MethodPost, "unsaved/remove", `{"checked":"seen"}`, v1alpha1.ErrFolderChanged, http.StatusConflict},
	}
	others := daemon.NewHandler(svc, ownUID, nil, f.opts.Logger, daemon.WithWorkFiles(changedFiles{}))
	owner := daemon.NewHandler(svc, ownUID, ownUID(), f.opts.Logger, daemon.WithWorkFiles(changedFiles{}))
	for _, r := range routes {
		path := v1alpha1.Prefix + "/objects/Bot/fix/" + r.path
		var body []byte
		if r.body != "" {
			body = []byte(r.body)
		}

		refused := serve(t, others, r.method, path, body)
		assert.Equal(t, http.StatusForbidden, refused.status, r.path)
		answered := serve(t, owner, r.method, path, body)
		assert.Equal(t, r.status, answered.status, r.path+" "+answered.raw)
		assert.Equal(t, r.code, answered.body.Error, r.path)
	}
}
