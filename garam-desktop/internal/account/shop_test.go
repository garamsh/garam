package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// shopAPI is the platform's Store and product routes as far as the
// desktop reaches them (ADR-0266, ADR-0267): each route answers the
// JSON registered for "METHOD path", and the requests are kept.
type shopAPI struct {
	issuer   issuerOnce
	mu       sync.Mutex
	answers  map[string]any
	statuses map[string]int
	seen     []string
	// slow is how long a route takes to answer.
	slow map[string]time.Duration
}

func (s *shopAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	w.Header().Set("Content-Type", "application/json")
	if issuertest.Handles(path) {
		s.issuer.get().ServeHTTP(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	key := r.Method + " " + path
	s.mu.Lock()
	s.seen = append(s.seen, key+" "+string(body))
	status := s.statuses[key]
	answer, ok := s.answers[key]
	s.mu.Unlock()
	time.Sleep(s.slow[key])
	w.Header().Set("Content-Type", "application/json")
	if status != 0 {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "refused", "detail": "refused here"})
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "not_found", "detail": "no such route"})
		return
	}
	if r.Method == http.MethodDelete && answer == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if raw, isRaw := answer.([]byte); isRaw {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(raw)
		return
	}
	if r.Method == http.MethodPost && (strings.HasSuffix(path, "/orders") || strings.HasSuffix(path, "/messages") || strings.HasSuffix(path, "/files")) {
		w.WriteHeader(http.StatusCreated)
	}
	_ = json.NewEncoder(w).Encode(answer)
}

func (s *shopAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	c := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	signIn(t, c, srv)
	return c
}

func (s *shopAPI) saw(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.seen {
		if strings.HasPrefix(one, key) {
			return true
		}
	}
	return false
}

const placedAt = "2026-12-13T00:00:00Z"

var storeProduct = map[string]any{
	"id": "p-1", "org": "acme", "orgName": "Acme", "name": "Mug", "title": "Hand-made mug",
	"summary": "A mug", "introduction": "Thrown by hand.", "hasImage": true, "kind": "design", "durationHours": 48, "createdAt": placedAt,
}

var anOrder = map[string]any{
	"id": "o-1", "product": "p-1", "productName": "Mug", "maker": "acme", "placedBy": "grn:root/iam/user/sam",
	"for": "me", "forSubject": "", "title": "Two mugs", "request": "Blue", "state": "delivered",
	"result": "Shipped", "turn": "none", "placedAt": placedAt, "deliveredAt": "2026-12-14T00:00:00Z",
}

func TestStoreProducts_ListsAndSearches(t *testing.T) {
	api := &shopAPI{answers: map[string]any{"GET /v1/store/products": map[string]any{"products": []any{storeProduct}}}}
	c := api.client(t)

	got, err := c.StoreProducts(t.Context(), "mug", "design")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "Hand-made mug", got[0].Title)
	assert.Equal(t, "Acme", got[0].OrgName)
	assert.True(t, got[0].HasImage)
	assert.Equal(t, "design", got[0].Kind)
	assert.Equal(t, 48, got[0].DurationHours)
	assert.True(t, api.saw("GET /v1/store/products"), "the kind is asked for")
}

func TestStoreProduct_ReadsHowItIsMadeAndWhoMakesIt(t *testing.T) {
	made := map[string]any{}
	for k, v := range storeProduct {
		made[k] = v
	}
	made["chain"] = []any{map[string]any{"id": "pr-1", "name": "Sketch", "next": []any{"pr-2"}}, map[string]any{"id": "pr-2", "name": "Glaze", "next": []any{}}}
	made["maker"] = map[string]any{"products": 3, "people": 4, "bots": 2}
	api := &shopAPI{answers: map[string]any{"GET /v1/store/products/p-1": made}}
	c := api.client(t)

	got, err := c.StoreProduct(t.Context(), "p-1")

	require.NoError(t, err)
	require.Len(t, got.Chain, 2)
	assert.Equal(t, "Sketch", got.Chain[0].Name)
	assert.Equal(t, []string{"pr-2"}, got.Chain[0].Next)
	require.NotNil(t, got.Maker)
	assert.Equal(t, account.MakerCounts{Products: 3, People: 4, Bots: 2}, *got.Maker)
}

func TestPlaceOrder_UploadsTheDocumentsAndAttachesThem(t *testing.T) {
	api := &shopAPI{answers: map[string]any{
		"POST /v1/store/files":               map[string]any{"id": "f-1", "name": "brief.txt", "mediaType": "text/plain", "size": 5, "role": "attachment", "createdAt": placedAt},
		"POST /v1/store/products/p-1/orders": anOrder,
	}}
	c := api.client(t)

	_, err := c.PlaceOrder(t.Context(), "p-1", account.OrderDraft{
		Title: "Two mugs", For: "me", Files: []account.FileUpload{{Name: "brief.txt", Data: []byte("hello")}},
	})

	require.NoError(t, err)
	assert.True(t, api.saw("POST /v1/store/files hello"), "the bytes go up as they are")
	assert.True(t, api.saw(`POST /v1/store/products/p-1/orders {"files":["f-1"],"for":"me","title":"Two mugs"}`))
}

func TestPlaceOrder_SaysAnUploadTheStoreRefusesAndPlacesNothing(t *testing.T) {
	api := &shopAPI{statuses: map[string]int{"POST /v1/store/files": http.StatusBadRequest}}
	c := api.client(t)

	_, err := c.PlaceOrder(t.Context(), "p-1", account.OrderDraft{
		Title: "Two mugs", For: "me", Files: []account.FileUpload{{Name: "brief.txt", Data: []byte("hello")}},
	})

	require.Error(t, err)
	assert.False(t, api.saw("POST /v1/store/products/p-1/orders"))
}

func TestPlaceOrder_DoesNotSendAgainADocumentThatWentUp(t *testing.T) {
	uploaded := map[string]any{"id": "f-1", "name": "brief.txt", "mediaType": "text/plain", "size": 5, "role": "attachment", "createdAt": placedAt}
	api := &shopAPI{
		answers:  map[string]any{"POST /v1/store/files": uploaded, "POST /v1/store/products/p-1/orders": anOrder},
		statuses: map[string]int{"POST /v1/store/products/p-1/orders": http.StatusServiceUnavailable},
	}
	c := api.client(t)
	draft := account.OrderDraft{Title: "Two mugs", For: "me", Files: []account.FileUpload{{Name: "brief.txt", Data: []byte("hello")}}}
	_, err := c.PlaceOrder(t.Context(), "p-1", draft)
	require.Error(t, err)
	api.mu.Lock()
	delete(api.statuses, "POST /v1/store/products/p-1/orders")
	api.seen = nil
	api.mu.Unlock()

	_, err = c.PlaceOrder(t.Context(), "p-1", draft)

	require.NoError(t, err)
	assert.False(t, api.saw("POST /v1/store/files"))
	assert.True(t, api.saw(`POST /v1/store/products/p-1/orders {"files":["f-1"],`))
}

func TestPlaceOrder_UploadsAfreshAfterARefusal(t *testing.T) {
	uploaded := map[string]any{"id": "f-1", "name": "brief.txt", "mediaType": "text/plain", "size": 5, "role": "attachment", "createdAt": placedAt}
	api := &shopAPI{
		answers:  map[string]any{"POST /v1/store/files": uploaded},
		statuses: map[string]int{"POST /v1/store/products/p-1/orders": http.StatusBadRequest},
	}
	c := api.client(t)
	draft := account.OrderDraft{Title: "Two mugs", For: "me", Files: []account.FileUpload{{Name: "brief.txt", Data: []byte("hello")}}}
	_, err := c.PlaceOrder(t.Context(), "p-1", draft)
	require.Error(t, err)
	api.mu.Lock()
	api.seen = nil
	api.mu.Unlock()

	_, err = c.PlaceOrder(t.Context(), "p-1", draft)

	require.Error(t, err)
	assert.True(t, api.saw("POST /v1/store/files hello"))
}

func TestPlaceOrder_GivesAnUploadLongerThanACall(t *testing.T) {
	api := &shopAPI{answers: map[string]any{
		"POST /v1/store/files":               map[string]any{"id": "f-1", "name": "brief.txt", "mediaType": "text/plain", "size": 5, "role": "attachment", "createdAt": placedAt},
		"POST /v1/store/products/p-1/orders": anOrder,
	}}
	api.slow = map[string]time.Duration{"POST /v1/store/files": 700 * time.Millisecond}
	c := api.client(t)
	account.SetCallLimit(c, 500*time.Millisecond)

	_, err := c.PlaceOrder(t.Context(), "p-1", account.OrderDraft{
		Title: "Two mugs", For: "me", Files: []account.FileUpload{{Name: "brief.txt", Data: []byte("hello")}},
	})

	require.NoError(t, err)
}

func TestMyOrderFile_ReadsTheBytes(t *testing.T) {
	api := &shopAPI{answers: map[string]any{"GET /v1/store/orders/o-1/files/f-1": []byte{1, 2, 3}}}
	c := api.client(t)

	got, err := c.MyOrderFile(t.Context(), "o-1", "f-1")

	require.NoError(t, err)
	assert.Equal(t, []byte{1, 2, 3}, got.Data)
	assert.NotEmpty(t, got.MediaType)
}

func TestMyOrderFile_SaysTheRefusal(t *testing.T) {
	api := &shopAPI{statuses: map[string]int{"GET /v1/store/orders/o-1/files/f-1": http.StatusForbidden}}
	c := api.client(t)

	_, err := c.MyOrderFile(t.Context(), "o-1", "f-1")

	require.Error(t, err)
}

func TestResultFiles_AreHandedOverReadAndTakenBack(t *testing.T) {
	file := map[string]any{"id": "f-9", "name": "mug.png", "mediaType": "image/png", "size": 3, "role": "result", "createdAt": placedAt}
	api := &shopAPI{answers: map[string]any{
		"POST /v1/orgs/acme/product-orders/o-1/files":       file,
		"GET /v1/orgs/acme/product-orders/o-1/files/f-9":    []byte{1, 2, 3},
		"DELETE /v1/orgs/acme/product-orders/o-1/files/f-9": nil,
	}, statuses: map[string]int{}}
	c := api.client(t)

	added, err := c.AddOrderResult(t.Context(), "acme", "o-1", account.FileUpload{Name: "mug.png", Data: []byte{1, 2, 3}})
	require.NoError(t, err)
	assert.Equal(t, "f-9", added.ID)
	assert.Equal(t, "result", added.Role)
	read, err := c.ReceivedOrderFile(t.Context(), "acme", "o-1", "f-9")
	require.NoError(t, err)
	assert.Equal(t, []byte{1, 2, 3}, read.Data)
	require.NoError(t, c.RemoveOrderResult(t.Context(), "acme", "o-1", "f-9"))
}

func TestStoreCover_IsADataURL(t *testing.T) {
	api := &shopAPI{answers: map[string]any{"GET /v1/store/products/p-1/image": []byte{1, 2, 3}}}
	c := api.client(t)

	got, err := c.StoreCover(t.Context(), "p-1")

	require.NoError(t, err)
	assert.Equal(t, "data:image/png;base64,AQID", got)
}

func TestStoreCover_IsEmptyWhereTheProductHasNone(t *testing.T) {
	api := &shopAPI{statuses: map[string]int{"GET /v1/store/products/p-1/image": http.StatusNotFound}}
	c := api.client(t)

	got, err := c.StoreCover(t.Context(), "p-1")

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestPlaceOrder_SendsTheNameItIsPlacedIn(t *testing.T) {
	api := &shopAPI{answers: map[string]any{"POST /v1/store/products/p-1/orders": anOrder}}
	c := api.client(t)

	got, err := c.PlaceOrder(t.Context(), "p-1", account.OrderDraft{Title: "Two mugs", Request: "Blue", For: "organization", Subject: "acme"})

	require.NoError(t, err)
	assert.Equal(t, "o-1", got.ID)
	assert.True(t, api.saw(`POST /v1/store/products/p-1/orders {"for":"organization","request":"Blue","subject":"acme","title":"Two mugs"}`))
}

func TestPlaceOrder_LeavesTheSubjectOutForMe(t *testing.T) {
	api := &shopAPI{answers: map[string]any{"POST /v1/store/products/p-1/orders": anOrder}}
	c := api.client(t)

	_, err := c.PlaceOrder(t.Context(), "p-1", account.OrderDraft{Title: "Two mugs", For: "me", Subject: "stale"})

	require.NoError(t, err)
	assert.True(t, api.saw(`POST /v1/store/products/p-1/orders {"for":"me","title":"Two mugs"}`))
}

func TestPlaceOrder_SaysTheRefusal(t *testing.T) {
	api := &shopAPI{statuses: map[string]int{"POST /v1/store/products/p-1/orders": http.StatusForbidden}}
	c := api.client(t)

	_, err := c.PlaceOrder(t.Context(), "p-1", account.OrderDraft{Title: "x", For: "organization", Subject: "acme"})

	require.Error(t, err)
	assert.Equal(t, errorx.KindPermissionDenied, errorx.KindOf(err))
	assert.Contains(t, err.Error(), "refused here")
}

func TestMyOrder_ReadsStepsAndConversation(t *testing.T) {
	api := &shopAPI{answers: map[string]any{"GET /v1/store/orders/o-1": map[string]any{
		"order":    anOrder,
		"steps":    []any{map[string]any{"process": "Design", "at": placedAt}},
		"messages": []any{map[string]any{"id": "m-1", "author": "grn:root/iam/user/sam", "side": "orderer", "kind": "change", "body": "Greener", "at": placedAt}},
	}}}
	c := api.client(t)

	got, err := c.MyOrder(t.Context(), "o-1")

	require.NoError(t, err)
	assert.Equal(t, "delivered", got.Order.State)
	require.NotNil(t, got.Order.DeliveredAt)
	assert.Equal(t, []account.OrderStep{{Process: "Design", At: got.Steps[0].At}}, got.Steps)
	assert.Equal(t, "change", got.Messages[0].Kind)
	assert.Equal(t, "orderer", got.Messages[0].Side)
}

func TestMyOrders_AndTheOrdererWrites(t *testing.T) {
	api := &shopAPI{answers: map[string]any{
		"GET /v1/store/orders":                 map[string]any{"orders": []any{anOrder}},
		"POST /v1/store/orders/o-1/messages":   map[string]any{"id": "m-1", "author": "a", "side": "orderer", "kind": "message", "body": "hi", "at": placedAt},
		"POST /v1/store/orders/o-1/changes":    anOrder,
		"POST /v1/store/orders/o-1/withdrawal": anOrder,
	}}
	c := api.client(t)

	list, err := c.MyOrders(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NoError(t, c.SayToMaker(t.Context(), "o-1", "hi"))
	require.NoError(t, c.AskChanges(t.Context(), "o-1", "greener"))
	require.NoError(t, c.Withdraw(t.Context(), "o-1"))

	assert.True(t, api.saw(`POST /v1/store/orders/o-1/messages {"body":"hi"}`))
	assert.True(t, api.saw(`POST /v1/store/orders/o-1/changes {"body":"greener"}`))
	assert.True(t, api.saw(`POST /v1/store/orders/o-1/withdrawal`))
}

func TestOrderingNames_AreTheOrganizationsAndBotsThePersonMayOrderIn(t *testing.T) {
	api := &shopAPI{answers: map[string]any{
		"GET /v1/me":                           map[string]any{"grn": "grn:root/iam/user/sam", "nickname": "sam"},
		"GET /v1/orgs":                         map[string]any{"organizations": []any{map[string]any{"grn": "grn:root/iam/org/acme", "name": "Acme", "role": "owner"}}},
		"POST /v1/orgs/acme/permission-checks": map[string]any{"results": []any{map[string]any{"action": "iam:product.order", "decision": "allow"}}},
		"GET /v1/orgs/acme/registered-bots": map[string]any{"bots": []any{
			map[string]any{"grn": "grn:root/iam/org/acme/bot/desk", "name": "Desk", "state": "active", "startedBy": "owner",
				"owner": map[string]any{"grn": "grn:root/iam/user/sam", "name": "sam"}, "createdAt": placedAt},
			map[string]any{"grn": "grn:root/iam/org/acme/bot/other", "name": "Other", "state": "active", "startedBy": "owner",
				"owner": map[string]any{"grn": "grn:root/iam/user/kim", "name": "kim"}, "createdAt": placedAt},
			map[string]any{"grn": "grn:root/iam/org/acme/bot/old", "name": "Old", "state": "ended", "startedBy": "owner",
				"owner": map[string]any{"grn": "grn:root/iam/user/sam", "name": "sam"}, "createdAt": placedAt},
		}},
	}}
	c := api.client(t)

	got, err := c.OrderingNames(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []account.OrderingName{
		{Kind: "organization", Subject: "acme", Name: "Acme"},
		{Kind: "bot", Subject: "grn:root/iam/org/acme/bot/desk", Name: "Desk · Acme"},
	}, got)
}

func TestOrderingNames_LeaveOutADeniedOrganizationAndAForeignBot(t *testing.T) {
	bot := func(org, name, owner string) map[string]any {
		return map[string]any{"grn": "grn:root/iam/org/" + org + "/bot/" + name, "name": name, "state": "active", "startedBy": "owner",
			"owner": map[string]any{"grn": "grn:root/iam/user/" + owner, "name": owner}, "createdAt": placedAt}
	}
	api := &shopAPI{answers: map[string]any{
		"GET /v1/me": map[string]any{"grn": "grn:root/iam/user/sam", "nickname": "sam"},
		"GET /v1/orgs": map[string]any{"organizations": []any{
			map[string]any{"grn": "grn:root/iam/org/acme", "name": "Acme", "role": "member"},
			map[string]any{"grn": "grn:root/iam/org/beta", "name": "Beta", "role": "member"},
		}},
		"POST /v1/orgs/acme/permission-checks": map[string]any{"results": []any{map[string]any{"action": "iam:product.order", "decision": "deny"}}},
		"POST /v1/orgs/beta/permission-checks": map[string]any{"results": []any{map[string]any{"action": "iam:product.order", "decision": "allow"}}},
		"GET /v1/orgs/acme/registered-bots":    map[string]any{"bots": []any{bot("acme", "theirs", "kim")}},
		"GET /v1/orgs/beta/registered-bots":    map[string]any{"bots": []any{bot("beta", "mine", "sam"), bot("beta", "theirs", "kim")}},
	}}
	c := api.client(t)

	got, err := c.OrderingNames(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []account.OrderingName{
		{Kind: "organization", Subject: "beta", Name: "Beta"},
		{Kind: "bot", Subject: "grn:root/iam/org/beta/bot/mine", Name: "mine · Beta"},
	}, got)
}

func TestOrderingNames_ASuspendedOrganizationIsLeftOutAndAFailedReadIsSaid(t *testing.T) {
	answers := func() map[string]any {
		return map[string]any{
			"GET /v1/me":                           map[string]any{"grn": "grn:root/iam/user/sam", "nickname": "sam"},
			"GET /v1/orgs":                         map[string]any{"organizations": []any{map[string]any{"grn": "grn:root/iam/org/acme", "name": "Acme", "role": "member"}}},
			"POST /v1/orgs/acme/permission-checks": map[string]any{"results": []any{map[string]any{"action": "iam:product.order", "decision": "allow"}}},
			"GET /v1/orgs/acme/registered-bots":    map[string]any{"bots": []any{}},
		}
	}

	denied := &shopAPI{answers: answers(), statuses: map[string]int{"GET /v1/orgs/acme/registered-bots": http.StatusForbidden}}
	got, err := denied.client(t).OrderingNames(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []account.OrderingName{{Kind: "organization", Subject: "acme", Name: "Acme"}}, got)

	broken := &shopAPI{answers: answers(), statuses: map[string]int{"POST /v1/orgs/acme/permission-checks": http.StatusServiceUnavailable}}
	_, err = broken.client(t).OrderingNames(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refused here")
}

func TestOrgProducts_BoardAndOrders(t *testing.T) {
	product := map[string]any{"id": "p-1", "org": "acme", "name": "Mug", "manager": "grn:root/iam/user/sam", "published": true,
		"processes": 1, "openItems": 1, "createdAt": placedAt,
		"promotion": map[string]any{"title": "T", "summary": "S", "introduction": "I", "hasImage": false}}
	api := &shopAPI{answers: map[string]any{
		"GET /v1/orgs/acme/products":                     map[string]any{"products": []any{product}},
		"GET /v1/orgs/acme/products/p-1/board":           map[string]any{"product": product, "processes": []any{map[string]any{"id": "pr-1", "product": "p-1", "name": "Design", "owner": "grn:root/iam/user/sam", "next": []any{}}}, "items": []any{map[string]any{"id": "i-1", "product": "p-1", "process": "pr-1", "title": "Sketch", "content": "", "state": "open", "subItems": []any{}, "changedAt": placedAt}}},
		"GET /v1/orgs/acme/products/p-1/orders":          map[string]any{"orders": []any{anOrder}},
		"GET /v1/orgs/acme/product-orders/o-1":           map[string]any{"order": anOrder, "steps": []any{}, "messages": []any{}},
		"POST /v1/orgs/acme/product-orders/o-1/messages": map[string]any{"id": "m-1", "author": "a", "side": "maker", "kind": "message", "body": "hi", "at": placedAt},
		"POST /v1/orgs/acme/product-items/i-1/finish":    map[string]any{"id": "i-1", "product": "p-1", "process": "pr-1", "title": "Sketch", "content": "", "state": "done", "subItems": []any{}, "changedAt": placedAt},
		"PUT /v1/orgs/acme/products/p-1/promotion":       product,
		"PUT /v1/orgs/acme/products/p-1/publication":     product,
	}}
	c := api.client(t)

	list, err := c.OrgProducts(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, "T", list[0].Promotion.Title)
	assert.True(t, list[0].Published)
	board, err := c.ProductBoard(t.Context(), "acme", "p-1")
	require.NoError(t, err)
	assert.Equal(t, "Design", board.Processes[0].Name)
	assert.Equal(t, "open", board.Items[0].State)
	received, err := c.ReceivedOrders(t.Context(), "acme", "p-1")
	require.NoError(t, err)
	assert.Equal(t, "o-1", received[0].ID)
	detail, err := c.ReceivedOrder(t.Context(), "acme", "o-1")
	require.NoError(t, err)
	assert.Equal(t, "Two mugs", detail.Order.Title)
	require.NoError(t, c.SayToOrderer(t.Context(), "acme", "o-1", "hi"))
	require.NoError(t, c.FinishItem(t.Context(), "acme", "i-1"))
	_, err = c.Promote(t.Context(), "acme", "p-1", account.Promotion{Title: "T", Summary: "S", Introduction: "I", Kind: "design", DurationHours: 24})
	require.NoError(t, err)
	_, err = c.Publish(t.Context(), "acme", "p-1", false)
	require.NoError(t, err)

	assert.True(t, api.saw(`PUT /v1/orgs/acme/products/p-1/promotion {"durationHours":24,"introduction":"I","kind":"design","summary":"S","title":"T"}`))
	assert.True(t, api.saw(`PUT /v1/orgs/acme/products/p-1/publication {"published":false}`))
}
