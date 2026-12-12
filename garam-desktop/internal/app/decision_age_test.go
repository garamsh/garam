package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecisionMaxAgeFromEnvironment(t *testing.T) {
	read := func(value string) (time.Duration, error) {
		return DecisionMaxAgeFromEnvironment(func(name string) string {
			if name == DecisionMaxAgeVariable {
				return value
			}
			return ""
		})
	}
	d, err := read("")
	require.NoError(t, err)
	assert.Zero(t, d, "unset leaves the default")
	d, err = read("12h")
	require.NoError(t, err)
	assert.Equal(t, 12*time.Hour, d)
	for _, bad := range []string{"soon", "0s", "-1h", "12"} {
		_, err = read(bad)
		assert.ErrorContains(t, err, DecisionMaxAgeVariable, bad)
	}
}
