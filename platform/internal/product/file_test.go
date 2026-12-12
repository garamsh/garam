package product_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/platform/internal/product"
)

func TestUpload_Valid(t *testing.T) {
	ok := func(name, media string, n int) product.Upload {
		return product.Upload{Name: name, MediaType: media, Data: []byte(strings.Repeat("x", n))}
	}
	got, err := ok("  brief.pdf ", "Application/PDF", 3).Valid()
	assert.NoError(t, err)
	assert.Equal(t, "brief.pdf", got.Name)
	assert.Equal(t, "application/pdf", got.MediaType)
	got, err = ok("a", "", 1).Valid()
	assert.NoError(t, err)
	assert.Equal(t, "application/octet-stream", got.MediaType, "no type is opaque bytes")

	for name, u := range map[string]product.Upload{
		"empty name":    ok("  ", "", 1),
		"path":          ok("a/b.txt", "", 1),
		"backslash":     ok(`a\b.txt`, "", 1),
		"control":       ok("a\x00b", "", 1),
		"long name":     ok(strings.Repeat("n", 201), "", 1),
		"empty bytes":   ok("a", "", 0),
		"over 8 MiB":    ok("a", "", product.MaxFileBytes+1),
		"type no slash": ok("a", "text", 1),
		"long type":     ok("a", "text/"+strings.Repeat("p", 130), 1),
	} {
		_, err := u.Valid()
		assert.Error(t, err, name)
	}
	_, err = ok("a", "", product.MaxFileBytes).Valid()
	assert.NoError(t, err, "8 MiB exactly")
}

func TestPromotion_ValidKindAndDuration(t *testing.T) {
	p := product.Promotion{Title: "T", Summary: "S"}
	got, err := p.Valid()
	assert.NoError(t, err)
	assert.Equal(t, product.KindOther, got.Kind, "no kind is other")

	p.Kind, p.DurationHours = product.KindOps, product.MaxDurationHours
	_, err = p.Valid()
	assert.NoError(t, err)
	p.Kind = "food"
	_, err = p.Valid()
	assert.ErrorIs(t, err, product.ErrKind)
	p.Kind, p.DurationHours = product.KindOps, product.MaxDurationHours+1
	_, err = p.Valid()
	assert.ErrorIs(t, err, product.ErrDuration)
	p.DurationHours = -1
	_, err = p.Valid()
	assert.ErrorIs(t, err, product.ErrDuration)
}
