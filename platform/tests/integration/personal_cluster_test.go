package integration_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/platform/internal/app"
	apppg "github.com/garamsh/garam/platform/internal/app/postgres"
)

// TestPersonalCluster_APersonInstallsTheConnectorAndHoldsManyInstances
// holds ADR-0254 decisions 1 and 3: a person's installation of
// garam-bot-connector and its instances are written under the person's
// segment, with the person as the one owner, an instance more than the
// default cluster's one, and a registration the credential store
// resolves as it does an organization's.
func TestPersonalCluster_APersonInstallsTheConnectorAndHoldsManyInstances(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	user := seedPerson(t, p)
	s := apppg.New(p)

	connector, err := s.GetApp(ctx, grn.New(grn.RootOwner, app.AppType, "garam-bot-connector"))
	require.NoError(t, err)
	installation, err := app.NewPersonalInstallation(user, connector)
	require.NoError(t, err)
	created, err := s.CreateInstallation(ctx, installation)
	require.NoError(t, err)
	assert.Equal(t, user, created.User)
	assert.Equal(t, grn.GRN{}, created.Organization)
	assert.Equal(t, "grn:user-pat/iam/installation/garam-bot-connector", created.GRN.String())

	_, err = s.CreateInstallation(ctx, installation)
	assert.ErrorIs(t, err, app.ErrInstallationExists, "one installation of an app per person")

	var first, second *app.Instance
	for _, into := range []**app.Instance{&first, &second} {
		i, err := app.NewInstance(created, user, app.DetailsPatch{})
		require.NoError(t, err)
		*into, err = s.CreateInstance(ctx, i)
		require.NoError(t, err)
		assert.Equal(t, user, (*into).User)
		assert.Equal(t, user, (*into).Owner())
	}
	assert.NotEqual(t, first.GRN, second.GRN)
	assert.True(t, app.IsInstanceGRN(first.GRN))
	assert.Equal(t, 2, countRows(t, p, `SELECT count(*) FROM instances WHERE installation_grn = $1`, created.GRN.String()))

	listed, err := s.ListUserInstallations(ctx, user)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, created.GRN, listed[0].GRN)

	// The default cluster keeps its one instance, beside the registered one.
	_, err = s.EnsurePersonalDefaultInstance(ctx, user)
	require.NoError(t, err)
	listed, err = s.ListUserInstallations(ctx, user)
	require.NoError(t, err)
	assert.Len(t, listed, 2)
	_, err = p.Exec(ctx, `INSERT INTO instances
		SELECT (jsonb_populate_record(NULL::instances, to_jsonb(i) || jsonb_build_object('grn', 'grn:user-pat/iam/instance/dup'))).*
		FROM instances i WHERE i.installation_grn = 'grn:user-pat/iam/installation/garam-default-cluster'`)
	require.Error(t, err, "a second instance of the default cluster's installation is still refused")

	removed, err := s.DeleteInstallation(ctx, created.GRN)
	require.NoError(t, err)
	assert.ElementsMatch(t, []grn.GRN{first.GRN, second.GRN}, removed)
}
