package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// connectorsFailing is the owner's connectors where every step that can
// fail fails with err, and the tools are read where err is nil.
type connectorsFailing struct {
	connectors.Service
	err error
}

func (c connectorsFailing) Add(_ context.Context, n connectors.NewConnector) (connectors.Connector, error) {
	if c.err != nil {
		return connectors.Connector{}, c.err
	}
	return connectors.Connector{ID: "files", Name: n.Name, ServerURL: n.ServerURL, Bots: []string{}}, nil
}

func (c connectorsFailing) Tools(context.Context, string) ([]connectors.Tool, error) {
	if c.err != nil {
		return nil, c.err
	}
	return []connectors.Tool{{Name: "search", Schema: json.RawMessage(`{"type":"object"}`)}}, nil
}

func (c connectorsFailing) Remove(context.Context, string) error { return c.err }

func (c connectorsFailing) StartSignIn(_ context.Context, provider string) (connectors.SignIn, error) {
	if c.err != nil {
		return connectors.SignIn{}, c.err
	}
	return connectors.SignIn{
		ID: "s1", Provider: provider, UserCode: "WDJB-MJHT", VerificationURI: "https://github.com/login/device",
	}, nil
}

// wrapped is err as the keyring package answers it, with what it was
// doing in front.
func wrapped(err error) error { return fmt.Errorf("keep the token of connector/files: %w", err) }

func TestConnectorAdd_AnswersAKeyringsFailureTheOwnerActsOn(t *testing.T) {
	for _, tc := range []struct {
		err   error
		state app.ConnectorState
	}{
		{connectors.ErrNoKeyring, app.ConnectorNoKeyring},
		{connectors.ErrKeyringLocked, app.ConnectorKeyringLocked},
		{connectors.ErrKeyring, app.ConnectorKeyringRefused},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			answer, err := app.NewConnectorService(connectorsFailing{err: wrapped(tc.err)}).
				Add(t.Context(), connectors.NewConnector{Name: "Files", ServerURL: "https://files.example/mcp"})

			require.NoError(t, err)
			assert.Equal(t, tc.state, answer.State)
			assert.Nil(t, answer.Connector)
			assert.Contains(t, answer.Detail, tc.err.Error())
		})
	}
}

// The control: a failure that is not the keyring's stays an error,
// which the page shows in the core's words.
func TestConnectorAdd_AnswersAnyOtherFailureAsAnError(t *testing.T) {
	service := app.NewConnectorService(connectorsFailing{err: connectors.ErrServerURL})

	_, err := service.Add(t.Context(), connectors.NewConnector{Name: "Files", ServerURL: "files"})

	require.ErrorIs(t, err, connectors.ErrServerURL)
}

func TestConnectorAdd_AnswersTheConnectorAdded(t *testing.T) {
	answer, err := app.NewConnectorService(connectorsFailing{}).
		Add(t.Context(), connectors.NewConnector{Name: "Files", ServerURL: "https://files.example/mcp"})

	require.NoError(t, err)
	assert.Equal(t, app.ConnectorDone, answer.State)
	require.NotNil(t, answer.Connector)
	assert.Equal(t, "files", answer.Connector.ID)
}

func TestConnectorTools_SaysWhetherTheServerAnswers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		state app.ConnectorState
	}{
		{"answers", nil, app.ConnectorDone},
		{"refused the token", connectors.ErrSignInAgain, app.ConnectorSignInAgain},
		{"no keyring", wrapped(connectors.ErrNoKeyring), app.ConnectorNoKeyring},
		{"locked keyring", wrapped(connectors.ErrKeyringLocked), app.ConnectorKeyringLocked},
		{"unreachable", connectors.ErrUnreachable, app.ConnectorNoAnswer},
		{"too slow", connectors.ErrTimeout, app.ConnectorNoAnswer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answer, err := app.NewConnectorService(connectorsFailing{err: tc.err}).Tools(t.Context(), "files")

			require.NoError(t, err)
			assert.Equal(t, tc.state, answer.State)
			if tc.err == nil {
				require.Len(t, answer.Tools, 1)
				assert.Equal(t, "search", answer.Tools[0].Name)
				return
			}
			assert.Empty(t, answer.Tools)
			assert.Contains(t, answer.Detail, tc.err.Error())
		})
	}
}

func TestConnectorTools_OfAConnectorTheHubDoesNotHoldIsAnError(t *testing.T) {
	_, err := app.NewConnectorService(connectorsFailing{err: connectors.ErrNotFound}).Tools(t.Context(), "gone")

	require.ErrorIs(t, err, connectors.ErrNotFound)
}

func TestConnectorRemove_AnswersAMissingKeyringTheOwnerActsOn(t *testing.T) {
	service := app.NewConnectorService(connectorsFailing{err: wrapped(connectors.ErrNoKeyring)})

	answer, err := service.Remove(t.Context(), "files")

	require.NoError(t, err)
	assert.Equal(t, app.ConnectorNoKeyring, answer.State)

	answer, err = app.NewConnectorService(connectorsFailing{}).Remove(t.Context(), "files")
	require.NoError(t, err)
	assert.Equal(t, app.ConnectorDone, answer.State)
}

func TestConnectorStartSignIn_AnswersTheCodeOrAMissingKeyring(t *testing.T) {
	answer, err := app.NewConnectorService(connectorsFailing{}).StartSignIn(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, app.ConnectorDone, answer.State)
	require.NotNil(t, answer.SignIn)
	assert.Equal(t, "WDJB-MJHT", answer.SignIn.UserCode)

	answer, err = app.NewConnectorService(connectorsFailing{err: connectors.ErrNoKeyring}).
		StartSignIn(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, app.ConnectorNoKeyring, answer.State)
	assert.Nil(t, answer.SignIn)

	_, err = app.NewConnectorService(connectorsFailing{err: connectors.ErrSignInFailed}).
		StartSignIn(t.Context(), "github")
	require.ErrorIs(t, err, connectors.ErrSignInFailed)
}

func TestConnectorStartSignIn_AServiceThatRefusesIsAState(t *testing.T) {
	answer, err := app.NewConnectorService(connectorsFailing{
		err: errors.Join(connectors.ErrSignInFailed, connectors.ErrSignInRejected),
	}).StartSignIn(t.Context(), "notion")

	require.NoError(t, err)
	assert.Equal(t, app.ConnectorRejected, answer.State)
}
