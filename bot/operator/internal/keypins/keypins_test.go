package keypins_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

const (
	key1      = "key-1"
	key2      = "key-2"
	laterID   = "c-2"
	earlierID = "c-0"
)

func TestPin_Take(t *testing.T) {
	at := time.Unix(1_800_000_000, 0).UTC()
	first := keypins.Container{ID: "c-1", Started: at, Restarts: 1}
	held := keypins.Pin{Key: key1, Container: first}
	started := keypins.Container{ID: laterID, Started: at.Add(1), Restarts: 1}
	restarted := keypins.Container{ID: laterID, Started: at, Restarts: 2}
	setBack := keypins.Container{ID: laterID, Started: at.Add(-time.Hour), Restarts: 2}
	for name, test := range map[string]struct {
		pin    keypins.Pin
		key    string
		in     keypins.Container
		served bool
		kept   keypins.Pin
	}{
		"the pinned key":                           {held, key1, first, true, held},
		"another key":                              {held, key2, first, false, held},
		"another key with no container known":      {held, key2, keypins.Container{}, false, held},
		"the pinned key with no container known":   {held, key1, keypins.Container{}, true, held},
		"another key in a container started later": {held, key2, started, true, keypins.Pin{Key: key2, Container: started}},
		"another key in the same second's restart": {held, key2, restarted, true, keypins.Pin{Key: key2, Container: restarted}},
		"another key after the clock was set back": {held, key2, setBack, true, keypins.Pin{Key: key2, Container: setBack}},
		"another key in an earlier container":      {held, key2, keypins.Container{ID: earlierID, Started: at.Add(-1)}, false, held},
		"another key under a lower restart count":  {held, key2, keypins.Container{ID: earlierID, Started: at.Add(1)}, false, held},
		"another key under an ID no later":         {held, key2, keypins.Container{ID: earlierID, Started: at, Restarts: 1}, false, held},
		"the pinned key in an earlier container":   {held, key1, keypins.Container{ID: earlierID, Started: at.Add(-1)}, true, held},
		"the pinned key's first container":         {keypins.Pin{Key: key1}, key1, first, true, held},
		"another key where none was known":         {keypins.Pin{Key: key1}, key2, first, false, keypins.Pin{Key: key1}},
	} {
		t.Run(name, func(t *testing.T) {
			kept, served := test.pin.Take(test.key, test.in)
			assert.Equal(t, test.served, served)
			assert.Equal(t, test.kept, kept)
		})
	}
}

func TestStores_DividesTheBotsAmongEveryPart(t *testing.T) {
	stores := make(keypins.Stores, 16)
	held := make([]int, len(stores))
	for n := range 1000 {
		bot := fmt.Sprintf("team/bot-%d", n)
		require.Equal(t, stores.Part(bot), stores.Part(bot))
		held[stores.Part(bot)]++
	}
	for part, bots := range held {
		assert.InDelta(t, 62, bots, 40, "part %d", part)
	}
}
