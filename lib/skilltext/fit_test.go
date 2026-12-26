package skilltext

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The table is the screens' matching's too.
func TestFit(t *testing.T) {
	raw, err := os.ReadFile("testdata/fit.json")
	require.NoError(t, err)
	var cases []struct {
		Name          string
		Abouts, Texts []string
		Want          [][2]int
	}
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := [][2]int{}
			for _, m := range Fit(c.Abouts, c.Texts, 3) {
				got = append(got, [2]int{m.Text, m.About})
			}
			assert.Equal(t, c.Want, got)
		})
	}
}
