package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// itemLimits says what the hub refuses of an item, so a model writes
// within it.
var itemLimits = fmt.Sprintf("A title is required and at most %d characters, and the content at most %d KiB "+
	"of UTF-8.", document.MaxTitleRunes, document.MaxContentBytes>>10)

// whoActs says who may act on an item, which every tool that changes
// one is refused for otherwise.
const whoActs = "Only the item's process's owner, its product's manager or an administrator may; a done " +
	"item is not changed again."

var productTools = [...]Tool{
	{
		Name: ListProducts,
		Description: "List your organization's products, each with its manager, its organization and whether the " +
			"Store shows it. The organization decides what you may read.",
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
		Name:        ReadItem,
		Description: "Read one item in full: its content and its sub-items.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The item's id, from list_items"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name: CreateItem,
		Description: "Create an item in a process, open there, of the process's product; the process's owner is " +
			"told by mail that it waits, unless that is you. Only that process's owner, its product's " +
			"manager or an administrator may. " + itemLimits,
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
			"where it went; each next process's owner is told by mail that it waits. " + whoActs,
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
			"process's owner is told by mail. " + whoActs,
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

func managedOf(p Product) managed {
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
	ID        string    `json:"id"`
	Product   string    `json:"product"`
	Process   string    `json:"process"`
	Parent    string    `json:"parent,omitempty"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	SubItems  []string  `json:"subItems,omitempty"`
	ChangedAt time.Time `json:"changedAt"`
}

func itemOf(i Item) item {
	return item{
		ID: i.ID, Product: i.Product, Process: i.Process, Parent: i.Parent, Title: i.Title, State: i.State,
		SubItems: i.SubItems, ChangedAt: i.ChangedAt,
	}
}

// readItem is one item as a bot reads it in full.
type readItem struct {
	item
	Content string `json:"content"`
}

// went is where a hand-on took the item or one of its sub-items.
type went struct {
	Item    string `json:"item"`
	Process string `json:"process"`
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
	all, err := s.board.Products(ctx, c.Bot)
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
	b, err := s.board.Product(ctx, c.Bot, a.ID)
	if err != nil {
		return nil, err
	}
	steps := []step{}
	for _, one := range b.Processes {
		next := append([]string{}, one.Next...)
		steps = append(steps, step{ID: one.ID, Name: one.Name, Owner: one.Owner, Next: next, Final: len(next) == 0})
	}
	return struct {
		managed
		Processes []step `json:"processes"`
	}{managedOf(b.Product), steps}, nil
}

type listItemsArguments struct {
	Product string `json:"product"`
	Process string `json:"process"`
	State   string `json:"state"`
	Whose   string `json:"whose"`
}

// itemsOf reads the items of the boards the arguments pick: the one
// product's, or each of the organization's, with whether each item's
// process is the bot's.
func (s *service) itemsOf(ctx context.Context, bot, only string) ([]Item, map[string]bool, error) {
	ids := []string{only}
	if only == "" {
		all, err := s.board.Products(ctx, bot)
		if err != nil {
			return nil, nil, err
		}
		ids = ids[:0]
		for _, p := range all {
			ids = append(ids, p.ID)
		}
	}
	var items []Item
	mine := map[string]bool{}
	for _, id := range ids {
		b, err := s.board.Product(ctx, bot, id)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range b.Processes {
			mine[p.ID] = p.Mine
		}
		items = append(items, b.Items...)
	}
	return items, mine, nil
}

// listItems lists the items the arguments pick, by default the open
// ones waiting for the bot that called.
func (s *service) listItems(ctx context.Context, c Call) (any, error) {
	var a listItemsArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	state := "open"
	switch a.State {
	case "":
	case "open", "waiting", "done":
		state = a.State
	case "any":
		state = ""
	default:
		return nil, fmt.Errorf("%w: state is open, waiting, done or any", errArguments)
	}
	var onlyMine bool
	switch a.Whose {
	case "", "mine":
		onlyMine = true
	case "anyone":
	default:
		return nil, fmt.Errorf("%w: whose is mine or anyone", errArguments)
	}
	all, mine, err := s.itemsOf(ctx, c.Bot, a.Product)
	if err != nil {
		return nil, err
	}
	items := []item{}
	for _, i := range all {
		switch {
		case a.Process != "" && i.Process != a.Process,
			state != "" && i.State != state,
			onlyMine && !mine[i.Process]:
			continue
		}
		items = append(items, itemOf(i))
	}
	return map[string][]item{"items": items}, nil
}

// errUnknownItem is an item the bot's organization has none of.
var errUnknownItem = errors.New("no such item")

// lookUpItem answers the item id from the boards, naming id where it
// is none.
func (s *service) lookUpItem(ctx context.Context, bot, id string) (Item, error) {
	all, _, err := s.itemsOf(ctx, bot, "")
	if err != nil {
		return Item{}, err
	}
	at := slices.IndexFunc(all, func(i Item) bool { return i.ID == id })
	if at < 0 {
		return Item{}, fmt.Errorf("%w: %q", errUnknownItem, id)
	}
	return all[at], nil
}

func (s *service) readItem(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	i, err := s.lookUpItem(ctx, c.Bot, a.ID)
	if err != nil {
		return nil, err
	}
	return readItem{item: itemOf(i), Content: i.Content}, nil
}

type createItemArguments struct {
	Process string `json:"process"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

// createItem creates as the bot that called, which the platform checks.
func (s *service) createItem(ctx context.Context, c Call) (any, error) {
	var a createItemArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	i, err := s.board.AddItem(ctx, c.Bot, ItemDraft{Process: a.Process, Title: a.Title, Content: a.Content})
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
	i, err := s.lookUpItem(ctx, c.Bot, a.ID)
	if err != nil {
		return nil, err
	}
	title, content := i.Title, i.Content
	if a.Title != nil {
		title = *a.Title
	}
	if a.Content != nil {
		content = *a.Content
	}
	changed, err := s.board.ChangeItem(ctx, c.Bot, a.ID, title, content)
	if err != nil {
		return nil, err
	}
	return itemOf(changed), nil
}

type handOnArguments struct {
	ID   string   `json:"id"`
	Next []string `json:"next"`
}

// handOnItem hands on as the bot that called, and answers where the
// item, or each sub-item it split into, went.
func (s *service) handOnItem(ctx context.Context, c Call) (any, error) {
	var a handOnArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	handed, err := s.board.HandOn(ctx, c.Bot, a.ID, a.Next)
	if err != nil {
		return nil, err
	}
	answer := handedOn{item: itemOf(handed), Went: []went{{Item: handed.ID, Process: handed.Process}}}
	if handed.State == "waiting" {
		// A split's sub-items are the item's newest, one in each next
		// process.
		answer.Went = answer.Went[:0]
		all, _, err := s.itemsOf(ctx, c.Bot, handed.Product)
		if err != nil {
			return nil, err
		}
		for _, id := range handed.SubItems[max(len(handed.SubItems)-len(a.Next), 0):] {
			if at := slices.IndexFunc(all, func(i Item) bool { return i.ID == id }); at >= 0 {
				answer.Went = append(answer.Went, went{Item: id, Process: all[at].Process})
			}
		}
	}
	return answer, nil
}

// finishItem finishes as the bot that called.
func (s *service) finishItem(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	finished, err := s.board.Finish(ctx, c.Bot, a.ID)
	if err != nil {
		return nil, err
	}
	return itemOf(finished), nil
}
