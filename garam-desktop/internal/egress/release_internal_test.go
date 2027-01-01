package egress

import (
	"testing"

	"github.com/garamsh/sluice/egressapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A gateway of another release is given no word of where a secret is
// put in, and no secret of a header at all: one of a release that does
// not know the header would put it in wherever the request held its
// stand-in.
func TestForOtherRelease_GivesNoSecretOfAHeader(t *testing.T) {
	anywhere := egressapi.Secret{Anywhere: true}
	table := egressapi.Table{Secrets: []egressapi.Secret{anywhere}}

	older, takes := forOtherRelease(table)
	require.True(t, takes)
	assert.False(t, older.Secrets[0].Anywhere)
	assert.True(t, table.Secrets[0].Anywhere, "the app's own is as it was")

	table.Secrets = append(table.Secrets, egressapi.Secret{Header: &egressapi.Header{Name: "Authorization", Scheme: "Bearer"}})
	_, takes = forOtherRelease(table)
	assert.False(t, takes)
}
