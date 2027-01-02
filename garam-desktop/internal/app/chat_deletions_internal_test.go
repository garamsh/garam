package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func TestFinishDeletions_TriesAgainAndDropsTheCardsOfEachFinishedChat(t *testing.T) {
	tries := 0
	resume := func(context.Context) ([]message.Unfinished, error) {
		tries++
		if tries == 1 {
			return []message.Unfinished{{Chat: "second", Bot: "mira"}}, errors.New("the daemon is not there")
		}
		return []message.Unfinished{{Chat: "mira", Bot: "mira"}}, nil
	}
	var forgot [][2]string
	forget := func(_ context.Context, bot, chat string) error {
		forgot = append(forgot, [2]string{bot, chat})
		return nil
	}

	finishDeletions(t.Context(), resume, forget, []time.Duration{0, 0, 0})

	assert.Equal(t, 2, tries)
	assert.Equal(t, [][2]string{{"mira", "second"}, {"mira", "mira"}}, forgot)
}
