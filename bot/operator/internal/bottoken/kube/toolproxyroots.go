package kube

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// ToolProxyRootsKey is the key of a gateway's copy that holds the tool proxy's roots. The gateway puts a
// body's tool token in, so it verifies the tool proxy by them (bot ADR 0153).
const ToolProxyRootsKey = "tool-proxy-ca.crt"

// ToolProxyStores answers where the tool proxy's roots go in each of g's namespaces.
func (g GatewayTrust) ToolProxyStores(kube kubernetes.Interface) []TrustStore {
	stores := make([]TrustStore, 0, len(g.Namespaces))
	for _, namespace := range g.Namespaces {
		stores = append(stores, TrustStore{Kube: kube, Namespace: namespace, Name: g.Name, Key: ToolProxyRootsKey})
	}
	return stores
}

// CopyRoots keeps in each of stores the roots source answers, reading them every interval until ctx ends.
// Roots that are not read, or are empty, leave the copies as they are.
func CopyRoots(
	ctx context.Context, source func(context.Context) (string, error), stores []TrustStore, every time.Duration,
	log *slog.Logger,
) error {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		roots, err := source(ctx)
		switch {
		case err != nil:
			log.Warn("the tool proxy's roots were not read; the gateways' copies are left as they are", "error", err)
		case strings.TrimSpace(roots) == "":
			log.Warn("the tool proxy has published no roots; the gateways' copies are left as they are")
		default:
			for _, store := range stores {
				if err := store.keep(ctx, roots); err != nil {
					log.Warn("the tool proxy's roots were not copied; copying them again", "error", err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// keep writes bundle where the ConfigMap does not hold it.
func (t TrustStore) keep(ctx context.Context, bundle string) error {
	held, err := t.Kube.CoreV1().ConfigMaps(t.Namespace).Get(ctx, t.Name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("read the ConfigMap %s/%s: %w", t.Namespace, t.Name, err)
	}
	if held.Data[t.Key] == bundle {
		return nil
	}
	return t.Publish(ctx, []byte(bundle))
}
