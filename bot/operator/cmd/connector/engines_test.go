package main

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

// harnessClaudeCode is the harness of the engine the tests list beside adam.
const harnessClaudeCode = "claude-code"

func TestEnginesOfListsTheImagesAndAdamOnlyOnABody(t *testing.T) {
	images := map[string]string{harnessClaudeCode: "a", enginechange.Body: "b", "codex": "c", "No Label": "d"}
	others := []connection.Engine{{Name: harnessClaudeCode, Skills: true}, {Name: "codex", Skills: true}}
	routes := []connection.EngineRoute{{Name: "anthropic", Models: []string{"model-a"}}}
	served, makes := routes, true
	var failure error
	adam := adamOf(
		func(context.Context) ([]connection.EngineRoute, bodyworkspace.Body, error) {
			return served, bodyworkspace.Body{}, nil
		},
		func(context.Context, bodyworkspace.Body) (bool, error) { return makes, failure },
	)

	off, err := enginesOf(images, nil)(t.Context())
	require.NoError(t, err)
	assert.Equal(t, others, off, "with bodies off the image of adam lists nothing")

	on, err := enginesOf(images, adam)(t.Context())
	require.NoError(t, err)
	assert.Equal(t, append(others[:2:2], connection.Engine{Name: enginechange.Body, Routes: routes}), on)

	makes = false
	refused, err := enginesOf(images, adam)(t.Context())
	require.NoError(t, err)
	assert.Equal(t, others, refused, "no body would be made")

	makes, served = true, nil
	unserved, err := enginesOf(images, adam)(t.Context())
	require.NoError(t, err)
	assert.Equal(t, others, unserved, "no route serves a body")

	served, failure = routes, errors.New("no answer")
	_, err = enginesOf(images, adam)(t.Context())
	assert.Error(t, err, "a connector that cannot tell names no engine at all")

	assert.Nil(t, enginesOf(nil, nil), "a connector that places nothing cannot tell")
}
