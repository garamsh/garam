package runstate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// maxAnswer bounds garam's answer.
const maxAnswer = 4 << 10

// HTTPGaram asks garam's getBotRunState at BaseURL, with Client carrying the cluster's own token.
type HTTPGaram struct {
	BaseURL string
	Client  *http.Client
}

var _ Garam = HTTPGaram{}

// Stands implements Garam. A refusal of garam's own says that the run does not stand, as garam knows none of the bot's
// by that name there. Any other answer says nothing, as one of a garam too busy to say or of a proxy before it does.
func (g HTTPGaram) Stands(ctx context.Context, bot, run string) (bool, error) {
	at := strings.TrimSuffix(g.BaseURL, "/") + "/bots/" + url.PathEscape(bot) + "/runs/" + url.PathEscape(run)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return false, fmt.Errorf("build the request: %w", err)
	}
	response, err := g.Client.Do(request)
	if err != nil {
		return false, fmt.Errorf("ask garam: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound:
		var refusal struct{ Kind, Message string }
		if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&refusal); err != nil || refusal.Kind == "" || refusal.Message == "" {
			return false, fmt.Errorf("something before garam answered %d", response.StatusCode)
		}
		return false, nil
	default:
		return false, fmt.Errorf("garam answered %d", response.StatusCode)
	}
	var state struct {
		Stands *bool `json:"stands"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&state); err != nil || state.Stands == nil {
		return false, fmt.Errorf("garam's answer says nothing of the run")
	}

	return *state.Stands, nil
}
