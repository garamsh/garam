package bottool_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/order"
)

// orders records who placed and read what, and answers the order o1 of
// mira alone.
type orders struct {
	placed []string
}

func (o *orders) Place(_ context.Context, orderer, productID string, d order.Draft) (order.Order, error) {
	o.placed = append(o.placed, orderer+"/"+productID+"/"+d.Title+"/"+d.Request)
	return order.Order{ID: "o1", Product: productID, Title: d.Title, State: order.StateOpen}, nil
}

func (o *orders) Orders(_ context.Context, orderer string) ([]order.Order, error) {
	if orderer != "mira" {
		return []order.Order{}, nil
	}
	return []order.Order{{ID: "o1", Product: "launch", Title: "Kit", Request: "a long request", State: order.StateOpen}}, nil
}

func (o *orders) Order(_ context.Context, orderer, id string) (order.Order, error) {
	if orderer != "mira" || id != "o1" {
		return order.Order{}, order.ErrUnknown
	}
	return order.Order{ID: "o1", Product: "launch", Title: "Kit", State: order.StateDelivered, Result: "done"}, nil
}

func tools(o *orders) bottool.Service {
	return bottool.NewService(&messages{}, participants{}, newDocuments(), newProducts(), o, &servers{}, nil, never)
}

func TestCall_PlacesAnOrderAsTheCallingBot(t *testing.T) {
	o := &orders{}
	answer := tools(o).Call(t.Context(), bottool.Call{
		Bot: "mira", Name: bottool.PlaceOrder,
		Arguments: json.RawMessage(`{"product":"launch","title":"Kit","request":"Make a kit"}`),
	})

	require.False(t, answer.Failed, answer.Text)
	assert.Equal(t, []string{"mira/launch/Kit/Make a kit"}, o.placed, "the orderer is the calling bot, never an argument")
	assert.JSONEq(t, `{"id":"o1","product":"launch","title":"Kit","state":"open","placedAt":"0001-01-01T00:00:00Z"}`,
		string(answer.Structured))
	answer = tools(o).Call(t.Context(), bottool.Call{
		Bot: "mira", Name: bottool.PlaceOrder,
		Arguments: json.RawMessage(`{"product":"launch","title":"Kit","request":"x","orderer":"noor"}`),
	})
	assert.True(t, answer.Failed, "an orderer cannot be named")
}

func TestCall_ListsAndReadsOnlyTheCallingBotsOrders(t *testing.T) {
	o := &orders{}
	answer := tools(o).Call(t.Context(), bottool.Call{Bot: "kai", Name: bottool.ListOrders, Arguments: json.RawMessage(`{}`)})
	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"orders":[]}`, string(answer.Structured), "mira's orders are not kai's")

	answer = tools(o).Call(t.Context(), bottool.Call{Bot: "mira", Name: bottool.ListOrders, Arguments: json.RawMessage(`{}`)})
	require.False(t, answer.Failed, answer.Text)
	assert.NotContains(t, answer.Text, "a long request", "a list leaves the request out")

	answer = tools(o).Call(t.Context(), bottool.Call{Bot: "mira", Name: bottool.ReadOrder, Arguments: json.RawMessage(`{"id":"o1"}`)})
	require.False(t, answer.Failed, answer.Text)
	assert.Contains(t, answer.Text, `"result":"done"`)
	answer = tools(o).Call(t.Context(), bottool.Call{Bot: "kai", Name: bottool.ReadOrder, Arguments: json.RawMessage(`{"id":"o1"}`)})
	assert.True(t, answer.Failed, "another bot's order is none")
}
