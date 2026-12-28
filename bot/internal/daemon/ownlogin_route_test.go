package daemon_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

func TestOwnLoginRoute_RefusesASessionThatNamesMoreThanTheBot_LOGIN15(t *testing.T) {
	f, c, svc := loginFixture(t)
	h := daemon.NewHandler(svc, ownUID, ownUID(), f.opts.Logger)
	const path = v1alpha1.Prefix + "/logins/claude-code/session"
	for body, status := range map[string]int{
		`{"ofBot":"ada"}`:                             http.StatusBadRequest,
		`{"ofBot":"ada","account":"new"}`:             http.StatusBadRequest,
		`{"ofBot":"ada","account":"own","bot":"ada"}`: http.StatusBadRequest,
		`{"ofBot":"nobody","account":"own"}`:          http.StatusNotFound,
	} {
		a := serve(t, h, http.MethodPost, path, []byte(body))
		assert.Equal(t, status, a.status, "%s: %s", body, a.raw)
	}
	assert.Nil(t, c.run, "no sign-in was started")
}
