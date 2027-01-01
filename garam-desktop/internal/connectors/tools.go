package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

func (s *service) Tools(ctx context.Context, id string) ([]Tool, error) {
	var tools []Tool
	err := s.withToken(ctx, id, func(c Connector, token Token) (err error) {
		tools, err = s.client.Tools(ctx, c.ServerURL, token)
		if _, listed := s.provider(c.Provider); !listed {
			for i := range tools {
				tools[i].ReadOnly = false
			}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return tools, nil
}

func (s *service) Call(ctx context.Context, id string, call Call) (Answer, error) {
	if len(call.Arguments) > 0 {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(call.Arguments, &object); err != nil || object == nil {
			return Answer{}, errors.Join(ErrNotSent, ErrArguments)
		}
	}
	var answer Answer
	// A refused token is renewed and the call made again only where no
	// tool can have run: what may have is kept from withToken in ran.
	var ran error
	// handed is what the client answered last, nil before it was asked.
	var handed error
	asked := false
	err := s.withToken(ctx, id, func(c Connector, token Token) (err error) {
		if call.Shown != nil && *call.Shown != (Shown{ServerURL: c.ServerURL, Connected: c.Connected}) {
			return ErrChangedSince
		}
		answer, err = s.client.Call(ctx, c.ServerURL, token, call)
		asked, handed = true, err
		if errors.Is(err, ErrSignInAgain) && !errors.Is(err, ErrNotSent) {
			ran = err
			return nil
		}
		return err
	})
	if ran != nil {
		return answer, ran
	}
	// A failure before the client was asked, or in renewing the token it
	// refused, handed nothing over.
	if err != nil && (!asked || errors.Is(handed, ErrNotSent)) && !errors.Is(err, ErrNotSent) {
		err = errors.Join(ErrNotSent, err)
	}
	return answer, err
}

// WithToken implements Service.
func (s *service) WithToken(ctx context.Context, id string, call func(Token) error) error {
	return s.withToken(ctx, id, func(_ Connector, token Token) error { return call(token) })
}

// withToken makes call with the connector id and its token, read from
// the keyring now. Where its server refuses the token of a provider's
// connector, the token is refreshed and call made once again.
func (s *service) withToken(ctx context.Context, id string, call func(Connector, Token) error) error {
	c, token, err := s.server(ctx, id)
	if err != nil {
		return err
	}
	err = call(c, token)
	if c.Provider == "" || !errors.Is(err, ErrSignInAgain) {
		return err
	}
	if token, err = s.refresh(ctx, c, token); err != nil {
		return err
	}
	return call(c, token)
}

// server answers the connector id and its token, read from the keyring
// now, or empty where it has none.
func (s *service) server(ctx context.Context, id string) (Connector, Token, error) {
	c, err := s.repository.Get(ctx, id)
	if err != nil {
		return Connector{}, "", err
	}
	if c.KeyringRef == "" {
		return c, "", nil
	}
	token, err := s.keyring.Get(ctx, c.KeyringRef)
	if err != nil {
		return Connector{}, "", err
	}
	return c, token, nil
}

// refreshWait bounds a token's renewal, which outlives a cancelled call.
const refreshWait = 10 * time.Second

// refresh answers a token for c in place of refused, which its server
// refused: one another call refreshed meanwhile, or else one its
// provider issues for its refresh token. A connector with no refresh
// token, or one its provider no longer accepts, needs signing in again.
func (s *service) refresh(ctx context.Context, c Connector, refused Token) (Token, error) {
	s.refreshing.Lock()
	defer s.refreshing.Unlock()
	// Read again under the lock: the connector may have gone, or been
	// signed in to another account, since refused was read.
	kept, err := s.repository.Get(ctx, c.ID)
	if err != nil {
		return "", err
	}
	if kept.Connected != c.Connected {
		return "", ErrChangedSince
	}
	now, err := s.keyring.Get(ctx, c.KeyringRef)
	if err != nil {
		return "", err
	}
	if now != refused {
		return now, nil
	}
	p, ok := s.provider(c.Provider)
	if !ok {
		return "", ErrSignInAgain
	}
	refresh, err := s.keyring.Get(ctx, refreshRef(c))
	if err != nil {
		return "", err
	}
	// A sign-in by a code registered a client of its own, which the
	// refresh token was issued to.
	if p.DeviceURL == "" {
		client, err := s.keyring.Get(ctx, clientRef(c))
		if err != nil {
			return "", err
		}
		p.ClientID = string(client)
	}
	// A provider may end the old refresh token as it gives a new one, so
	// from here the app's closing cuts off neither the answer nor the
	// keeping of it.
	asking, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshWait)
	defer cancel()
	tokens, err := s.authorizer.Refresh(asking, p, refresh)
	if err != nil {
		return "", err
	}
	// RFC 6749 §6 lets an answer name no new refresh token, and the old
	// one then holds.
	if p.DeviceURL == "" && tokens.Refresh == "" {
		tokens.Refresh = refresh
	}
	// The registered client is the one already kept.
	tokens.Client = ""
	// Its own time, so that a slow answer leaves some to keep it in.
	keeping, stop := context.WithTimeout(context.WithoutCancel(ctx), refreshWait)
	defer stop()
	if err := s.keep(keeping, c, tokens); err != nil {
		return "", err
	}
	return tokens.Access, nil
}
