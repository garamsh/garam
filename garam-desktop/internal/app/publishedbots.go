package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// publishWithin bounds how long making a bot waits for its tool list
// to be put: listing a connector's tools waits on its server, and a
// server that does not answer must not hold the bot back. The tools'
// server puts the list again at its next round.
const publishWithin = 10 * time.Second

// toolPublisher puts each bot's tool list on the daemon.
// bottooldaemon.Server is it.
type toolPublisher interface {
	Publish(ctx context.Context) error
}

// publishedBots is a participant.Service that has the hub's tools put
// on a bot as it is made, so that the bot's first task lists them: the
// tools' server would otherwise put them at its next round, up to a
// minute later (#3187).
type publishedBots struct {
	participant.Service
	tools toolPublisher
}

// CreateBot makes the bot, then puts the lists. A list that could not
// be put is logged and no failure of making the bot.
func (p publishedBots) CreateBot(ctx context.Context, bot participant.NewBot) (participant.Participant, error) {
	made, err := p.Service.CreateBot(ctx, bot)
	if err != nil {
		return made, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publishWithin)
	defer cancel()
	if err := p.tools.Publish(ctx); err != nil {
		slog.WarnContext(ctx, "the hub's tools were not put on a bot as it was made", "bot", made.ID, "error", err)
	}
	return made, nil
}
