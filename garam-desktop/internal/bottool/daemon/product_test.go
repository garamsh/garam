package daemon_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// launch is the product Launch, the owner's, whose process Draft,
// mira's, is followed by Review, noor's, which is final.
type launch struct {
	product       product.Product
	draft, review product.Process
}

func (h *hub) launch(t *testing.T) launch {
	t.Helper()
	ctx := t.Context()
	p, err := h.products.CreateProduct(ctx, participant.OwnerID,
		product.ProductDraft{Name: "Launch", Manager: participant.OwnerID})
	require.NoError(t, err)
	review, err := h.products.AddProcess(ctx, participant.OwnerID, p.ID,
		product.ProcessDraft{Name: "Review", Owner: "noor"})
	require.NoError(t, err)
	draft, err := h.products.AddProcess(ctx, participant.OwnerID, p.ID,
		product.ProcessDraft{Name: "Draft", Owner: "mira", Next: []string{review.ID}})
	require.NoError(t, err)
	return launch{product: p, draft: draft, review: review}
}

// handed is a hand-on's answer as a bot reads it.
type handed struct {
	ID, Process, State string
	Went               []struct{ Item, Process, Woken string }
}

func TestServer_BotsMoveAnItemAlongAProcessAsThemselves(t *testing.T) {
	h := newHub(t, "mira", "noor")
	l := h.launch(t)
	task := h.ask(t, "mira", "write the spec")
	h.ask(t, "noor", "review what reaches you")

	answer := h.call(t, "mira", bottool.CreateItem,
		map[string]string{"process": l.draft.ID, "title": "Spec", "content": "# Spec"})
	require.False(t, answer.IsError, text(t, answer))
	var created struct{ ID, Product, State string }
	require.NoError(t, json.Unmarshal(answer.StructuredContent, &created))
	assert.Equal(t, l.product.ID, created.Product, "the product is the process's")
	assert.Equal(t, "mira", h.wakes.last().Actor, "created as the calling bot")

	answer = h.call(t, "mira", bottool.ListItems, nil)
	require.False(t, answer.IsError, text(t, answer))
	assert.Contains(t, text(t, answer), created.ID, "an open item in mira's process waits for her")
	answer = h.call(t, "noor", bottool.ListItems, nil)
	assert.NotContains(t, text(t, answer), created.ID, "nor for noor, whose process it is not in")

	refused := h.call(t, "noor", bottool.ChangeItem, map[string]string{"id": created.ID, "content": "mine now"})
	allowed := h.call(t, "mira", bottool.ChangeItem, map[string]string{"id": created.ID, "content": "# Spec, done"})
	assert.True(t, refused.IsError, "noor owns no process the item is in")
	assert.Contains(t, text(t, refused), `"noor" is neither`)
	assert.False(t, allowed.IsError, "the control: mira owns it: %s", text(t, allowed))

	refused = h.call(t, "mira", bottool.HandOnItem, map[string]any{"id": created.ID, "next": []string{l.draft.ID}})
	assert.True(t, refused.IsError, "a process is not next after itself")
	assert.Contains(t, text(t, refused), "is not next after")

	answer = h.call(t, "mira", bottool.HandOnItem, map[string]any{"id": created.ID, "next": []string{l.review.ID}})
	require.False(t, answer.IsError, text(t, answer))
	var moved handed
	require.NoError(t, json.Unmarshal(answer.StructuredContent, &moved))
	assert.Equal(t, l.review.ID, moved.Process)
	assert.Equal(t, []struct{ Item, Process, Woken string }{{created.ID, l.review.ID, "not-woken"}}, moved.Went)
	wake := h.wakes.last()
	assert.Equal(t, "mira", wake.Actor, "handed on as the calling bot")
	assert.Equal(t, task.ID, wake.Task, "from the task it has in hand")
	assert.Equal(t, [2]string{"mira", "noor"}, [2]string{wake.From, wake.To})

	answer = h.call(t, "noor", bottool.ListItems, nil)
	assert.Contains(t, text(t, answer), created.ID, "the item waits for noor now")

	refused = h.call(t, "mira", bottool.FinishItem, map[string]string{"id": created.ID})
	assert.True(t, refused.IsError, "the item left mira's process")
	assert.Contains(t, text(t, refused), `"mira" is neither`)
	answer = h.call(t, "noor", bottool.FinishItem, map[string]string{"id": created.ID})
	require.False(t, answer.IsError, text(t, answer))
	assert.Contains(t, text(t, answer), `"state":"done"`)

	refused = h.call(t, "noor", bottool.ChangeItem, map[string]string{"id": created.ID, "title": "Again"})
	assert.True(t, refused.IsError)
	assert.Contains(t, text(t, refused), "done")

	answer = h.call(t, "noor", bottool.ReadItem, map[string]string{"id": created.ID})
	require.False(t, answer.IsError, text(t, answer))
	var read struct {
		Content string
		Moves   []struct{ From, By string }
	}
	require.NoError(t, json.Unmarshal([]byte(text(t, answer)), &read))
	assert.Equal(t, "# Spec, done", read.Content)
	assert.Equal(t, []struct{ From, By string }{{"", "mira"}, {l.draft.ID, "mira"}}, read.Moves)
}

func TestServer_BotsReadProducts(t *testing.T) {
	h := newHub(t, "mira", "noor")
	l := h.launch(t)
	h.ask(t, "mira", "what is there")

	answer := h.call(t, "mira", bottool.ListProducts, nil)
	require.False(t, answer.IsError, text(t, answer))
	assert.JSONEq(t, `{"products":[{"id":"`+l.product.ID+`","name":"Launch","manager":"owner","organization":"acme","published":false}]}`,
		string(answer.StructuredContent))

	answer = h.call(t, "mira", bottool.ReadProduct, map[string]string{"id": l.product.ID})
	require.False(t, answer.IsError, text(t, answer))
	var read struct {
		Processes []struct {
			ID, Owner string
			Next      []string
			Final     bool
		}
	}
	require.NoError(t, json.Unmarshal(answer.StructuredContent, &read))
	require.Len(t, read.Processes, 2)
	byID := map[string]int{read.Processes[0].ID: 0, read.Processes[1].ID: 1}
	draft, review := read.Processes[byID[l.draft.ID]], read.Processes[byID[l.review.ID]]
	assert.Equal(t, []string{l.review.ID}, draft.Next)
	assert.False(t, draft.Final)
	assert.Equal(t, "noor", review.Owner)
	assert.True(t, review.Final)
}

func TestServer_ReadsTheLargestItemWhole(t *testing.T) {
	h := newHub(t, "mira", "noor")
	l := h.launch(t)
	h.ask(t, "mira", "read it")
	// Of the characters JSON escapes most, which the answer carries
	// escaped twice.
	for name, char := range map[string]string{"of quotes": `"`, "of markup": "<"} {
		t.Run(name, func(t *testing.T) {
			largest, err := h.products.CreateItem(t.Context(), participant.OwnerID, "", product.ItemDraft{
				Process: l.draft.ID, Title: "Largest", Content: strings.Repeat(char, document.MaxContentBytes),
			})
			require.NoError(t, err)

			answer := h.call(t, "mira", bottool.ReadItem, map[string]string{"id": largest.ID})

			require.False(t, answer.IsError, text(t, answer))
			var read struct{ Content string }
			require.NoError(t, json.Unmarshal([]byte(text(t, answer)), &read))
			assert.Equal(t, largest.Content, read.Content)
		})
	}
}
