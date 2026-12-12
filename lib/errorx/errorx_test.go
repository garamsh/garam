package errorx_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		kind    errorx.Kind
		want    errorx.Kind
		message string
	}{
		{"not_found", errorx.KindNotFound, errorx.KindNotFound, "user not found"},
		{"already_exists", errorx.KindAlreadyExists, errorx.KindAlreadyExists, "user exists"},
		{"permission_denied", errorx.KindPermissionDenied, errorx.KindPermissionDenied, "forbidden"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := errorx.New(tc.kind, tc.message)
			assert.Equal(t, tc.want, errorx.KindOf(err))
			assert.Equal(t, tc.message, err.Error())
			assert.NoError(t, errors.Unwrap(err))
		})
	}
}

func TestWrap_NilReturnsNil(t *testing.T) {
	assert.Nil(t, errorx.Wrap(nil, "ignored"))
}

func TestWrap_KindFromChain(t *testing.T) {
	inner := errorx.New(errorx.KindNotFound, "user not found")
	outer := errorx.Wrap(inner, "user lookup")

	assert.True(t, errorx.IsKind(outer, errorx.KindNotFound))
	assert.Equal(t, "user lookup: user not found", outer.Error())
}

func TestWrap_KindOverride(t *testing.T) {
	inner := errorx.New(errorx.KindInternal, "boom")
	outer := errorx.Wrap(inner, "user create", errorx.KindAlreadyExists)

	assert.True(t, errorx.IsKind(outer, errorx.KindAlreadyExists))
	assert.Same(t, inner, errors.Unwrap(outer))
}

func TestKindOf_UnknownForPlainError(t *testing.T) {
	plain := errors.New("plain")
	assert.Equal(t, errorx.KindUnknown, errorx.KindOf(plain))
	assert.False(t, errorx.IsKind(plain, errorx.KindNotFound))
}

func TestKindOf_DeepChain(t *testing.T) {
	inner := errorx.New(errorx.KindPermissionDenied, "denied")
	mid := fmt.Errorf("mid: %w", inner)
	outer := errorx.Wrap(mid, "service call")

	require.True(t, errorx.IsKind(outer, errorx.KindPermissionDenied))
}

func TestKind_String(t *testing.T) {
	tests := []struct {
		k    errorx.Kind
		want string
	}{
		{errorx.KindNotFound, "not_found"},
		{errorx.KindAlreadyExists, "already_exists"},
		{errorx.KindPermissionDenied, "permission_denied"},
		{errorx.KindUnauthenticated, "unauthenticated"},
		{errorx.KindInternal, "internal"},
		{errorx.KindUnknown, "unknown"},
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.k.String())
		})
	}
}

func TestCodeOf(t *testing.T) {
	coded := errorx.NewWithCode(errorx.KindNotFound, "secret.not_found",
		"no such secret", map[string]string{"name": "token"})
	wrapped := fmt.Errorf("read: %w", errorx.Wrap(coded, "load"))

	code, params, ok := errorx.CodeOf(wrapped)
	require.True(t, ok)
	assert.Equal(t, "secret.not_found", code)
	assert.Equal(t, map[string]string{"name": "token"}, params)
	assert.Equal(t, errorx.KindNotFound, errorx.KindOf(wrapped))
	assert.ErrorIs(t, wrapped, coded)
}

func TestCodeOf_NoneForUncodedError(t *testing.T) {
	for _, err := range []error{
		nil,
		errors.New("plain"),
		errorx.New(errorx.KindInternal, "uncoded"),
		errorx.Wrap(errorx.New(errorx.KindInternal, "uncoded"), "context"),
	} {
		_, _, ok := errorx.CodeOf(err)
		assert.False(t, ok)
	}
}

func TestCodeOf_ReadsThroughJoin(t *testing.T) {
	coded := errorx.NewWithCode(errorx.KindNotFound, "secret.not_found", "no such secret", nil)

	code, _, ok := errorx.CodeOf(errors.Join(errors.New("other"), coded))

	require.True(t, ok)
	assert.Equal(t, "secret.not_found", code)
}

func TestWrapWithCode(t *testing.T) {
	cause := errorx.New(errorx.KindNotFound, "gone")
	err := errorx.WrapWithCode(cause, "update.unreadable", "read the list", nil, errorx.KindUnavailable)

	code, _, ok := errorx.CodeOf(err)
	require.True(t, ok)
	assert.Equal(t, "update.unreadable", code)
	assert.Equal(t, errorx.KindUnavailable, errorx.KindOf(err))
	assert.ErrorIs(t, err, cause)
	assert.Nil(t, errorx.WrapWithCode(nil, "x", "y", nil))
}
