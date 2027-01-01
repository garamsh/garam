package bodyworkspace

import (
	"time"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/garamsh/garam/bot/pkg/podguest"
)

// NewWith is New over clients of the test's own.
func NewWith(cfg Config, kube kubernetes.Interface, dyn dynamic.Interface, adapter podguest.Guest) (*Provider, error) {
	p, err := newProvider(cfg, kube, dyn, adapter)
	if err == nil {
		p.pollEvery = time.Millisecond
	}

	return p, err
}

// Relay is relay, the connection over one run of the adapter's relay.
var Relay = relay
