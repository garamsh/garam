package daemonapi_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/handover/daemonapi"
)

func TestViewReportsAnObjectsGeneration(t *testing.T) {
	socket := serve(t, func(w http.ResponseWriter, r *http.Request) {
		answer := `{"versions":[{"version":"v1alpha1","specRelease":"0.1.0"}]}`
		if r.URL.Path == "/daemon/v1alpha1/state" {
			answer = `{"place":{"namespace":"pc"},"cursor":"1","objects":[` +
				`{"object":{"kind":"Bot",` +
				`"metadata":{"name":"b","generation":3}}}]}`
		}
		_, err := io.WriteString(w, answer)
		assert.NoError(t, err)
	})

	view, err := daemonapi.New(socket).View(t.Context())

	require.NoError(t, err)
	require.Len(t, view.Objects, 1)
	assert.Equal(t, int64(3), view.Objects[0].Generation)
}
