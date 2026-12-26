package bottasks

import (
	"context"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// contacts is whom one bot can write to in its organization (hubtool.Contacts). garam decides whom it shows.
type contacts struct{ as tasks }

var _ hubtool.Contacts = contacts{}

func (c contacts) read(ctx context.Context, route string, query url.Values, out any) error {
	path, err := c.as.path(route)
	if err != nil {
		return err
	}
	// Without it a bot at work is told as online.
	query.Set("states", "working")
	return c.as.send(ctx, call{
		method: http.MethodGet, path: path, query: query, scope: scopeContacts, by: garamItself, absent: hubtool.ErrNotAnswered,
	}, out)
}

// List implements hubtool.Contacts.
func (c contacts) List(ctx context.Context) (hubtool.ContactList, error) {
	var out hubtool.ContactList
	err := c.read(ctx, "/contacts", url.Values{}, &out)
	return out, err
}

// Find implements hubtool.Contacts.
func (c contacts) Find(ctx context.Context, s hubtool.ContactSearch) (hubtool.ContactsFound, error) {
	query := url.Values{}
	if len(s.Wordings) > 0 {
		query["q"] = s.Wordings
	}
	if s.Kind != "" {
		query.Set("kind", s.Kind)
	}
	if s.Team != "" {
		query.Set("team", s.Team)
	}
	var out hubtool.ContactsFound
	err := c.read(ctx, "/contacts/search", query, &out)
	return out, err
}
