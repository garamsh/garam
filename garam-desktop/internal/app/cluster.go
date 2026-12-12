package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// ClusterService places this PC's bots on the person's own instance of
// the default cluster (ADR-0250). It is the one place the PC's own path
// and the account path meet, and it passes between them a declared
// object and nothing else: neither holds the other's token.
type ClusterService struct {
	local   *place.Client
	account *account.Client
}

// NewClusterService returns the service reading bots from local and
// placing them through the signed-in account.
func NewClusterService(local *place.Client, signedIn *account.Client) *ClusterService {
	return &ClusterService{local: local, account: signedIn}
}

// Placed is a bot as the default cluster now holds it.
type Placed struct {
	Bot account.ClusterBot `json:"bot"`
	// NotHosted names what stayed on this PC, from place.NotHosted*.
	NotHosted []string `json:"notHosted"`
}

// Clusters lists the clusters the person registered, which the default
// cluster is not one of.
func (s *ClusterService) Clusters(ctx context.Context) ([]account.Cluster, error) {
	return s.account.Clusters(ctx)
}

// Bots lists the bots the person placed on the default cluster.
func (s *ClusterService) Bots(ctx context.Context) ([]account.ClusterBot, error) {
	return s.BotsAt(ctx, account.Cluster{})
}

// BotsAt lists the bots the person placed at at.
func (s *ClusterService) BotsAt(ctx context.Context, at account.Cluster) ([]account.ClusterBot, error) {
	return s.account.ClusterBotsAt(ctx, at)
}

// Place sends the bot of this PC named name to the default cluster, in
// the person's namespace, as a new bot or the next generation of the
// one placed before. The bot of this PC stays as it is; what a cluster
// cannot host is answered and not sent.
func (s *ClusterService) Place(ctx context.Context, name string) (Placed, error) {
	return s.PlaceAt(ctx, account.Cluster{}, name)
}

// PlaceAt sends the bot as Place does to at, the default cluster for
// the zero Cluster or a cluster the person registered. The bot takes
// the person's namespace there as well.
func (s *ClusterService) PlaceAt(ctx context.Context, at account.Cluster, name string) (Placed, error) {
	described, err := s.local.Describe(ctx, name)
	if err != nil {
		return Placed{}, err
	}
	namespace, err := s.account.ClusterNamespace(ctx)
	if err != nil {
		return Placed{}, err
	}
	declared, err := described.OnCluster(namespace)
	if err != nil {
		return Placed{}, err
	}
	bot, err := s.account.PlaceOnClusterAt(ctx, at, name, declared.Object)
	if err != nil {
		return Placed{}, err
	}
	return Placed{Bot: bot, NotHosted: declared.NotHosted}, nil
}

// Remove takes the bot named name off the default cluster. The bot of
// this PC is not touched.
func (s *ClusterService) Remove(ctx context.Context, name string) error {
	return s.RemoveAt(ctx, account.Cluster{}, name)
}

// RemoveAt takes the bot off at.
func (s *ClusterService) RemoveAt(ctx context.Context, at account.Cluster, name string) error {
	return s.account.RemoveFromClusterAt(ctx, at, name)
}
