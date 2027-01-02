package bottool

import (
	"cmp"
	"context"
	"encoding/json"
)

// ListAppConnections is the tool that lists the organization's app
// connections a registered bot may use through the PC's egress gateway
// (ADR-0346 decision 5).
const ListAppConnections = "list_app_connections"

var appConnectionTools = [...]Tool{
	{
		Name: ListAppConnections,
		Description: "List your organization's app connections that you may use, each with the hosts it goes to and " +
			"its standIn. Send a request to one of those hosts with the standIn as the whole value of the header " +
			"the app reads its token from, such as Authorization; the PC's gateway puts the connection's short-lived " +
			"token there, and you never see it. The organization decides each request, so one may still be refused.",
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
	},
}

// AppConnection is one app connection bound to a registered bot: its
// name, the hosts the gateway puts its token in for, and the stand-in
// the bot writes in the token's place.
type AppConnection struct {
	Name    string   `json:"name"`
	Hosts   []string `json:"hosts"`
	StandIn string   `json:"standIn"`
}

// AppConnections answers the app connections bound to a bot now.
type AppConnections interface {
	For(ctx context.Context, bot string) ([]AppConnection, error)
}

// WithAppConnections serves list_app_connections through a. Without it,
// a bot is answered none.
func WithAppConnections(a AppConnections) Option {
	return func(s *service) { s.apps = a }
}

func (s *service) listAppConnections(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	apps := []AppConnection{}
	// A chat's side Bot is given none of its bot's connections, so it is
	// told of none it cannot use.
	if s.apps != nil && cmp.Or(c.As, c.Bot) == c.Bot {
		bound, err := s.apps.For(ctx, c.Bot)
		if err != nil {
			return nil, err
		}
		apps = append(apps, bound...)
	}
	return map[string][]AppConnection{"connections": apps}, nil
}
