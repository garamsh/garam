package hubtool

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGaram_IsWithinItsBound(t *testing.T) {
	assert.NotEmpty(t, Garam().Body)
	assert.LessOrEqual(t, len(Garam().Body), maxGaramSkill)
}
