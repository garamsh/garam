package connectors

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// suffixes bounds the search for a free identifier.
const suffixes = 1000

// refPrefix starts the keyring reference of a connector's token.
const refPrefix = "connector/"

func (s *service) Add(ctx context.Context, c NewConnector) (Connector, error) {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return Connector{}, ErrNoName
	}
	token := strings.TrimSpace(c.Token)
	server, err := serverURL(c.ServerURL, token != "")
	if err != nil {
		return Connector{}, err
	}
	if err := s.keyring.Available(ctx); err != nil {
		return Connector{}, err
	}
	base := participant.Slug(name, "connector")
	for n := 1; n <= suffixes; n++ {
		k := Connector{ID: participant.Suffixed(base, n), Name: name, ServerURL: server, Bots: []string{}}
		if token != "" {
			k.KeyringRef = refPrefix + k.ID
		}
		err := s.repository.Add(ctx, k)
		if errors.Is(err, ErrTaken) {
			continue
		}
		if err != nil {
			return Connector{}, err
		}
		if err := s.settle(ctx, k, token); err != nil {
			if removeErr := s.repository.Remove(ctx, k.ID); removeErr != nil {
				return Connector{}, errors.Join(err, removeErr)
			}
			return Connector{}, err
		}
		return k, nil
	}
	return Connector{}, ErrTaken
}

// settle forgets what an earlier connector of k's identifier left on
// it, then keeps token, where there is one, in the keyring.
func (s *service) settle(ctx context.Context, k Connector, token string) error {
	if err := s.forget(ctx, k.ID); err != nil {
		return err
	}
	if token == "" {
		return nil
	}
	if err := s.keyring.Set(ctx, k.KeyringRef, token); err != nil {
		return redact(err, token)
	}
	return nil
}

// forget closes the open grant requests for the connector id, then
// takes back every grant of it: a request granted before the first
// step is taken back by the second, and one answered after it is no
// longer open.
func (s *service) forget(ctx context.Context, id string) error {
	if err := s.requests.DeclineAll(ctx, permission.ActionToolCall, id); err != nil {
		return err
	}
	return s.grants.RevokeAll(ctx, permission.ActionToolCall, id)
}

func (s *service) List(ctx context.Context) ([]Connector, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	for i, c := range kept {
		if kept[i].Bots, err = s.grants.Principals(ctx, permission.ActionToolCall, c.ID); err != nil {
			return nil, err
		}
	}
	return kept, nil
}

// Remove deletes the keyring entry, then the grant requests and the
// grants, then the connector, so a removal that stops part way is
// finished by removing again.
func (s *service) Remove(ctx context.Context, id string) error {
	c, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if c.KeyringRef != "" {
		if err := s.keyring.Delete(ctx, c.KeyringRef); err != nil {
			return err
		}
	}
	if err := s.forget(ctx, c.ID); err != nil {
		return err
	}
	return s.repository.Remove(ctx, c.ID)
}

// serverURL answers raw as an absolute http or https URL with a host
// and nothing that may be a secret, https where a token is to be sent
// to it.
func serverURL(raw string, token bool) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", ErrServerURL
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", ErrCredentialInURL
	}
	if token && u.Scheme != "https" {
		return "", ErrInsecure
	}
	return u.String(), nil
}

// redact answers err with no trace of token, so a keyring error that
// echoed it does not carry it on.
func redact(err error, token string) error {
	if !strings.Contains(err.Error(), token) {
		return err
	}
	return errorx.New(errorx.KindOf(err), strings.ReplaceAll(err.Error(), token, "[token]"))
}
