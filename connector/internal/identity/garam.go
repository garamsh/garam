package identity

import (
	"context"
	"crypto/rsa"
)

// Garam is interface 4 at garam, as far as the identity needs it. A
// 429 is a *ThrottledError, and no answer wraps ErrUnanswered.
type Garam interface {
	// Register presents token with key's public half (REG-1). Any
	// other refusal wraps ErrRefused.
	Register(ctx context.Context, token RegistrationToken,
		key *rsa.PublicKey) (Record, error)
	// Exchange answers an access token for signer (AUTH-1). A refused
	// key wraps ErrInvalidClient.
	Exchange(ctx context.Context, signer Signer) (Token, error)
	// Rotate sends one rotation (ROT-1). It answers ErrUnauthorized to
	// a 401, ErrKeyConflict to a 409 and ErrRefused to any other 4xx.
	Rotate(ctx context.Context, rotation Rotation) error
}
