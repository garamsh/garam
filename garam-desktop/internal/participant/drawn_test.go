package participant_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// drawnLooks are looks as lib/design draws them, which its own test
// reads too: neither side changes how a bot is drawn without the other.
const drawnLooks = "../../../lib/design/src/lib/__tests__/drawn-looks.json"

func TestDrawnAs_IsTheLookThePageDraws(t *testing.T) {
	raw, err := os.ReadFile(drawnLooks)
	require.NoError(t, err)
	var cases []struct {
		ID, Saved string
		Look      participant.Drawn
	}
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)

	for _, c := range cases {
		assert.Equal(t, c.Look, participant.DrawnAs(c.ID, c.Saved), "%s %s", c.ID, c.Saved)
	}
}

func TestDrawnAs_KeepsAPartOfANewerKit(t *testing.T) {
	got := participant.DrawnAs("bot", `{"color":"rose","head":"crown","face":null,"tool":null}`)

	assert.Equal(t, participant.Drawn{Color: "rose", Head: "crown"}, got)
}
