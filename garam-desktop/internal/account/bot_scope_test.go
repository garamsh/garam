package account_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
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
