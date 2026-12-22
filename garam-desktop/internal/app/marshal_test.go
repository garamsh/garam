package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/document"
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

func TestMarshalError_RefusalsTheScreensTellApartCarryTheirStatus(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"may not":     {errorx.New(errorx.KindPermissionDenied, "no"), `{"status":403}`},
		"moved on":    {errorx.New(errorx.KindFailedPrecondition, "moved on"), `{"status":409}`},
		"stale here":  {document.ErrStalePage, `{"code":"cowork.stale","status":409}`},
		"gone":        {errorx.New(errorx.KindNotFound, "no such page"), `{"status":404}`},
		"not reached": {errorx.Wrap(errors.New("dial"), "reach", errorx.KindUnavailable), `{"status":0}`},
		"a task's own": {
			&document.Refused{Status: 422, Err: errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.task", "no", nil)},
			`{"code":"cowork.task","status":422}`,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.JSONEq(t, c.want, string(MarshalError(fmt.Errorf("write: %w", c.err))))
		})
	}
}
