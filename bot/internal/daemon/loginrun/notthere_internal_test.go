package loginrun

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/internal/daemon"
)

func TestNotThere_APlaceThatFetchesSaysTheEngineIsNotDownloadedYet(t *testing.T) {
	fetching := notThere([]string{"opencode"}, true)
	assert.ErrorIs(t, fetching, daemon.ErrNoEngine)
	assert.ErrorContains(t, fetching, "opencode has not been downloaded")

	assert.ErrorContains(t, notThere([]string{"codex", "codex-acp"}, false), "codex and codex-acp is not on the system's paths")
}
