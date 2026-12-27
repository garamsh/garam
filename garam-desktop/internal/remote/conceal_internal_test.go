package remote

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A key without its end is over where its lines are, so that the rest of
// the text is read.
func TestConceal_AKeyWithoutItsEnd(t *testing.T) {
	const begins = "-----BEGIN RSA PRIVATE KEY-----"
	for text, want := range map[string]string{
		"use " + begins + "\nand then talk of it\n":                           "use [secret]and then talk of it\n",
		begins + "\nProc-Type: 4,ENCRYPTED\n\nQUJD/+==\nQUJD\nwhat is it?\nx": "[secret]what is it?\nx",
		begins + "\nQUJD\n-----END RSA PRIVATE KEY-----\nplain":               "[secret]\nplain",
		begins + "\nnot base64: a\n-----END RSA PRIVATE KEY-----\nplain":      "[secret]\nplain",
		begins: "[secret]",
	} {
		assert.Equal(t, want, conceal(text), text)
	}
}
