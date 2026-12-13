package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/material"
)

type tagged struct {
	material.Service
	asked []material.Kind
}

func (t *tagged) Tagged(_ context.Context, kind material.Kind) ([]material.Tag, error) {
	t.asked = append(t.asked, kind)
	return []material.Tag{{Item: string(kind), Organization: "acme"}}, nil
}

func TestMaterialService_AnswersMailAndDocumentsEachOfItsOwnKind(t *testing.T) {
	service := &tagged{}
	s := NewMaterialService(service)

	mail, err := s.MailOrganizations(t.Context())
	require.NoError(t, err)
	documents, err := s.DocumentOrganizations(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []material.Tag{{Item: "mail", Organization: "acme"}}, mail)
	assert.Equal(t, []material.Tag{{Item: "document", Organization: "acme"}}, documents)
	assert.Equal(t, []material.Kind{material.KindMail, material.KindDocument}, service.asked)
}
