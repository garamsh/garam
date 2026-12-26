package app_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
)

type lockedService struct{}

func (lockedService) Read() error { return page.ErrLocked }

func TestBound_AnErrorsCodeAndStatusReachThePage(t *testing.T) {
	application.New(application.Options{})
	bindings := application.NewBindings(nil, nil)
	require.NoError(t, bindings.Add(app.Bound(&lockedService{})))
	read := bindings.Get(&application.CallOptions{
		MethodName: "github.com/garamsh/garam/garam-desktop/internal/app_test.lockedService.Read",
	})
	require.NotNil(t, read)

	_, err := read.Call(context.Background(), []json.RawMessage{})

	sent, marshalErr := json.Marshal(err)
	require.NoError(t, marshalErr)
	assert.Contains(t, string(sent), `"cause":{"code":"cowork.locked","status":0}`)
}

// A service bound without Bound loses its errors' codes, so the app
// binds none that way.
func TestBound_TheAppBindsEveryServiceWithIt(t *testing.T) {
	main, err := os.ReadFile("../../cmd/garam-desktop/main.go")
	require.NoError(t, err)

	assert.True(t, strings.Contains(string(main), "app.Bound("))
	assert.NotContains(t, string(main), "application.NewService")
}
