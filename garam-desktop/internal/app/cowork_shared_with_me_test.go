package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

type sharedFailing struct {
	app.SharedWithAccount
	err error
}

func (s sharedFailing) SharedWithMe(context.Context) ([]document.SharedPage, error) {
	return nil, s.err
}

func TestSharedWithList_IsEmptySignedOutAndFailsOtherwise(t *testing.T) {
	signedOut := errorx.New(errorx.KindUnauthenticated, "sign in")
	unreachable := errorx.New(errorx.KindUnavailable, "out of reach")

	got, err := app.NewSharedWithService(sharedFailing{err: signedOut}).List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, got)

	_, err = app.NewSharedWithService(sharedFailing{err: unreachable}).List(t.Context())
	assert.ErrorIs(t, err, unreachable)
}
