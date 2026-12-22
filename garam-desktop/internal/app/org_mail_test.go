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
	page account.OrgMailPage
	err  error
	// asked is the page token of the last read.
	asked *string
}

func (o *orgMails) MyOrgMail(_ context.Context, _, pageToken string) (account.OrgMailPage, error) {
	if o.asked != nil {
		*o.asked = pageToken
	}
	return o.page, o.err
}

func TestOrgMailService_ListsTheMailAndNeverNil(t *testing.T) {
	empty, err := app.NewOrgMailService(&orgMails{}).List(t.Context())
	require.NoError(t, err)
	assert.NotNil(t, empty.Mail)
	assert.Empty(t, empty.Mail)

	one, err := app.NewOrgMailService(&orgMails{page: account.OrgMailPage{
		Mail: []account.OrgMail{{ID: "m1", Subject: "Hello"}}, NextPageToken: "t1",
	}}).List(t.Context())
	require.NoError(t, err)
	require.Len(t, one.Mail, 1)
	assert.Equal(t, "Hello", one.Mail[0].Subject)
	assert.Equal(t, "t1", one.NextPageToken, "the token of the older page is the platform's")

	_, err = app.NewOrgMailService(&orgMails{err: errors.New("offline")}).List(t.Context())
	assert.Error(t, err)
}

func TestOrgMailService_OlderAsksForThePageTheLastTokenNames(t *testing.T) {
	asked := "unset"
	cursor := &orgMails{asked: &asked, page: account.OrgMailPage{Mail: []account.OrgMail{{ID: "m0"}}}}

	older, err := app.NewOrgMailService(cursor).Older(t.Context(), "t1")
	require.NoError(t, err)
	require.Len(t, older.Mail, 1)
	assert.Equal(t, "t1", asked)

	_, err = app.NewOrgMailService(cursor).List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, asked, "the newest page names no token")
}
