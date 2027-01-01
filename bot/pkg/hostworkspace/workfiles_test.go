package hostworkspace

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBareOrigin_HoldsNoUserOrPassword(t *testing.T) {
	for address, want := range map[string]string{
		"https://user:pw@example.com/a/b.git":     "https://example.com/a/b.git",
		"https://token@example.com/a.git?x=token": "https://example.com/a.git",
		"ssh://git@example.com:22/a.git":          "ssh://example.com:22/a.git",
		"git@example.com:a/b.git":                 "example.com:a/b.git",
		"user:pw@example.com:a/b.git":             "example.com:a/b.git",
		"example.com:a/b.git":                     "example.com:a/b.git",
		"ext::sh -c touch% x":                     "",
		"file:///workspace/other":                 "",
		"/workspace/other":                        "",
		"../other":                                "",
		"https://%zz":                             "",
	} {
		assert.Equal(t, want, bareOrigin(address), "address %q", address)
	}
}
