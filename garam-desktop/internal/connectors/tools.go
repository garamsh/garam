package connectors

import (
	"context"
	"encoding/json"
)

func (s *service) Tools(ctx context.Context, id string) ([]Tool, error) {
	c, token, err := s.server(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.client.Tools(ctx, c.ServerURL, token)
}

func (s *service) Call(ctx context.Context, id string, call Call) (Answer, error) {
	if len(call.Arguments) > 0 {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(call.Arguments, &object); err != nil || object == nil {
			return Answer{}, ErrArguments
		}
	}
	c, token, err := s.server(ctx, id)
	if err != nil {
		return Answer{}, err
	}
	return s.client.Call(ctx, c.ServerURL, token, call)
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
