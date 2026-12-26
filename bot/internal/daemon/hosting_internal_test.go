package daemon

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// assigning is a place that assigns its host the Bot reviewer.
type assigning struct{ Service }

func (assigning) Assignment() (hosting.Assignment, <-chan struct{}) {
	return hosting.Assignment{Bots: []hosting.AssignedBot{{Bot: []byte(`{"metadata":{"name":"reviewer"}}`)}}}, nil
}

func TestAssignedBody_RepeatsNoMemberItDoesNotTake(t *testing.T) {
	session := HostingSession{Place: assigning{}}
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/", strings.NewReader(`{"steps":[],"hunter2":1}`))
	var body hosting.StepsReport

	took := assignedBody(w, r, session, "reviewer", hosting.MaxStepsBody, &body, func() error { return nil })

	assert.False(t, took)
	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.NotContains(t, w.Body.String(), "hunter2")
}
