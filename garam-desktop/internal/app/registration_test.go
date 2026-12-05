package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

func TestOrgsAnswer_NamesWhyThereIsNoOrganization(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want OrgsState
	}{
		{"allowed in one", nil, OrgsAllowed},
		{"member of none", account.ErrNoOrg, OrgsNone},
		{"allowed in none", fmt.Errorf("read: %w", account.ErrNotAllowed), OrgsNotAllowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answer, err := orgsAnswer(nil, tc.err)
			require.NoError(t, err)
			assert.Equal(t, tc.want, answer.State)
		})
	}
}

func TestOrgsAnswer_PassesAnyOtherFailureOn(t *testing.T) {
	failure := errors.New("the API answered 500")
	_, err := orgsAnswer(nil, failure)
	assert.ErrorIs(t, err, failure)
}
