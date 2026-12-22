package platformsdk_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// A group stays where it is unless the caller names a parent, so a
// rename must not carry the null that moves it to the top (ADR-0396).
func TestGroupPatch_CarriesAParentOnlyWhereTheCallerGaveOne(t *testing.T) {
	name := "Payments"
	for _, tc := range []struct {
		name  string
		patch platformsdk.GroupPatch
		want  string
	}{
		{"a rename", platformsdk.GroupPatch{Name: &name}, `{"name":"Payments"}`},
		{"a move to the top", platformsdk.GroupPatch{Parent: json.RawMessage(`null`)}, `{"parent":null}`},
		{"a move", platformsdk.GroupPatch{Parent: json.RawMessage(`"grn:acme/iam/group/eng"`)}, `{"parent":"grn:acme/iam/group/eng"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.patch)
			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(got))
		})
	}
}
