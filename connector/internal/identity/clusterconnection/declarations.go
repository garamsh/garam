package clusterconnection

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	declarationsPath = prefix + "/clusters/self/declarations"
	// maxPage bounds a page of declarations read.
	maxPage = 16 << 20
)

var _ declaration.Feed = (*Client)(nil)

// Declarations reads one page of the record's declarations (DECL-1 to
// DECL-6).
func (c *Client) Declarations(ctx context.Context, bearer, after string,
	wait time.Duration) (declaration.Page, error) {
	query := url.Values{"wait": {strconv.Itoa(int(wait / time.Second))}}
	if after != "" {
		query.Set("after", after)
	}
	// The request outlives the hold it asks for.
	ctx, cancel := context.WithTimeout(ctx, wait+requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.cfg.BaseURL+declarationsPath+"?"+query.Encode(), nil)
	if err != nil {
		return declaration.Page{}, errorx.Wrap(err, "build a request",
			errorx.KindInternal)
	}
	request.Header.Set("Authorization", "Bearer "+bearer)
	response, body, err := c.read(c.held, request, maxPage)
	if err != nil {
		return declaration.Page{}, err
	}
	if response.StatusCode == http.StatusGone {
		return declaration.Page{}, declaration.ErrCursorExpired
	}
	if err := statusError(response); err != nil {
		return declaration.Page{}, err
	}
	var answered struct {
		Cursor  string `json:"cursor"`
		More    bool   `json:"more"`
		Changes []struct {
			Op         declaration.Op  `json:"op"`
			ID         string          `json:"id"`
			Generation int64           `json:"generation"`
			Object     json.RawMessage `json:"object"`
		} `json:"changes"`
	}
	if json.Unmarshal(body, &answered) != nil || answered.Cursor == "" {
		return declaration.Page{}, errorx.Wrap(identity.ErrUnanswered,
			"the declarations answer does not parse")
	}
	page := declaration.Page{Cursor: answered.Cursor, More: answered.More}
	for _, change := range answered.Changes {
		page.Changes = append(page.Changes, declaration.Change{
			Op: change.Op, ID: change.ID, Generation: change.Generation,
			Object: change.Object})
	}
	return page, nil
}
