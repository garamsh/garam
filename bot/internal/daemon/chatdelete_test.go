package daemon_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// stopping is the folders of a place that records whose workers it is asked to stop, and answers with err.
type stopping struct {
	daemon.Folders
	err     error
	stopped []string
}

func (s *stopping) StopWorkingFor(_ context.Context, name string) error {
	s.stopped = append(s.stopped, name)
	return s.err
}

// A Bot that others work for is deleted once they are seen stopped, and not before (OBJ-13).
func TestDeleteBot_StopsWhatWorksForItFirst_OBJ13(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "ada", "", "Helper")
	_, _, err := svc.PutObject(v1alpha1.KindBot, "fix", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"fix","annotations":{"bot.garam.sh/sandbox-required":"true"}},"spec":{"persona":{"role":"Helper"},`+
		`"agent":{"harness":"claude-code"},"workspaces":[{"name":"main","template":{"lifetime":"Bot"}}],`+
		`"worksFor":{"bot":"ada","as":"Worker"}}}`), daemon.Precondition{})
	require.NoError(t, err)
	folders := &stopping{err: errors.New("it runs on")}
	h := daemon.NewHandler(svc, ownUID, nil, f.opts.Logger, daemon.WithFolders(folders))
	path := v1alpha1.Prefix + "/objects/Bot/ada"

	a := serve(t, h, http.MethodDelete, path, nil)
	require.NotEqual(t, http.StatusNoContent, a.status, a.raw)
	require.NotEqual(t, http.StatusOK, a.status, a.raw)
	_, err = svc.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err, "kept")

	folders.err = nil
	a = serve(t, h, http.MethodDelete, path+"?owner=someone", nil)
	assert.Equal(t, []string{"ada"}, folders.stopped, "a delete that is refused stops nothing: %s", a.raw)

	a = serve(t, h, http.MethodDelete, path, nil)
	require.Less(t, a.status, 300, a.raw)
	assert.Equal(t, []string{"ada", "ada"}, folders.stopped)
	_, err = svc.Object(v1alpha1.KindBot, "ada")
	assert.ErrorIs(t, err, daemon.ErrNotFound)
}
