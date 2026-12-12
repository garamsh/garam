package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/lib/errorx"
)

func TestMarshalError_CodedErrorCarriesItsCode(t *testing.T) {
	coded := errorx.NewWithCode(errorx.KindNotFound, "secret.not_found",
		"no such secret", map[string]string{"name": "token"})

	got := MarshalError(fmt.Errorf("delete: %w", errorx.Wrap(coded, "forget")))

	assert.JSONEq(t, `{"code":"secret.not_found","params":{"name":"token"}}`, string(got))
}

func TestMarshalError_CodeWithoutParamsOmitsThem(t *testing.T) {
	coded := errorx.NewWithCode(errorx.KindUnauthenticated, "organization.signed_out", "signed out", nil)

	assert.JSONEq(t, `{"code":"organization.signed_out"}`, string(MarshalError(coded)))
}

func TestMarshalError_UncodedErrorKeepsTheDefault(t *testing.T) {
	assert.Nil(t, MarshalError(errors.New("plain")))
	assert.Nil(t, MarshalError(errorx.New(errorx.KindInternal, "uncoded")))
}
