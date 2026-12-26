package bottoken

import (
	"context"
	"crypto/tls"
)

// TrustStore publishes the certificates a bot's process trusts the server by (interface 6's T-1).
type TrustStore interface {
	// Publish replaces the published bundle with bundle, PEM.
	Publish(ctx context.Context, bundle []byte) error
}

// TrustStores publishes one bundle to each store in order, and answers the first refusal, so a bundle is
// published everywhere before the certificate it names is served. Publishing the same bundle again is
// harmless, so a refused publish is retried from the first store.
type TrustStores []TrustStore

var _ TrustStore = TrustStores{}

func (s TrustStores) Publish(ctx context.Context, bundle []byte) error {
	for _, store := range s {
		if err := store.Publish(ctx, bundle); err != nil {
			return err
		}
	}
	return nil
}

// Certificates keeps the serving certificate and its key where a restart reads them again (ADR 0124).
type Certificates interface {
	// Load answers the certificate kept, nil when none is.
	Load(ctx context.Context) (*tls.Certificate, error)
	// Save replaces the certificate kept.
	Save(ctx context.Context, certificate *tls.Certificate) error
}
