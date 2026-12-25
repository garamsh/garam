package secretform_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/secretform"
)

func TestHolds(t *testing.T) {
	assert.True(t, secretform.Holds("fix the login\npassword: swordfish"))
	assert.True(t, secretform.Holds("-----BEGIN X-----"))
	assert.True(t, secretform.Holds("push with https://kim:pw@host/x"))
	assert.False(t, secretform.Holds("Rotate the password of the database"))
}
