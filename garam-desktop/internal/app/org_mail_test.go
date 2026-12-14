package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
)

type orgMails struct {
	mail []account.OrgMail
	err  error
}

func (o orgMails) MyOrgMail(context.Context) ([]account.OrgMail, error) { return o.mail, o.err }

func TestOrgMailService_ListsTheMailAndNeverNil(t *testing.T) {
	empty, err := app.NewOrgMailService(orgMails{}).List(t.Context())
	require.NoError(t, err)
	assert.NotNil(t, empty)
	assert.Empty(t, empty)

	one, err := app.NewOrgMailService(orgMails{mail: []account.OrgMail{{ID: "m1", Subject: "Hello"}}}).List(t.Context())
	require.NoError(t, err)
	require.Len(t, one, 1)
	assert.Equal(t, "Hello", one[0].Subject)

	_, err = app.NewOrgMailService(orgMails{err: errors.New("offline")}).List(t.Context())
	assert.Error(t, err)
}
