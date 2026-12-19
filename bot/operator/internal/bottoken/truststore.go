package bottoken

import "context"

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
