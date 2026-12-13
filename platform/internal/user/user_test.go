package user_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/platform/internal/user"
)

func TestParseNickname_TrimsAndBounds(t *testing.T) {
	got, err := user.ParseNickname("  가람 Ada  ")
	require.NoError(t, err)
	assert.Equal(t, "가람 Ada", got)

	long := strings.Repeat("가", user.NicknameMaxLength)
	got, err = user.ParseNickname(long)
	require.NoError(t, err)
	assert.Equal(t, long, got, "the bound counts characters, not bytes")

	for name, in := range map[string]string{
		"empty":    "",
		"blank":    " \t ",
		"too long": long + "가",
		"NUL":      "a\x00b",
		"not UTF8": "a\xffb",
	} {
		_, err := user.ParseNickname(in)
		assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), name)
	}
}

func TestParseAddress_AcceptsOneBareAddressAndNothingElse(t *testing.T) {
	got, err := user.ParseAddress("  ada@example.com ")
	require.NoError(t, err)
	assert.Equal(t, "ada@example.com", got)
	cleared, err := user.ParseAddress(" ")
	require.NoError(t, err)
	assert.Empty(t, cleared)

	for _, bad := range []string{"ada", "Ada <ada@example.com>", "a@example.com, b@example.com", "a@example.com\r\nBcc: v@example.com", "a@" + strings.Repeat("b", 260) + ".com"} {
		_, err := user.ParseAddress(bad)
		assert.ErrorIs(t, err, user.ErrAddress, bad)
	}
}
