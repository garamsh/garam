package tokenbroker_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// atWork are the workspaces of a PC whose registered bot is at run, or
// whose run cannot be read.
type atWork struct {
	workspaces
	run    string
	unread error
}

func (w atWork) PrincipalFor(ctx context.Context, name, uid string) (tokenbroker.Principal, bool, error) {
	p, ok, err := w.workspaces.PrincipalFor(ctx, name, uid)
	p.InRun = func(ctx context.Context) (context.Context, error) { return botrun.WithID(ctx, w.run), w.unread }
	return p, ok, err
}

// inRun is a garam and a delegator that note the run each token names.
type inRun struct {
	*garam
	*delegator
	named []string
}

func (r *inRun) ConnectionToken(ctx context.Context, a registeredbot.Acting, connection string) (tokenbroker.Token, error) {
	r.named = append(r.named, connection+" in "+botrun.Of(ctx))
	return r.garam.ConnectionToken(ctx, a, connection)
}

func (r *inRun) Exchange(ctx context.Context, bot string, jwk json.RawMessage, audience string, scope []string) (tokenbroker.Delegated, error) {
	r.named = append(r.named, audience+" in "+botrun.Of(ctx))
	return r.delegator.Exchange(ctx, bot, jwk, audience, scope)
}

func TestIssueToken_NamesTheRunTheBotIsAtAndIsKeptForAMomentAlone(t *testing.T) {
	for name, c := range map[string]struct {
		run                  string
		delegated, connected time.Duration
	}{
		"at a run": {"r1", 10 * time.Second, 10 * time.Second},
		"at none":  {"", 10 * time.Minute, time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			g := &inRun{garam: newGaram(), delegator: &delegator{}}
			client, _, _ := serving(t, atWork{run: c.run}, g, withService(g.delegator), func(cfg *tokenbroker.Config) { cfg.Delegation = g })
			jwk, _ := gatewayKey(t)

			service, err := client.IssueToken(t.Context(), askWithKey("garam", egresssocket.ID("ann"), "REG1", jwk))
			require.NoError(t, err)
			mail, err := client.IssueToken(t.Context(), ask("mail", tokenbroker.Namespace, egresssocket.ID("ann"), "REG1"))
			require.NoError(t, err)

			assert.Equal(t, []string{"codehub in " + c.run, "mail in " + c.run}, g.named)
			assert.Equal(t, now.Add(c.delegated), service.GetExpiresAt().AsTime())
			assert.Equal(t, now.Add(c.connected), mail.GetExpiresAt().AsTime())
		})
	}
}

func TestIssueToken_ATokenOfARunThatExpiresSoonerKeepsItsOwnExpiry(t *testing.T) {
	g := &inRun{garam: newGaram()}
	g.token.ExpiresAt = now.Add(4 * time.Second)
	client, _, _ := serving(t, atWork{run: "r1"}, g)

	mail, err := client.IssueToken(t.Context(), ask("mail", tokenbroker.Namespace, egresssocket.ID("ann"), "REG1"))

	require.NoError(t, err)
	assert.Equal(t, now.Add(4*time.Second), mail.GetExpiresAt().AsTime())
}

func TestIssueToken_AsksForNoTokenWhereTheRunCannotBeRead(t *testing.T) {
	g := &inRun{garam: newGaram()}
	client, _, _ := serving(t, atWork{unread: errors.New("the disk is full")}, g)

	_, err := client.IssueToken(t.Context(), ask("mail", tokenbroker.Namespace, egresssocket.ID("ann"), "REG1"))

	assert.Equal(t, codes.Unavailable, status.Code(err))
	assert.Empty(t, g.named)
}

func TestPrincipalFor_ARegisteredBotIsInTheRunOfItsOwnAndAPersonalOneInNone(t *testing.T) {
	inHand := func(ctx context.Context, bot string) (context.Context, error) {
		return botrun.WithID(ctx, "run of "+bot), nil
	}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, &apps{}, tokenbroker.WithPersonalBots(&personal{}),
		tokenbroker.WithRuns(inHand))
	require.NoError(t, b.Bind(t.Context()))

	ann, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID("ann-local"), "REG1")
	require.NoError(t, err)
	require.True(t, ok)
	ctx, err := ann.InRun(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "run of ann-local", botrun.Of(ctx))

	pat, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID("pat-local"), "grn:root/iam/bot/p1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Nil(t, pat.InRun)
}
