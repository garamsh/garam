package bottool_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// acted is one change a bot asked of the products.
type acted struct {
	verb, actor, task, item string
	next                    []string
	draft                   product.ItemDraft
}

// products holds the product launch, whose processes are draft (mira's)
// to review (noor's), and review to the final ship (noor's) and docs
// (ines's), and the item i1 open in draft. It records what is asked of
// it, moves items as it is asked, and refuses as it is told.
type products struct {
	items   map[string]product.Item
	moves   map[string][]product.Move
	filters []product.Filter
	acts    []acted
	// woken is what each wake a move asks is answered.
	woken  product.Woken
	refuse error
}

var at = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

var launch = product.Product{ID: "launch", Name: "Launch", Manager: "owner", Organization: "acme"}

var processes = []product.Process{
	{ID: "draft", Product: "launch", Name: "Draft", Owner: "mira", Next: []string{"review"}},
	{ID: "review", Product: "launch", Name: "Review", Owner: "noor", Next: []string{"ship", "docs"}},
	{ID: "ship", Product: "launch", Name: "Ship", Owner: "noor"},
	{ID: "docs", Product: "launch", Name: "Docs", Owner: "ines"},
}

func newProducts() *products {
	return &products{
		items: map[string]product.Item{"i1": {
			ID: "i1", Product: "launch", Process: "draft", Title: "Spec", Content: "# Spec", State: product.StateOpen,
			ChangedAt: at,
		}},
		moves: map[string][]product.Move{"i1": {{Item: "i1", To: []string{"draft"}, By: "owner", At: at,
			Woken: product.Woken("woken")}}},
		woken: product.Woken("woken"),
	}
}

func (p *products) Products(context.Context) ([]product.Product, error) {
	return []product.Product{launch}, nil
}

func (p *products) Product(_ context.Context, id string) (product.Product, []product.Process, error) {
	if id != launch.ID {
		return product.Product{}, nil, product.ErrUnknownProduct
	}
	return launch, slices.Clone(processes), nil
}

func (p *products) Items(_ context.Context, f product.Filter) ([]product.Item, error) {
	p.filters = append(p.filters, f)
	listed := []product.Item{}
	for _, i := range p.items {
		listed = append(listed, i)
	}
	return listed, nil
}

func (p *products) Item(_ context.Context, id string) (product.Item, []product.Move, error) {
	i, ok := p.items[id]
	if !ok {
		return product.Item{}, nil, product.ErrUnknownItem
	}
	return i, p.moves[id], nil
}

func (p *products) act(a acted) error {
	p.acts = append(p.acts, a)
	return p.refuse
}

func (p *products) CreateItem(_ context.Context, actor, task string, d product.ItemDraft) (product.Item, error) {
	if err := p.act(acted{verb: "create", actor: actor, task: task, draft: d}); err != nil {
		return product.Item{}, err
	}
	i := product.Item{ID: "i2", Product: "launch", Process: d.Process, Title: d.Title, Content: d.Content,
		State: product.StateOpen, ChangedAt: at}
	p.items[i.ID] = i
	return i, nil
}

func (p *products) ChangeItem(_ context.Context, actor, id string, d product.ItemDraft) (product.Item, error) {
	if err := p.act(acted{verb: "change", actor: actor, item: id, draft: d}); err != nil {
		return product.Item{}, err
	}
	i := p.items[id]
	i.Title, i.Content = d.Title, d.Content
	p.items[id] = i
	return i, nil
}

// HandOn moves the item to the one process named, or makes a sub-item
// in each of several.
func (p *products) HandOn(_ context.Context, actor, task, id string, next []string) (product.Item, error) {
	if err := p.act(acted{verb: "hand on", actor: actor, task: task, item: id, next: next}); err != nil {
		return product.Item{}, err
	}
	i := p.items[id]
	if len(next) == 1 {
		p.moves[id] = append(p.moves[id], product.Move{Item: id, From: i.Process, To: next, By: actor, Woken: p.woken})
		i.Process = next[0]
		p.items[id] = i
		return i, nil
	}
	p.moves[id] = append(p.moves[id], product.Move{Item: id, From: i.Process, To: next, By: actor,
		Woken: product.Woken("not-woken")})
	for _, to := range next {
		sub := product.Item{ID: id + "-" + to, Product: i.Product, Process: to, Parent: id, Title: i.Title,
			Content: i.Content, State: product.StateOpen}
		p.items[sub.ID] = sub
		p.moves[sub.ID] = []product.Move{{Item: sub.ID, From: i.Process, To: []string{to}, By: actor, Woken: p.woken}}
		i.SubItems = append(i.SubItems, sub.ID)
	}
	i.State = product.StateWaiting
	p.items[id] = i
	return i, nil
}

func (p *products) Finish(_ context.Context, actor, task, id string) (product.Item, error) {
	if err := p.act(acted{verb: "finish", actor: actor, task: task, item: id}); err != nil {
		return product.Item{}, err
	}
	i := p.items[id]
	i.State = product.StateDone
	p.items[id] = i
	return i, nil
}

func newProductTools(p *products) bottool.Service {
	return bottool.NewService(&messages{}, participants{}, newDocuments(), p, &orders{}, &servers{}, nil, never)
}

func TestCall_ListsProductsWithTheirManagers(t *testing.T) {
	answer := newProductTools(newProducts()).Call(t.Context(), call(bottool.ListProducts, `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"products":[{"id":"launch","name":"Launch","manager":"owner","organization":"acme","published":false}]}`, string(answer.Structured))
}

func TestCall_ReadsAProductWithItsProcesses(t *testing.T) {
	answer := newProductTools(newProducts()).Call(t.Context(), call(bottool.ReadProduct, `{"id":"launch"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"id":"launch","name":"Launch","manager":"owner","organization":"acme","published":false,"processes":[`+
		`{"id":"draft","name":"Draft","owner":"mira","next":["review"]},`+
		`{"id":"review","name":"Review","owner":"noor","next":["ship","docs"]},`+
		`{"id":"ship","name":"Ship","owner":"noor","next":[],"final":true},`+
		`{"id":"docs","name":"Docs","owner":"ines","next":[],"final":true}]}`, string(answer.Structured))
}

func TestCall_ListsTheItemsWaitingForTheCallingBotByDefault(t *testing.T) {
	p := newProducts()
	s := newProductTools(p)

	mine := s.Call(t.Context(), call(bottool.ListItems, `{}`))
	named := s.Call(t.Context(), call(bottool.ListItems, `{"product":"launch","process":"review","state":"done"}`))
	everyone := s.Call(t.Context(), call(bottool.ListItems, `{"whose":"anyone","state":"any"}`))

	for _, answer := range []bottool.Answer{mine, named, everyone} {
		require.False(t, answer.Failed, answer.Text)
	}
	assert.Equal(t, []product.Filter{
		{Owner: "mira", State: product.StateOpen},
		{Product: "launch", Process: "review", Owner: "mira", State: product.StateDone},
		{},
	}, p.filters)
	assert.Contains(t, mine.Text, `"title":"Spec"`)
	assert.NotContains(t, mine.Text, "# Spec", "a list carries no content")
}

func TestCall_ReadsAnItemWithItsContentOnce(t *testing.T) {
	answer := newProductTools(newProducts()).Call(t.Context(), call(bottool.ReadItem, `{"id":"i1"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Empty(t, answer.Structured, "the content is carried once")
	assert.JSONEq(t, `{"id":"i1","product":"launch","process":"draft","title":"Spec","state":"open",`+
		`"changedAt":"2026-12-11T09:00:00Z","content":"# Spec",`+
		`"moves":[{"to":["draft"],"by":"owner","at":"2026-12-11T09:00:00Z","woken":"woken"}]}`, answer.Text)
}

func TestCall_CreatesAnItemAsTheCallingBotFromItsTask(t *testing.T) {
	p := newProducts()

	answer := newProductTools(p).Call(t.Context(), call(bottool.CreateItem,
		`{"process":"draft","title":"Notes","content":"<p>a & b</p>"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []acted{{verb: "create", actor: "mira", task: "t1", draft: product.ItemDraft{
		Process: "draft", Title: "Notes", Content: "<p>a & b</p>",
	}}}, p.acts)
	assert.Contains(t, answer.Text, `"id":"i2"`)
}

func TestCall_ChangesAnItemAsTheCallingBotKeepingWhatItLeavesOut(t *testing.T) {
	p := newProducts()

	answer := newProductTools(p).Call(t.Context(), call(bottool.ChangeItem, `{"id":"i1","content":"# Spec, done"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []acted{{verb: "change", actor: "mira", item: "i1", draft: product.ItemDraft{
		Title: "Spec", Content: "# Spec, done",
	}}}, p.acts)
}

func TestCall_HandsOnAnItemAsTheCallingBotFromItsTask(t *testing.T) {
	p := newProducts()

	answer := newProductTools(p).Call(t.Context(), bottool.Call{
		Bot: "mira", Task: "t7", Name: bottool.HandOnItem, Arguments: json.RawMessage(`{"id":"i1","next":["review"]}`),
	})

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []acted{{verb: "hand on", actor: "mira", task: "t7", item: "i1", next: []string{"review"}}}, p.acts,
		"HandOn is given the call's bot and task")
	var handed struct {
		Process string
		Went    []struct{ Item, Process, Woken string }
	}
	require.NoError(t, json.Unmarshal(answer.Structured, &handed))
	assert.Equal(t, "review", handed.Process)
	assert.Equal(t, []struct{ Item, Process, Woken string }{{"i1", "review", "woken"}}, handed.Went)
}

func TestCall_HandsOnAnItemToSeveralSayingWhatBecameOfEachWake(t *testing.T) {
	p := newProducts()
	p.items["i1"] = product.Item{ID: "i1", Product: "launch", Process: "review", State: product.StateOpen,
		SubItems: []string{"i0"}}
	p.items["i0"] = product.Item{ID: "i0", Product: "launch", Process: "ship", Parent: "i1", State: product.StateDone}
	p.woken = product.Woken("held")

	answer := newProductTools(p).Call(t.Context(), call(bottool.HandOnItem, `{"id":"i1","next":["ship","docs"]}`))

	require.False(t, answer.Failed, answer.Text)
	var handed struct {
		State string
		Went  []struct{ Item, Process, Woken string }
	}
	require.NoError(t, json.Unmarshal(answer.Structured, &handed))
	assert.Equal(t, "waiting", handed.State)
	assert.Equal(t, []struct{ Item, Process, Woken string }{
		{"i1-ship", "ship", "held"}, {"i1-docs", "docs", "held"},
	}, handed.Went)
}

func TestCall_FinishesAnItemAsTheCallingBotFromItsTask(t *testing.T) {
	p := newProducts()

	answer := newProductTools(p).Call(t.Context(), call(bottool.FinishItem, `{"id":"i1"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []acted{{verb: "finish", actor: "mira", task: "t1", item: "i1"}}, p.acts)
	assert.Contains(t, answer.Text, `"state":"done"`)
}

func TestCall_TellsTheBotWhyAnItemIsRefused(t *testing.T) {
	refusal := errors.New("only the process's owner, the product's manager or the owner acts on it")
	for name, c := range map[string]struct {
		call   bottool.Call
		refuse error
		says   string
	}{
		"an actor named":    {call(bottool.CreateItem, `{"process":"draft","title":"t","content":"","actor":"owner"}`), nil, "schema"},
		"a task named":      {call(bottool.HandOnItem, `{"id":"i1","next":["review"],"task":"t0"}`), nil, "schema"},
		"another state":     {call(bottool.ListItems, `{"state":"closed"}`), nil, "open, waiting, done or any"},
		"another whose":     {call(bottool.ListItems, `{"whose":"noor"}`), nil, "mine or anyone"},
		"nothing to change": {call(bottool.ChangeItem, `{"id":"i1"}`), nil, "at least one"},
		"no item changed":   {call(bottool.ChangeItem, `{"id":"i9","title":"t"}`), nil, `no such item: "i9"`},
		"no such item":      {call(bottool.ReadItem, `{"id":"i9"}`), nil, `no such item: "i9"`},
		"no such product":   {call(bottool.ReadProduct, `{"id":"p9"}`), nil, `no such product: "p9"`},
		"a create refused":  {call(bottool.CreateItem, `{"process":"review","title":"t","content":""}`), refusal, refusal.Error()},
		"a change refused":  {call(bottool.ChangeItem, `{"id":"i1","title":"t"}`), refusal, refusal.Error()},
		"a hand-on refused": {call(bottool.HandOnItem, `{"id":"i1","next":["ship"]}`), refusal, refusal.Error()},
		"a finish refused":  {call(bottool.FinishItem, `{"id":"i1"}`), refusal, refusal.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProducts()
			p.refuse = c.refuse

			answer := newProductTools(p).Call(t.Context(), c.call)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, answer.Structured)
		})
	}
}
