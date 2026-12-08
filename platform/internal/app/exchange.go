package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/platform/internal/operator"
)

// ReasonClientRevoked is the reason an instance exchange's
// `invalid_client` carries where the assertion authenticated as a
// record garam no longer holds, or whose key garam withdrew
// (api/machine.yaml `OAuthError.reason`). It tells a registration a
// connector must replace from one it may retry: an untimely or
// replayed assertion, and a key garam does not hold, are
// `invalid_client` with no reason.
const ReasonClientRevoked = "client_revoked"

// ErrClientRevoked refuses an assertion whose signature verified
// against a key the record no longer holds live: the record is gone or
// its key was withdrawn, and re-connecting is the repair.
var ErrClientRevoked = errorx.NewWithReason(errorx.KindUnauthenticated,
	errorx.Reason{Code: ReasonClientRevoked}, "client authentication failed")

// ExchangeAssertion runs the operator's private_key_jwt profile over an
// instance's keys (ADR-0184 decision 5): the same parse, the same
// verification and the same bounds, against the record's own store.
func (s *service) ExchangeAssertion(ctx context.Context, source string, client grn.GRN, assertion string) (*Token, error) {
	if !s.cfg.TokenEndpoint.Configured() {
		return nil, operator.ErrAssertionProfileUnavailable
	}
	if err := s.perSource.Check(source); err != nil {
		return nil, err
	}
	if !IsInstanceGRN(client) {
		return nil, operator.ErrClientInvalid
	}
	parsed, err := operator.ParseClientAssertion(assertion)
	if err != nil {
		return nil, err
	}
	key, err := s.credentials.VerificationKey(ctx, client, parsed.KID())
	if errors.Is(err, operator.ErrClientInvalid) {
		// The key is not live. It may be withdrawn, or its record
		// gone, which a connector must tell from an assertion it may
		// retry.
		key, err = s.assertionKey(ctx, client, parsed.KID())
	}
	if err != nil {
		return nil, err
	}
	verified, err := parsed.Verify(key.Verifier(), client, s.cfg.TokenEndpoint)
	if err != nil {
		return nil, err
	}
	// The signature verified, so the assertion is this record's: a key
	// it no longer holds live is a record gone or withdrawn, which
	// re-connecting repairs and a retry does not.
	if key.State == KeyStateRevoked {
		return nil, ErrClientRevoked
	}
	// Counted once the key verified, so a stranger knowing the GRN
	// cannot spend the instance's budget.
	if err := s.perClient.Check(client.String()); err != nil {
		return nil, err
	}
	value, err := NewSecret(TokenPrefix)
	if err != nil {
		return nil, err
	}
	token := &Token{Value: value, Instance: client}
	if err := s.credentials.RecordAssertionToken(ctx, verified, token); err != nil {
		return nil, err
	}
	return token, nil
}

// assertionKey answers the key client held under kid, live or
// withdrawn, or operator.ErrClientInvalid where it holds none. A record
// garam no longer holds is ErrClientRevoked: the assertion can
// name a key, but there is no record to authenticate against.
func (s *service) assertionKey(ctx context.Context, client grn.GRN, kid string) (Key, error) {
	keys, err := s.credentials.ListKeys(ctx, client)
	if errors.Is(err, ErrInstanceNotFound) {
		return Key{}, ErrClientRevoked
	}
	if err != nil {
		return Key{}, err
	}
	for _, key := range keys {
		if key.KID == kid {
			return key, nil
		}
	}
	return Key{}, operator.ErrClientInvalid
}
