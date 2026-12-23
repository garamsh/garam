package account_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

func TestACallOthersWaitForGivesUpOnAServerThatDoesNotAnswer(t *testing.T) {
	signer, release := &shopAPI{}, make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api")
		if strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path) {
			signer.ServeHTTP(w, r)
			return
		}
		<-release
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	c := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	signIn(t, c, srv)
	account.SetCallLimit(c, 50*time.Millisecond)
	account.SetUploadLimit(c, 50*time.Millisecond)

	on, body := document.CommentedPage{Page: "p"}, "x"
	calls := map[string]func(context.Context) error{
		"who":        func(ctx context.Context) error { _, err := c.Who(ctx); return err },
		"copies":     func(ctx context.Context) error { _, err := c.SharedCopies(ctx); return err },
		"copy":       func(ctx context.Context) error { _, err := c.SharedCopy(ctx, "p"); return err },
		"put":        func(ctx context.Context) error { _, err := c.PutSharedCopy(ctx, "p", "n", "b", 1); return err },
		"delete":     func(ctx context.Context) error { return c.DeleteSharedCopy(ctx, "p", nil) },
		"share":      func(ctx context.Context) error { _, err := c.SetSharedCopyShares(ctx, "p", nil); return err },
		"recipients": func(ctx context.Context) error { _, err := c.CoworkRecipients(ctx); return err },
		"list": func(ctx context.Context) error {
			_, err := c.ListComments(ctx, on, document.CommentQuery{})
			return err
		},
		"comment": func(ctx context.Context) error {
			_, err := c.AddComment(ctx, on, document.CommentDraft{Body: body})
			return err
		},
		"change": func(ctx context.Context) error {
			_, err := c.ChangeComment(ctx, on, "c1", document.CommentChange{Body: &body})
			return err
		},
		"identity": func(ctx context.Context) error { _, err := c.Identity(ctx); return err },
		"check": func(ctx context.Context) error {
			_, err := c.CheckBot(ctx, "acme", "ann", []account.BotCheck{{Action: "secret-use", Target: "k"}})
			return err
		},
		"uncomment": func(ctx context.Context) error { return c.DeleteComment(ctx, on, "c1") },
		"order": func(ctx context.Context) error {
			_, err := c.PlaceOrder(ctx, "p-1", account.OrderDraft{Title: "t", For: "me"})
			return err
		},
		"order with a document": func(ctx context.Context) error {
			_, err := c.PlaceOrder(ctx, "p-1", account.OrderDraft{
				Title: "t", For: "me", Files: []account.FileUpload{{Name: "n", Data: []byte{1}}},
			})
			return err
		},
		"withdraw": func(ctx context.Context) error { return c.Withdraw(ctx, "o-1") },
		"promote": func(ctx context.Context) error {
			_, err := c.Promote(ctx, "acme", "p-1", account.Promotion{})
			return err
		},
		"publish": func(ctx context.Context) error {
			_, err := c.Publish(ctx, "acme", "p-1", true)
			return err
		},
		"say to maker":   func(ctx context.Context) error { return c.SayToMaker(ctx, "o-1", body) },
		"ask changes":    func(ctx context.Context) error { return c.AskChanges(ctx, "o-1", body) },
		"say to orderer": func(ctx context.Context) error { return c.SayToOrderer(ctx, "acme", "o-1", body) },
		"result": func(ctx context.Context) error {
			_, err := c.AddOrderResult(ctx, "acme", "o-1", account.FileUpload{Name: "n", Data: []byte{1}})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			// The test's own bound, far past the client's.
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()

			err := call(ctx)

			assert.Equal(t, errorx.KindUnavailable, errorx.KindOf(err), "%v", err)
			assert.NoError(t, ctx.Err(), "the client gave up by itself")
		})
	}
}
