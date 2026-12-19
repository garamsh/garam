package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// accountApps answers the mail connection's token and refuses any other
// with 403.
type accountApps struct{}

func (accountApps) ConnectionToken(_ context.Context, _ registeredbot.Acting, connection string) (account.ConnectionToken, error) {
	if connection != "mail" {
		return account.ConnectionToken{}, &account.TokenRefusal{Status: 403}
	}
	return account.ConnectionToken{AccessToken: "t", ExpiresAt: time.Unix(0, 0), Hosts: []string{"a.example"},
		HeaderName: "Authorization", HeaderScheme: "Bearer"}, nil
}

func (accountApps) AppConnections(context.Context, string) ([]account.AppConnection, error) {
	return []account.AppConnection{{Name: "mail", Bots: []string{"grn:acme/iam/bot/ann"}, Hosts: []string{"a.example"}}}, nil
}

func TestBrokerPlatform_CarriesTheTokenAndARefusalsStatusAcrossThePaths(t *testing.T) {
	p := brokerPlatform{account: accountApps{}}

	token, err := p.ConnectionToken(t.Context(), registeredbot.Acting{}, "mail")
	require.NoError(t, err)
	assert.Equal(t, tokenbroker.Token{AccessToken: "t", ExpiresAt: time.Unix(0, 0), Hosts: []string{"a.example"},
		Header: tokenbroker.Header{Name: "Authorization", Scheme: "Bearer"}}, token)
	_, err = p.ConnectionToken(t.Context(), registeredbot.Acting{}, "drive")
	refused, ok := errors.AsType[*tokenbroker.Refusal](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, 403, refused.Status, "the broker answers garam's refusal by its status")
	conns, err := p.Connections(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, []tokenbroker.Connection{{Name: "mail", Bots: []string{"grn:acme/iam/bot/ann"}, Hosts: []string{"a.example"}}}, conns)
}
