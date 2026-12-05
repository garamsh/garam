package bottoken

import "context"

// Exchange is one bot token exchange (EXCH-1).
type Exchange struct {
	TokenURL string
	// Actor is the connector's own access token.
	Actor string
	// Subject is the bot's GRN.
	Subject string
	// Proof is the client's, passed unchanged (PROOF-2).
	Proof string
}

// Garam is garam's token endpoint. A refusal is ErrRefused,
// ErrActorRefused, ErrUnavailable, a *ProofError or a *LimitedError.
// nonce is the DPoP-Nonce answered, empty where none.
type Garam interface {
	Exchange(ctx context.Context, exchange Exchange) (token Token,
		nonce string, err error)
}
