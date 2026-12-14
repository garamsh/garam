package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
)

type orgMails struct {
	mail []account.OrgMail
	err  error
	// asked is the cursor of the last read.
	asked *struct {
		before time.Time
		id     string
	}
}

func (o *orgMails) MyOrgMail(_ context.Context, before time.Time, id string) ([]account.OrgMail, error) {
	if o.asked != nil {
		o.asked.before, o.asked.id = before, id
	}
	return o.mail, o.err
}

func TestOrgMailService_ListsTheMailAndNeverNil(t *testing.T) {
	empty, err := app.NewOrgMailService(&orgMails{}).List(t.Context())
	require.NoError(t, err)
	assert.NotNil(t, empty)
	assert.Empty(t, empty)

	one, err := app.NewOrgMailService(&orgMails{mail: []account.OrgMail{{ID: "m1", Subject: "Hello"}}}).List(t.Context())
	require.NoError(t, err)
	require.Len(t, one, 1)
	assert.Equal(t, "Hello", one[0].Subject)

	_, err = app.NewOrgMailService(&orgMails{err: errors.New("offline")}).List(t.Context())
	assert.Error(t, err)
}

func TestOrgMailService_OlderAsksForWhatIsOlderThanTheOldestHeld(t *testing.T) {
	cursor := &orgMails{asked: &struct {
		before time.Time
		id     string
	}{}, mail: []account.OrgMail{{ID: "m0"}}}
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

	older, err := app.NewOrgMailService(cursor).Older(t.Context(), at, "m1")
	require.NoError(t, err)
	require.Len(t, older, 1)
	assert.Equal(t, at, cursor.asked.before)
	assert.Equal(t, "m1", cursor.asked.id)

	_, err = app.NewOrgMailService(cursor).List(t.Context())
	require.NoError(t, err)
	assert.True(t, cursor.asked.before.IsZero())
}
