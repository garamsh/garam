package v1alpha1_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	v1alpha1 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

func TestDefinitionsRelease_IsTheLowestReleaseByNumberAndNoneForAnyThatIsNotARelease(t *testing.T) {
	for _, c := range []struct {
		name    string
		carried []string
		want    string
		ok      bool
	}{
		{"one release", []string{"0.15.0", "0.15.0", "0.15.0", "0.15.0"}, "0.15.0", true},
		{"by number, not by text", []string{"0.15.0", "0.10.0", "0.9.0", "0.15.0"}, "0.9.0", true},
		{"major before minor", []string{"1.0.0", "0.99.99"}, "0.99.99", true},
		{"nothing read", nil, "", false},
		{"a definition with no release", []string{"0.15.0", ""}, "", false},
		{"two parts", []string{"0.15"}, "", false},
		{"a prefix", []string{"v0.15.0"}, "", false},
		{"a pre-release", []string{"0.15.0-rc.1"}, "", false},
		{"a leading zero", []string{"0.015.0"}, "", false},
		{"a sign", []string{"0.+15.0"}, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := v1alpha1.DefinitionsRelease(c.carried)
			assert.Equal(t, c.ok, ok)
			assert.Equal(t, c.want, got)
		})
	}
}
