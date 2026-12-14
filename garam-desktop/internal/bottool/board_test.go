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
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// acted is one change a bot asked of the platform.
type acted struct {
	verb, bot, item string
	next            []string
	draft           bottool.ItemDraft
}

// board holds the product launch, whose processes are draft (mira's) to
// review (noor's), and review to the final ship (noor's) and docs
// (ines's), and the item i1 open in draft. It records what is asked of
// it as which bot, moves items as it is asked, and refuses as it is told.
type board struct {
	items  map[string]bottool.Item
	acts   []acted
	placed []string
	refuse error
}

var at = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

var launch = bottool.Product{ID: "launch", Name: "Launch", Manager: "owner", Organization: "acme"}

func processesFor(bot string) []bottool.Process {
	return []bottool.Process{
		{ID: "draft", Name: "Draft", Owner: "mira", Mine: bot == "mira", Next: []string{"review"}},
		{ID: "review", Name: "Review", Owner: "noor", Mine: bot == "noor", Next: []string{"ship", "docs"}},
		{ID: "ship", Name: "Ship", Owner: "noor", Mine: bot == "noor"},
		{ID: "docs", Name: "Docs", Owner: "ines", Mine: bot == "ines"},
	}
}

func newBoard() *board {
	return &board{items: map[string]bottool.Item{"i1": {
		ID: "i1", Product: "launch", Process: "draft", Title: "Spec", Content: "# Spec", State: "open", ChangedAt: at,
	}}}
}

func (b *board) Products(context.Context, string) ([]bottool.Product, error) {
	if b.refuse != nil {
		return nil, b.refuse
	}
	return []bottool.Product{launch}, nil
}

func (b *board) Product(_ context.Context, bot, id string) (bottool.ProductBoard, error) {
	if id != launch.ID {
		return bottool.ProductBoard{}, errors.New("no such product: " + id)
	}
	items := []bottool.Item{}
	for _, i := range b.items {
		items = append(items, i)
	}
	slices.SortFunc(items, func(a, b bottool.Item) int { return compare(a.ID, b.ID) })
	return bottool.ProductBoard{Product: launch, Processes: processesFor(bot), Items: items}, nil
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func (b *board) act(a acted) error {
	b.acts = append(b.acts, a)
	return b.refuse
}

func (b *board) AddItem(_ context.Context, bot string, d bottool.ItemDraft) (bottool.Item, error) {
	if err := b.act(acted{verb: "add", bot: bot, draft: d}); err != nil {
		return bottool.Item{}, err
	}
	i := bottool.Item{ID: "i2", Product: "launch", Process: d.Process, Title: d.Title, Content: d.Content, State: "open",
		ChangedAt: at}
	b.items[i.ID] = i
	return i, nil
}

func (b *board) ChangeItem(_ context.Context, bot, id, title, content string) (bottool.Item, error) {
	if err := b.act(acted{verb: "change", bot: bot, item: id, draft: bottool.ItemDraft{Title: title, Content: content}}); err != nil {
		return bottool.Item{}, err
	}
	i := b.items[id]
	i.Title, i.Content = title, content
	b.items[id] = i
	return i, nil
}

// HandOn moves the item to the one process named, or makes a sub-item
// in each of several.
func (b *board) HandOn(_ context.Context, bot, id string, next []string) (bottool.Item, error) {
	if err := b.act(acted{verb: "hand on", bot: bot, item: id, next: next}); err != nil {
		return bottool.Item{}, err
	}
	i := b.items[id]
	if len(next) == 1 {
		i.Process = next[0]
		b.items[id] = i
		return i, nil
	}
	for _, to := range next {
		sub := bottool.Item{ID: id + "-" + to, Product: i.Product, Process: to, Parent: id, Title: i.Title,
			Content: i.Content, State: "open"}
		b.items[sub.ID] = sub
		i.SubItems = append(i.SubItems, sub.ID)
	}
	i.State = "waiting"
	b.items[id] = i
	return i, nil
}

func (b *board) Finish(_ context.Context, bot, id string) (bottool.Item, error) {
	if err := b.act(acted{verb: "finish", bot: bot, item: id}); err != nil {
		return bottool.Item{}, err
	}
	i := b.items[id]
	i.State = "done"
	b.items[id] = i
	return i, nil
}

func (b *board) Place(_ context.Context, bot, product string, d bottool.OrderDraft) (bottool.Order, error) {
	b.placed = append(b.placed, bot+"/"+product+"/"+d.Title+"/"+d.Request)
	return bottool.Order{ID: "o1", Product: product, Title: d.Title, State: "open", Turn: "maker"}, nil
}

func (b *board) Orders(_ context.Context, bot string) ([]bottool.Order, error) {
	if bot != "mira" {
		return []bottool.Order{}, nil
	}
	return []bottool.Order{{ID: "o1", Product: "launch", Title: "Kit", Request: "a long request", State: "open", Turn: "maker"}}, nil
}

func (b *board) Order(_ context.Context, bot, id string) (bottool.OrderDetail, error) {
	if bot != "mira" || id != "o1" {
		return bottool.OrderDetail{}, errors.New("no such order")
	}
	return bottool.OrderDetail{
		Order: bottool.Order{ID: "o1", Product: "launch", Title: "Kit", Request: "a long request", State: "delivered",
			Turn: "none", Result: "done"},
		Steps: []bottool.OrderStep{{Process: "draft", At: at}},
	}, nil
}

// always restricts every bot, as the registered bots are.
func always(context.Context, string) (bool, error) { return true, nil }

func newBoardTools(b *board) bottool.Service {
	return bottool.NewService(&messages{}, participants{}, newDocuments(), b, bottool.Coworks{}, &servers{}, nil, always)
}

func TestCall_ListsProductsWithTheirManagers(t *testing.T) {
	answer := newBoardTools(newBoard()).Call(t.Context(), call(bottool.ListProducts, `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"products":[{"id":"launch","name":"Launch","manager":"owner","organization":"acme","published":false}]}`, string(answer.Structured))
}

func TestCall_ReadsAProductWithItsProcesses(t *testing.T) {
	answer := newBoardTools(newBoard()).Call(t.Context(), call(bottool.ReadProduct, `{"id":"launch"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"id":"launch","name":"Launch","manager":"owner","organization":"acme","published":false,"processes":[`+
		`{"id":"draft","name":"Draft","owner":"mira","next":["review"]},`+
		`{"id":"review","name":"Review","owner":"noor","next":["ship","docs"]},`+
		`{"id":"ship","name":"Ship","owner":"noor","next":[],"final":true},`+
		`{"id":"docs","name":"Docs","owner":"ines","next":[],"final":true}]}`, string(answer.Structured))
}

func TestCall_ListsTheItemsWaitingForTheCallingBotByDefault(t *testing.T) {
	b := newBoard()
	b.items["i3"] = bottool.Item{ID: "i3", Product: "launch", Process: "review", Title: "Notes", State: "open"}
	b.items["i4"] = bottool.Item{ID: "i4", Product: "launch", Process: "draft", Title: "Old", State: "done"}
	s := newBoardTools(b)
	titles := func(a bottool.Answer) []string {
		var got struct{ Items []struct{ Title string } }
		require.False(t, a.Failed, a.Text)
		require.NoError(t, json.Unmarshal(a.Structured, &got))
		var out []string
		for _, i := range got.Items {
			out = append(out, i.Title)
		}
		return out
	}

	assert.Equal(t, []string{"Spec"}, titles(s.Call(t.Context(), call(bottool.ListItems, `{}`))), "open, in mira's processes")
	assert.Equal(t, []string{"Old"}, titles(s.Call(t.Context(),
		call(bottool.ListItems, `{"product":"launch","process":"draft","state":"done"}`))))
	assert.ElementsMatch(t, []string{"Spec", "Notes", "Old"}, titles(s.Call(t.Context(),
		call(bottool.ListItems, `{"whose":"anyone","state":"any"}`))))
	assert.NotContains(t, s.Call(t.Context(), call(bottool.ListItems, `{}`)).Text, "# Spec", "a list carries no content")
}

func TestCall_ReadsAnItemWithItsContentOnce(t *testing.T) {
	answer := newBoardTools(newBoard()).Call(t.Context(), call(bottool.ReadItem, `{"id":"i1"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Empty(t, answer.Structured, "the content is carried once")
	assert.JSONEq(t, `{"id":"i1","product":"launch","process":"draft","title":"Spec","state":"open",`+
		`"changedAt":"2026-12-11T09:00:00Z","content":"# Spec"}`, answer.Text)
}

func TestCall_CreatesAnItemAsTheCallingBot(t *testing.T) {
	b := newBoard()

	answer := newBoardTools(b).Call(t.Context(), call(bottool.CreateItem,
		`{"process":"draft","title":"Notes","content":"<p>a & b</p>"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []acted{{verb: "add", bot: "mira", draft: bottool.ItemDraft{
		Process: "draft", Title: "Notes", Content: "<p>a & b</p>",
	}}}, b.acts)
	assert.Contains(t, answer.Text, `"id":"i2"`)
}

func TestCall_ChangesAnItemAsTheCallingBotKeepingWhatItLeavesOut(t *testing.T) {
	b := newBoard()

	answer := newBoardTools(b).Call(t.Context(), call(bottool.ChangeItem, `{"id":"i1","content":"# Spec, done"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []acted{{verb: "change", bot: "mira", item: "i1", draft: bottool.ItemDraft{
		Title: "Spec", Content: "# Spec, done",
	}}}, b.acts)
}

func TestCall_HandsOnAnItemAsTheCallingBot(t *testing.T) {
	b := newBoard()

	answer := newBoardTools(b).Call(t.Context(), call(bottool.HandOnItem, `{"id":"i1","next":["review"]}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []acted{{verb: "hand on", bot: "mira", item: "i1", next: []string{"review"}}}, b.acts)
	var handed struct {
		Process string
		Went    []struct{ Item, Process string }
	}
	require.NoError(t, json.Unmarshal(answer.Structured, &handed))
	assert.Equal(t, "review", handed.Process)
	assert.Equal(t, []struct{ Item, Process string }{{"i1", "review"}}, handed.Went)
}

func TestCall_HandsOnAnItemToSeveralSayingWhereEachWent(t *testing.T) {
	b := newBoard()
	b.items["i1"] = bottool.Item{ID: "i1", Product: "launch", Process: "review", State: "open", SubItems: []string{"i0"}}
	b.items["i0"] = bottool.Item{ID: "i0", Product: "launch", Process: "ship", Parent: "i1", State: "done"}

	answer := newBoardTools(b).Call(t.Context(), call(bottool.HandOnItem, `{"id":"i1","next":["ship","docs"]}`))

	require.False(t, answer.Failed, answer.Text)
	var handed struct {
		State string
		Went  []struct{ Item, Process string }
	}
	require.NoError(t, json.Unmarshal(answer.Structured, &handed))
	assert.Equal(t, "waiting", handed.State)
	assert.ElementsMatch(t, []struct{ Item, Process string }{{"i1-ship", "ship"}, {"i1-docs", "docs"}}, handed.Went)
}

func TestCall_FinishesAnItemAsTheCallingBot(t *testing.T) {
	b := newBoard()

	answer := newBoardTools(b).Call(t.Context(), call(bottool.FinishItem, `{"id":"i1"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []acted{{verb: "finish", bot: "mira", item: "i1"}}, b.acts)
	assert.Contains(t, answer.Text, `"state":"done"`)
}

func TestCall_TellsTheBotWhyTheBoardRefusesIt(t *testing.T) {
	refusal := errors.New("you may not work on this product: the organization's policy forbids it")
	for name, c := range map[string]struct {
		call   bottool.Call
		refuse error
		says   string
	}{
		"an actor named":    {call(bottool.CreateItem, `{"process":"draft","title":"t","content":"","actor":"owner"}`), nil, "schema"},
		"another state":     {call(bottool.ListItems, `{"state":"closed"}`), nil, "open, waiting, done or any"},
		"another whose":     {call(bottool.ListItems, `{"whose":"noor"}`), nil, "mine or anyone"},
		"nothing to change": {call(bottool.ChangeItem, `{"id":"i1"}`), nil, "at least one"},
		"no item changed":   {call(bottool.ChangeItem, `{"id":"i9","title":"t"}`), nil, `no such item: "i9"`},
		"no such item":      {call(bottool.ReadItem, `{"id":"i9"}`), nil, `no such item: "i9"`},
		"no such product":   {call(bottool.ReadProduct, `{"id":"p9"}`), nil, `no such product: p9`},
		"a list refused":    {call(bottool.ListProducts, `{}`), refusal, refusal.Error()},
		"a create refused":  {call(bottool.CreateItem, `{"process":"review","title":"t","content":""}`), refusal, refusal.Error()},
		"a change refused":  {call(bottool.ChangeItem, `{"id":"i1","title":"t"}`), refusal, refusal.Error()},
		"a hand-on refused": {call(bottool.HandOnItem, `{"id":"i1","next":["ship"]}`), refusal, refusal.Error()},
		"a finish refused":  {call(bottool.FinishItem, `{"id":"i1"}`), refusal, refusal.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBoard()
			b.refuse = c.refuse

			answer := newBoardTools(b).Call(t.Context(), c.call)

			assert.True(t, answer.Failed)
			assert.Contains(t, answer.Text, c.says)
			assert.Empty(t, answer.Structured)
		})
	}
}

func TestCall_AnUnregisteredBotIsRefusedWhatTheBoardServes(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	for _, name := range []string{bottool.ListProducts, bottool.CreateItem, bottool.PlaceOrder, bottool.ListOrders} {
		answer := s.Call(t.Context(), call(name, `{}`))
		assert.True(t, answer.Failed, name)
		assert.Contains(t, answer.Text, "only to a bot registered with an organization", name)
	}
}

func TestCall_ARegisteredBotWithNoCredentialIsToldSo(t *testing.T) {
	b := newBoard()
	b.refuse = registeredbot.ErrNoCredential

	answer := newBoardTools(b).Call(t.Context(), call(bottool.ListProducts, `{}`))

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "holds no credential")
}

func TestCall_PlacesAnOrderAsTheCallingBot(t *testing.T) {
	b := newBoard()
	answer := newBoardTools(b).Call(t.Context(), call(bottool.PlaceOrder, `{"product":"launch","title":"Kit","request":"Make a kit"}`))

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []string{"mira/launch/Kit/Make a kit"}, b.placed, "the orderer is the calling bot, never an argument")
	assert.JSONEq(t, `{"id":"o1","product":"launch","title":"Kit","state":"open","turn":"maker","placedAt":"0001-01-01T00:00:00Z"}`,
		string(answer.Structured))
	answer = newBoardTools(b).Call(t.Context(), call(bottool.PlaceOrder,
		`{"product":"launch","title":"Kit","request":"x","orderer":"noor"}`))
	assert.True(t, answer.Failed, "an orderer cannot be named")
}

func TestCall_ListsAndReadsOnlyTheCallingBotsOrders(t *testing.T) {
	s := newBoardTools(newBoard())
	as := func(bot, name, args string) bottool.Answer {
		c := call(name, args)
		c.Bot = bot
		return s.Call(t.Context(), c)
	}

	answer := as("kai", bottool.ListOrders, `{}`)
	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"orders":[]}`, string(answer.Structured), "mira's orders are not kai's")

	answer = as("mira", bottool.ListOrders, `{}`)
	require.False(t, answer.Failed, answer.Text)
	assert.NotContains(t, answer.Text, "a long request", "a list leaves the request out")

	answer = as("mira", bottool.ReadOrder, `{"id":"o1"}`)
	require.False(t, answer.Failed, answer.Text)
	assert.Contains(t, answer.Text, `"result":"done"`)
	assert.Contains(t, answer.Text, `"steps":["draft"]`)
	assert.True(t, as("kai", bottool.ReadOrder, `{"id":"o1"}`).Failed, "another bot's order is none")
}
