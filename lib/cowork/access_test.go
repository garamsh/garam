package cowork_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

func TestRoleActions_EachRoleTakesWhatTheOneBeforeItDoes(t *testing.T) {
	read, comment := cowork.ActionRead, cowork.ActionComment
	write, manage := cowork.ActionWrite, cowork.ActionManage
	assert.Equal(t, []cowork.Action{read}, cowork.RoleView.Actions())
	assert.Equal(t, []cowork.Action{read, comment}, cowork.RoleComment.Actions())
	assert.Equal(t, []cowork.Action{read, comment, write}, cowork.RoleEdit.Actions())
	assert.Equal(t, []cowork.Action{read, comment, write, manage}, cowork.RoleManage.Actions())
	assert.Nil(t, cowork.Role("owner").Actions(), "a string that is no role")

	assert.True(t, cowork.RoleEdit.Allows(write))
	assert.False(t, cowork.RoleEdit.Allows(manage), "edit does not share")
	assert.False(t, cowork.RoleView.Allows(comment), "view does not comment")
}

func TestRoleFrom_NamesTheStrongestRoleWhoseEveryActionIsAllowed(t *testing.T) {
	from := func(allowed ...cowork.Action) (cowork.Role, bool) {
		return cowork.RoleFrom(func(a cowork.Action) bool { return slices.Contains(allowed, a) })
	}
	for _, role := range cowork.Roles {
		got, ok := from(role.Actions()...)
		require.True(t, ok, role)
		assert.Equal(t, role, got, "exactly the actions of %s", role)
	}

	got, ok := from(cowork.ActionRead, cowork.ActionWrite, cowork.ActionManage)
	require.True(t, ok)
	assert.Equal(t, cowork.RoleView, got, "write without comment is no stronger than view")

	_, ok = from(cowork.ActionComment, cowork.ActionWrite)
	assert.False(t, ok, "nothing without read")
}

func TestParseRole_TakesEditWhereNoneIsNamedAndRefusesOthers(t *testing.T) {
	role, err := cowork.ParseRole("")
	require.NoError(t, err)
	assert.Equal(t, cowork.RoleEdit, role)

	role, err = cowork.ParseRole("manage")
	require.NoError(t, err, "control: a role that is one")
	assert.Equal(t, cowork.RoleManage, role)

	for _, s := range []string{"owner", "Edit", "read"} {
		_, err := cowork.ParseRole(s)
		assert.ErrorIs(t, err, cowork.ErrRole, s)
	}
}

func TestParseDefaultRole_TakesEditWhereNeverSetAndRefusesManage(t *testing.T) {
	role, err := cowork.ParseDefaultRole("")
	require.NoError(t, err)
	assert.Equal(t, cowork.RoleEdit, role)

	for _, want := range []cowork.Role{cowork.RoleView, cowork.RoleComment, cowork.RoleEdit} {
		got, err := cowork.ParseDefaultRole(string(want))
		require.NoError(t, err, want)
		assert.Equal(t, want, got)
	}

	for _, s := range []string{"manage", "owner", "Edit"} {
		_, err := cowork.ParseDefaultRole(s)
		assert.ErrorIs(t, err, cowork.ErrDefaultRole, s)
	}
}
