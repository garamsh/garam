package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// itemLimits says what the hub refuses of an item, so a model writes
// within it.
var itemLimits = fmt.Sprintf("A title is required and at most %d characters, and the content at most %d KiB "+
	"of UTF-8.", document.MaxTitleRunes, document.MaxContentBytes>>10)

// whoActs says who may act on an item, which every tool that changes
// one is refused for otherwise.
const whoActs = "Only the item's process's owner, its product's manager or the owner may, a group acting " +
	"through its lead; a done item is not changed again."

var productTools = [...]Tool{
	{
		Name: ListProducts,
		Description: "List the current organization's products, which every participant reads, each with its " +
			"manager, its organization and whether the Store shows it. There are none while the app works " +
			"for this PC only.",
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
	},
	{
		Name: ReadProduct,
		Description: "Read one product: its manager and its processes, each with its owner and the processes " +
			"an item is handed on to from it. A process with none after it is final.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The product's id, from list_products"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name: ListItems,
		Description: "List items in the order they were made, with each one's title, process and state but not " +
			"its content. With no arguments it lists the open items waiting for you: those in the processes " +
			"you own or lead a group that owns.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"product":{"type":"string","description":"Only the items of this product, by id"},` +
			`"process":{"type":"string","description":"Only the items in this process, by id"},` +
			`"state":{"type":"string","enum":["open","waiting","done","any"],"description":` +
			`"Only items in this state, open by default: open waits at its process for its owner, ` +
			`waiting waits on its sub-items, done is finished"},` +
			`"whose":{"type":"string","enum":["mine","anyone"],"description":` +
			`"mine, the default, lists only items in processes you own or lead; anyone lists every owner's"}},` +
			`"additionalProperties":false}`),
	},
	{
		Name: ReadItem,
		Description: "Read one item in full: its content, its sub-items, and each move it made from process " +
			"to process.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The item's id, from list_items"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name: CreateItem,
		Description: "Create an item in a process, open there, of the process's product; the process's owner is " +
			"woken for it, unless that is you or a group you lead. Only that process's owner, its product's " +
			"manager or the owner may, a group acting through its lead. " + itemLimits,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"process":{"type":"string","description":"The process's id, from read_product"},` +
			`"title":{"type":"string","description":"What the item is called"},` +
			`"content":{"type":"string","description":"The item itself"}},` +
			`"required":["process","title","content"],"additionalProperties":false}`),
	},
	{
		Name: ChangeItem,
		Description: "Change an item: what you give replaces what it says, and what you leave out stays. " +
			whoActs + " " + itemLimits,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The item's id, from list_items"},` +
			`"title":{"type":"string","description":"Its new title"},` +
			`"content":{"type":"string","description":"Its new content, in full"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name: HandOnItem,
		Description: "Hand an open item on to one or more of the processes after its own. One moves it there; " +
			"several make a sub-item in each, and the item waits until every sub-item is done. The answer says " +
			"where it went and what came of waking each next process's owner: woken (a bot given a task), " +
			"notified (a person), held (until the owner approves the wake), denied, or not-woken (you are that " +
			"owner, or lead the group that is), and none yet where the hub asks again later. The item moves " +
			"whichever it is; read_item reads a held wake as the owner has since answered it. " + whoActs,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The item's id, from list_items"},` +
			`"next":{"type":"array","items":{"type":"string"},"minItems":1,"uniqueItems":true,` +
			`"description":"The ids of the processes to hand it to, each one after its process, from read_product"}},` +
			`"required":["id","next"],"additionalProperties":false}`),
	},
	{
		Name: FinishItem,
		Description: "Finish an open item at a final process, one with no process after it, which makes it done. " +
			"Where it is the last of its parent's sub-items to be done, the parent is open again and its " +
			"process's owner is woken. " + whoActs,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The item's id, from list_items"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
}

// managed is one product as a bot reads it.
type managed struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Manager string `json:"manager"`
	// Organization is the organization the product belongs to.
	Organization string `json:"organization"`
	// Published says whether the Store shows the product.
	Published bool `json:"published"`
}

func managedOf(p product.Product) managed {
	return managed{
		ID: p.ID, Name: p.Name, Manager: p.Manager, Organization: p.Organization, Published: p.Published,
	}
}

// step is one of a product's processes as a bot reads it.
type step struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Owner string   `json:"owner"`
	Next  []string `json:"next"`
	Final bool     `json:"final,omitempty"`
}

// item is one item as a list shows it to a bot.
type item struct {
	ID        string        `json:"id"`
	Product   string        `json:"product"`
	Process   string        `json:"process"`
	Parent    string        `json:"parent,omitempty"`
	Title     string        `json:"title"`
	State     product.State `json:"state"`
	SubItems  []string      `json:"subItems,omitempty"`
	ChangedAt time.Time     `json:"changedAt"`
}

func itemOf(i product.Item) item {
	return item{
		ID: i.ID, Product: i.Product, Process: i.Process, Parent: i.Parent, Title: i.Title, State: i.State,
		SubItems: i.SubItems, ChangedAt: i.ChangedAt,
	}
}

// move is one move of an item as a bot reads it. From is empty for its
// creation, and Woken until the wake is answered.
type move struct {
	From  string        `json:"from,omitempty"`
	To    []string      `json:"to"`
	By    string        `json:"by"`
	At    time.Time     `json:"at"`
	Woken product.Woken `json:"woken,omitempty"`
}

// readItem is one item as a bot reads it in full.
type readItem struct {
	item
	Content string `json:"content"`
	Moves   []move `json:"moves"`
}

// went is where a hand-on took the item or one of its sub-items, and
// what came of waking that process's owner.
type went struct {
	Item    string        `json:"item"`
	Process string        `json:"process"`
	Woken   product.Woken `json:"woken,omitempty"`
}

// handedOn is what a hand-on is answered.
type handedOn struct {
	item
	Went []went `json:"went"`
}

func (s *service) listProducts(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	all, err := s.products.Products(ctx)
	if err != nil {
		return nil, err
	}
	products := []managed{}
	for _, p := range all {
		products = append(products, managedOf(p))
	}
	return map[string][]managed{"products": products}, nil
}

func (s *service) readProduct(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	p, processes, err := s.products.Product(ctx, a.ID)
	if errors.Is(err, product.ErrUnknownProduct) {
		return nil, fmt.Errorf("%w: %q", err, a.ID)
	}
	if err != nil {
		return nil, err
	}
	steps := []step{}
	for _, one := range processes {
		next := append([]string{}, one.Next...)
		steps = append(steps, step{ID: one.ID, Name: one.Name, Owner: one.Owner, Next: next, Final: len(next) == 0})
	}
	return struct {
		managed
		Processes []step `json:"processes"`
	}{managedOf(p), steps}, nil
}

type listItemsArguments struct {
	Product string `json:"product"`
	Process string `json:"process"`
	State   string `json:"state"`
	Whose   string `json:"whose"`
}

// listItems lists the items the arguments pick, by default the open
// ones waiting for the bot that called.
func (s *service) listItems(ctx context.Context, c Call) (any, error) {
	var a listItemsArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	f := product.Filter{Product: a.Product, Process: a.Process}
	switch a.State {
	case "":
		f.State = product.StateOpen
	case string(product.StateOpen), string(product.StateWaiting), string(product.StateDone):
		f.State = product.State(a.State)
	case "any":
	default:
		return nil, fmt.Errorf("%w: state is open, waiting, done or any", errArguments)
	}
	switch a.Whose {
	case "", "mine":
		f.Owner = c.Bot
	case "anyone":
	default:
		return nil, fmt.Errorf("%w: whose is mine or anyone", errArguments)
	}
	all, err := s.products.Items(ctx, f)
	if err != nil {
		return nil, err
	}
	items := []item{}
	for _, i := range all {
		items = append(items, itemOf(i))
	}
	return map[string][]item{"items": items}, nil
}

// lookUpItem answers the item id with its moves, naming id where it is
// none.
func (s *service) lookUpItem(ctx context.Context, id string) (product.Item, []product.Move, error) {
	i, moves, err := s.products.Item(ctx, id)
	if errors.Is(err, product.ErrUnknownItem) {
		return product.Item{}, nil, fmt.Errorf("%w: %q", err, id)
	}
	return i, moves, err
}

func (s *service) readItem(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	i, moves, err := s.lookUpItem(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	read := readItem{item: itemOf(i), Content: i.Content, Moves: []move{}}
	for _, m := range moves {
		read.Moves = append(read.Moves, move{From: m.From, To: m.To, By: m.By, At: m.At, Woken: m.Woken})
	}
	return read, nil
}

type createItemArguments struct {
	Process string `json:"process"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

// createItem creates as the bot that called, from its task in hand.
func (s *service) createItem(ctx context.Context, c Call) (any, error) {
	var a createItemArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	i, err := s.products.CreateItem(ctx, c.Bot, c.Task,
		product.ItemDraft{Process: a.Process, Title: a.Title, Content: a.Content})
	if err != nil {
		return nil, err
	}
	return itemOf(i), nil
}

// changeItemArguments is a change, each member absent left as it is.
type changeItemArguments struct {
	ID      string  `json:"id"`
	Title   *string `json:"title"`
	Content *string `json:"content"`
}

// errNoItemChange is a change of an item that names nothing to change.
var errNoItemChange = errors.New("give at least one of title and content")

// changeItem changes as the bot that called, over the item as it is
// read.
func (s *service) changeItem(ctx context.Context, c Call) (any, error) {
	var a changeItemArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	if a.Title == nil && a.Content == nil {
		return nil, errNoItemChange
	}
	i, _, err := s.lookUpItem(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	draft := product.ItemDraft{Title: i.Title, Content: i.Content}
	if a.Title != nil {
		draft.Title = *a.Title
	}
	if a.Content != nil {
		draft.Content = *a.Content
	}
	changed, err := s.products.ChangeItem(ctx, c.Bot, a.ID, draft)
	if err != nil {
		return nil, err
	}
	return itemOf(changed), nil
}

type handOnArguments struct {
	ID   string   `json:"id"`
	Next []string `json:"next"`
}

// handOnItem hands on as the bot that called, from its task in hand,
// and answers what came of each wake the hand-on asked.
func (s *service) handOnItem(ctx context.Context, c Call) (any, error) {
	var a handOnArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	handed, err := s.products.HandOn(ctx, c.Bot, c.Task, a.ID, a.Next)
	if err != nil {
		return nil, err
	}
	moved := []string{handed.ID}
	if handed.State == product.StateWaiting {
		// A split's own move names the processes it reached, and its
		// sub-items are the item's newest, one in each.
		_, moves, err := s.lookUpItem(ctx, handed.ID)
		if err != nil {
			return nil, err
		}
		if len(moves) == 0 {
			return nil, fmt.Errorf("the item %q was handed on and keeps no move", handed.ID)
		}
		split := len(moves[len(moves)-1].To)
		moved = handed.SubItems[max(len(handed.SubItems)-split, 0):]
	}
	answer := handedOn{item: itemOf(handed), Went: []went{}}
	for _, id := range moved {
		i, moves, err := s.lookUpItem(ctx, id)
		if err != nil {
			return nil, err
		}
		one := went{Item: i.ID, Process: i.Process}
		if len(moves) > 0 {
			one.Woken = moves[len(moves)-1].Woken
		}
		answer.Went = append(answer.Went, one)
	}
	return answer, nil
}

// finishItem finishes as the bot that called, from its task in hand.
func (s *service) finishItem(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	finished, err := s.products.Finish(ctx, c.Bot, c.Task, a.ID)
	if err != nil {
		return nil, err
	}
	return itemOf(finished), nil
}
