//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/garamsh/garam/bot/operator/test/kindcluster"
)

const defaultKindBinary = "kind"

// CheckKindContext reads the context kubectl resolves and accepts only the kind
// cluster this run owns. The suite calls it before its first write: kubectl
// takes its destination from ambient state any other process can move, and a
// destructive command that reaches a cluster the run did not create destroys it.
func CheckKindContext() error {
	current, err := Run(exec.Command("kubectl", "config", "current-context"))
	if err != nil {
		return fmt.Errorf("read the context kubectl resolves: %v", err)
	}
	return kindcluster.CheckContext(strings.TrimSpace(current), kindcluster.KindCluster())
}

// LoadImageToKindClusterWithName loads a local docker image to the kind cluster
func LoadImageToKindClusterWithName(name string) error {
	kindOptions := []string{"load", "docker-image", name, "--name", kindcluster.KindCluster()}
	cmd := exec.Command(KindBinary(), kindOptions...)
	_, err := Run(cmd)
	return err
}

// KindBinary is the kind executable the run was given in KIND, or the one on
// PATH.
func KindBinary() string {
	if v, ok := os.LookupEnv("KIND"); ok {
		return v
	}
	return defaultKindBinary
}
