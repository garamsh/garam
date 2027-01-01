package connectors

import (
	"context"
	"crypto/rand"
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
	return s.add(ctx, c.Name, c.ServerURL, "", Tokens{Access: Token(strings.TrimSpace(c.Token))})
}

// add keeps a connector of provider, empty for one added by hand, under
// the first identifier made from name that no other holds, with tokens.
func (s *service) add(ctx context.Context, name, rawURL, provider string, tokens Tokens) (Connector, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Connector{}, ErrNoName
	}
	server, err := serverURL(rawURL, tokens.Access != "")
	if err != nil {
		return Connector{}, err
	}
	if err := s.keyring.Available(ctx); err != nil {
		return Connector{}, err
	}
	base := participant.Slug(name, "connector")
	for n := 1; n <= suffixes; n++ {
		k := Connector{
			ID: participant.Suffixed(base, n), Name: name, ServerURL: server, Provider: provider, Bots: []string{},
			Connected: rand.Text(),
		}
		if tokens.Access != "" {
			k.KeyringRef = refPrefix + k.ID
		}
		err := s.repository.Add(ctx, k)
		if errors.Is(err, ErrTaken) {
			continue
		}
		if err != nil {
			return Connector{}, err
		}
		if err := s.settle(ctx, k, tokens); err != nil {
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
// it, then keeps tokens, where there are any, in the keyring.
func (s *service) settle(ctx context.Context, k Connector, tokens Tokens) error {
	if err := s.forget(ctx, k.ID); err != nil {
		return err
	}
	if tokens.Access == "" {
		return nil
	}
	return s.keep(ctx, k, tokens)
}

// keep puts tokens in the keyring under k's references, in place of
// what they held. The refresh token goes first: a provider may end the
// old one as it gives the new, so a keeping that stops part way leaves
// the one the next renewal can use. A connector of a provider whose
// tokens now do not expire keeps no refresh token.
func (s *service) keep(ctx context.Context, k Connector, tokens Tokens) error {
	set := func(ref, value string) error {
		if err := s.keyring.Set(ctx, ref, value); err != nil {
			return redact(err, tokens)
		}
		return nil
	}
	if k.Provider != "" && tokens.Client != "" {
		if err := set(clientRef(k), tokens.Client); err != nil {
			return err
		}
	}
	if k.Provider != "" && tokens.Refresh != "" {
		if err := set(refreshRef(k), string(tokens.Refresh)); err != nil {
			return err
		}
	}
	if err := set(k.KeyringRef, string(tokens.Access)); err != nil {
		return err
	}
	if k.Provider != "" && tokens.Refresh == "" {
		return s.keyring.Delete(ctx, refreshRef(k))
	}
	return nil
}

// refreshRef is the keyring reference of a connector's refresh token.
func refreshRef(k Connector) string { return k.KeyringRef + "/refresh" }

// clientRef is the keyring reference of the client registered for a
// connector's sign-in.
func clientRef(k Connector) string { return k.KeyringRef + "/client" }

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
		asking, err := s.grants.Asking(ctx, permission.ActionToolCall, c.ID)
		if err != nil {
			return nil, err
		}
		if len(asking) > 0 {
			kept[i].Asking = asking
		}
		off, err := s.repository.KeptFromWorkers(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		if len(off) > 0 {
			kept[i].KeptFromWorkers = off
		}
		for _, bot := range kept[i].Bots {
			answer, err := s.grants.Check(ctx, bot, permission.ActionToolCall, c.ID, permission.About{})
			if err != nil {
				return nil, err
			}
			if answer == permission.AnswerDeny {
				kept[i].Blocked = append(kept[i].Blocked, bot)
			}
		}
	}
	return kept, nil
}

// Remove deletes the keyring entry, then the grant requests and the
// grants, then the connector, so a removal that stops part way is
// finished by removing again.
func (s *service) Remove(ctx context.Context, id string) error {
	// A renewal under way would put tokens back after they are deleted.
	s.refreshing.Lock()
	defer s.refreshing.Unlock()
	c, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if c.KeyringRef != "" {
		if err := s.keyring.Delete(ctx, c.KeyringRef); err != nil {
			return err
		}
	}
	if c.KeyringRef != "" && c.Provider != "" {
		if err := s.keyring.Delete(ctx, refreshRef(c)); err != nil {
			return err
		}
		if err := s.keyring.Delete(ctx, clientRef(c)); err != nil {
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

// redact answers err with no trace of tokens, so a keyring error that
// echoed one does not carry it on.
func redact(err error, tokens Tokens) error {
	text := err.Error()
	for _, t := range []Token{tokens.Access, tokens.Refresh} {
		if t != "" {
			text = strings.ReplaceAll(text, string(t), "[token]")
		}
	}
	if text == err.Error() {
		return err
	}
	return errorx.New(errorx.KindOf(err), text)
}
