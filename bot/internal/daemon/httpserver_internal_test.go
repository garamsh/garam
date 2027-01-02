package daemon

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func TestHandler_Fail_TellsThePersonToWaitForTheBrowserOfBeforeTheUpdate(t *testing.T) {
	h := &handler{log: slog.New(slog.DiscardHandler)}
	w := httptest.NewRecorder()

	h.fail(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil),
		fmt.Errorf("hostworkspace: the browser: %w", hostworkspace.ErrBrowserUpdating))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), "wait about 10 minutes after the update")
}
