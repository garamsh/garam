package app_test

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// orgKeyReads answers two organizations, the second of which refuses
// its keys.
type orgKeyReads struct {
	signedIn bool
}

func (r orgKeyReads) SignedIn(context.Context) bool { return r.signedIn }

func (orgKeyReads) Orgs(context.Context) ([]account.Org, error) {
	return []account.Org{{ID: "acme", Name: "Acme"}, {ID: "kiwi", Name: "Kiwi"}}, nil
}

func (orgKeyReads) OrgKeys(_ context.Context, org string) ([]account.OrgKey, error) {
	if org == "kiwi" {
		return nil, errors.New("the API answered 503")
	}
	return []account.OrgKey{{Name: "claude", Provider: "anthropic", Cluster: "aurora", AllowedModels: []string{"claude-opus-5-5"}}}, nil
}

func TestOrgKeyService_ListsEachOrganizationsKeysByName(t *testing.T) {
	listed, err := app.NewOrgKeyService(orgKeyReads{signedIn: true}).List(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []app.OrgKeys{
		{Org: "acme", OrgName: "Acme", Keys: []account.OrgKey{
			{Name: "claude", Provider: "anthropic", Cluster: "aurora", AllowedModels: []string{"claude-opus-5-5"}},
		}},
		{Org: "kiwi", OrgName: "Kiwi", Keys: []account.OrgKey{}, Failure: "the API answered 503"},
	}, listed, "one organization that cannot be read leaves the others shown")

	listed, err = app.NewOrgKeyService(orgKeyReads{}).List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed, "no account signed in, no organization's keys")
}

// writesAKey is a method that would take an organization's key: one
// that puts, sets, adds, enters or changes a model key or an
// organization's key.
var writesAKey = regexp.MustCompile(`(?i)^(put|set|add|enter|change|replace|rotate|seal).*(modelkey|orgkey|apikey)`)

// No surface of the desktop takes an organization's key value: the
// account client and the page's services read their names alone, and an
// organization registers its keys on its own cluster (ADR-0324).
func TestDesktop_TakesNoOrganizationsKeyValue(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeFor[*account.Client](), reflect.TypeFor[*app.OrgKeyService](), reflect.TypeFor[*app.SecretService](),
	} {
		for i := range typ.NumMethod() {
			assert.NotRegexp(t, writesAKey, typ.Method(i).Name, "%s has a method that takes a key", typ)
		}
	}
	assert.Regexp(t, writesAKey, "PutModelKey", "control: a method that writes a model key is caught")
	key := reflect.TypeFor[account.OrgKey]()
	for i := range key.NumField() {
		assert.NotRegexp(t, `(?i)value|secret|sealed`, key.Field(i).Name, "an OrgKey holds no value")
	}
}
