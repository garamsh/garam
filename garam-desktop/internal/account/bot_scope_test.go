package account_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// answerAll answers every route of the bot's board, mail and presence
// with the shape it reads, so a test sees only which token each call
// presented.
func answerAll(w http.ResponseWriter, r *http.Request, path string) {
	empty := map[string]any{
		"products": []any{}, "orders": []any{}, "mail": []any{}, "processes": []any{}, "items": []any{}, "steps": []any{},
	}
	if strings.HasSuffix(path, "/board") {
		empty["product"] = map[string]any{}
	}
	if strings.HasPrefix(path, "/v1/store/orders/") {
		empty["order"] = map[string]any{}
	}
	switch {
	case r.Method == http.MethodDelete || strings.HasSuffix(path, "/take") || strings.HasSuffix(path, "/presence"):
		w.WriteHeader(http.StatusNoContent)
		return
	case r.Method == http.MethodPost && (strings.HasSuffix(path, "/product-items") || strings.HasSuffix(path, "/orders") ||
		strings.HasSuffix(path, "/reply") || strings.HasSuffix(path, "/access")):
		w.WriteHeader(http.StatusCreated)
	}
	_ = json.NewEncoder(w).Encode(empty)
}

// TestBotBoard_AsksEachRouteForTheActionItNeedsAndNoOther holds that a
// route is called with a delegated token whose scope is the one action
// its route checks (garam-server ADR-0374 decision 8), never the whole
// set, and that a bot's tokens are asked for once for each set.
func TestBotBoard_AsksEachRouteForTheActionItNeedsAndNoOther(t *testing.T) {
	client, garam := botClient(t, answerAll)
	b := account.RegisteredBots{Client: client}.Board(keeper{})
	ctx := t.Context()

	_, err := b.Products(ctx, "keeper")
	require.NoError(t, err)
	_, err = b.Product(ctx, "keeper", "launch")
	require.NoError(t, err)
	_, err = b.AddItem(ctx, "keeper", bottool.ItemDraft{Process: "p", Title: "t"})
	require.NoError(t, err)
	_, err = b.ChangeItem(ctx, "keeper", "i1", "t", "c")
	require.NoError(t, err)
	_, err = b.HandOn(ctx, "keeper", "i1", []string{"q"})
	require.NoError(t, err)
	_, err = b.Finish(ctx, "keeper", "i1")
	require.NoError(t, err)
	_, err = b.Place(ctx, "keeper", "launch", bottool.OrderDraft{Title: "t"})
	require.NoError(t, err)
	_, err = b.Orders(ctx, "keeper")
	require.NoError(t, err)
	_, err = b.Order(ctx, "keeper", "o1")
	require.NoError(t, err)

	calls := garam.seen()
	require.Len(t, calls, 9)
	for i, want := range []string{
		"iam:product.read", "iam:product.read", "iam:product.work", "iam:product.work", "iam:product.work",
		"iam:product.work", "iam:product.order", "iam:product.order", "iam:product.order",
	} {
		assert.Equal(t, []string{want}, calls[i].Scope, calls[i].Route)
	}
	assert.Len(t, garam.issuer.Exchanges, 3, "one token for each set of actions, kept for the next call")
}

// TestRegisteredBots_CarriesTheMailWithATokenForMessageSend holds that
// the bot's mail, its presence and the record of who opened it are each
// called with a delegated token for iam:message.send alone and none
// with a credential of the bot's own.
func TestRegisteredBots_CarriesTheMailWithATokenForMessageSend(t *testing.T) {
	client, garam := botClient(t, answerAll)
	p := account.RegisteredBots{Client: client}
	ctx := context.Background()

	_, err := p.Mail(ctx, "acme", "keeper")
	require.NoError(t, err)
	require.NoError(t, p.Take(ctx, "acme", "keeper", "m1"))
	require.NoError(t, p.Reply(ctx, "acme", "keeper", "m1", "done"))
	require.NoError(t, p.Present(ctx, "acme", "keeper", "online"))
	require.NoError(t, p.Access(ctx, "acme", "keeper", botaccess.Entry{OpenedAt: time.Now()}))

	calls := garam.seen()
	require.Len(t, calls, 5)
	for _, c := range calls {
		assert.Equal(t, []string{"iam:message.send"}, c.Scope, c.Route)
	}
	assert.Len(t, garam.issuer.Exchanges, 1)
}

// TestRegisteredBots_TellsAReplyRefusedForGoodFromOneToSendAgain holds
// that garam's own no to a reply is a ReplyRefused, and that what may
// pass is none: an outage, a limit or a server without the route.
func TestRegisteredBots_TellsAReplyRefusedForGoodFromOneToSendAgain(t *testing.T) {
	const detail = `{"detail":"it takes no answer"}`
	for status, c := range map[int]struct {
		body  string
		final bool
	}{
		http.StatusForbidden: {detail, true}, http.StatusNotFound: {detail, true}, http.StatusConflict: {detail, true},
		http.StatusUnauthorized: {detail, false}, http.StatusTooManyRequests: {detail, false},
		http.StatusServiceUnavailable: {detail, false}, http.StatusBadGateway: {"", false},
	} {
		client, _ := botClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, c.body)
		})

		err := account.RegisteredBots{Client: client}.Reply(t.Context(), "acme", "keeper", "m1", "done")

		require.Error(t, err)
		_, final := errors.AsType[*registeredbot.ReplyRefused](err)
		assert.Equal(t, c.final, final, status)
	}
}

// refusingItems answers the item routes the way garam does for a bot
// that is no party of the item: 403 insufficient_scope while the token
// lacks iam:product.manage, and what answerAll answers once it has it.
// A route that is not an item's is answerAll's.
func refusingItems(garam **botGaram, reason string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, path string) {
		calls := (*garam).seen()
		last := calls[len(calls)-1]
		if !strings.Contains(path, "/product-items/") || slices.Contains(last.Scope, "iam:product.manage") {
			answerAll(w, r, path)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 403, "detail": "not allowed", "kind": "permission_denied", "reason": reason})
	}
}

// TestBotBoard_AsksForManageOnlyWhereGaramSaidTheWorkNeededIt holds
// that an item the bot is no party of is worked with a second token for
// iam:product.manage as well, asked for once garam answered
// insufficient_scope and no earlier, and kept for the next such call.
func TestBotBoard_AsksForManageOnlyWhereGaramSaidTheWorkNeededIt(t *testing.T) {
	var garam *botGaram
	var client *account.Client
	client, garam = botClient(t, refusingItems(&garam, "insufficient_scope"))
	b := account.RegisteredBots{Client: client}.Board(keeper{})
	ctx := t.Context()

	_, err := b.AddItem(ctx, "keeper", bottool.ItemDraft{Process: "p", Title: "t"})
	require.NoError(t, err)
	require.Len(t, garam.seen(), 1, "an item of its own is worked with the token for the work alone")

	_, err = b.ChangeItem(ctx, "keeper", "i1", "t", "c")
	require.NoError(t, err, "control: the call goes through once the token has manage")
	_, err = b.Finish(ctx, "keeper", "i1")
	require.NoError(t, err)

	var scopes [][]string
	for _, c := range garam.seen() {
		scopes = append(scopes, c.Scope)
	}
	assert.Equal(t, [][]string{
		{"iam:product.work"},
		{"iam:product.work"}, {"iam:product.manage", "iam:product.work"},
		{"iam:product.work"}, {"iam:product.manage", "iam:product.work"},
	}, scopes, "each call tries the work alone and is made again once with manage")
	assert.Len(t, garam.issuer.Exchanges, 2, "the token with manage is asked for once")
}

func TestBotBoard_DoesNotAskForManageWhereTheRefusalIsAnother(t *testing.T) {
	var garam *botGaram
	var client *account.Client
	client, garam = botClient(t, refusingItems(&garam, ""))
	b := account.RegisteredBots{Client: client}.Board(keeper{})

	_, err := b.ChangeItem(t.Context(), "keeper", "i1", "t", "c")

	require.Error(t, err)
	assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied))
	assert.Len(t, garam.seen(), 1, "a policy's refusal is not made again with a wider token")
	assert.Len(t, garam.issuer.Exchanges, 1)
}
