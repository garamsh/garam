package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// requests are the open grant requests, by what each asks for.
type requests struct {
	message.Service
	open    []message.Request
	granted []string
}

func (r *requests) Requests(context.Context) ([]message.Request, error) { return r.open, nil }

func (r *requests) Grant(_ context.Context, id string) error {
	r.granted = append(r.granted, id)
	return nil
}

// granting is secrets that note which secret a grant was run for.
type granting struct {
	secret.Service
	ids []string
}

func (g *granting) Granting(ctx context.Context, id string, grant func(context.Context) error) error {
	g.ids = append(g.ids, id)
	return grant(ctx)
}

func TestApproveGrantRequest_GrantsASecretThroughTheSecrets(t *testing.T) {
	asked := &requests{open: []message.Request{
		{ID: "one", Action: permission.ActionToolCall, Resource: "github"},
		{ID: "two", Action: permission.ActionSecretUse, Resource: "claude"},
	}}
	secrets := &granting{}
	s := app.WithSecretGrants(app.NewMessageService(asked), secrets)

	require.NoError(t, s.ApproveGrantRequest(t.Context(), "one"))
	assert.Empty(t, secrets.ids)
	require.NoError(t, s.ApproveGrantRequest(t.Context(), "two"))
	assert.Equal(t, []string{"claude"}, secrets.ids)
	assert.Equal(t, []string{"one", "two"}, asked.granted)
}
