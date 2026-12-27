// Package kindcluster names the kind cluster an e2e run owns and refuses any
// other context. It sits outside test/e2e so that `make test` runs its test.
package kindcluster

import (
	"fmt"
	"os"
)

const defaultKindCluster = "kind"

// KindCluster is the kind cluster this run owns — the one the e2e entry point
// created, and the only one the suite may act on.
func KindCluster() string {
	cluster := defaultKindCluster
	if v, ok := os.LookupEnv("KIND_CLUSTER"); ok {
		cluster = v
	}
	return cluster
}

// CheckContext accepts current only as the context kind writes for the named
// cluster, and otherwise names what the run would have acted on instead.
func CheckContext(current, cluster string) error {
	want := "kind-" + cluster
	if current != want {
		return fmt.Errorf("kubectl resolves context %q, so every command this run makes would act on it; "+
			"this run owns kind cluster %q, whose context is %q", current, cluster, want)
	}
	return nil
}
