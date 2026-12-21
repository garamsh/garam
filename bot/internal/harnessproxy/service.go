package harnessproxy

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// ServiceEnv writes, under dir, the file of each presented service whose client reads its token from a
// file, holding the service's connection placeholder, and answers the environment that names the
// service to its client (SVC-1). The file is the adapter's own, in the session's folder: the caller
// writes no service token into the workspace, and the egress gateway puts the connection's token in
// place of the placeholder, so the file holds none.
func ServiceEnv(dir string, services []v1alpha1.Service) ([]string, error) {
	var env []string
	for _, s := range services {
		if s.Name != v1alpha1.ServiceCodehub {
			continue
		}
		file := filepath.Join(dir, "services", s.Name, "token")
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return nil, fmt.Errorf("make the folder of service %s: %w", s.Name, err)
		}
		if err := os.WriteFile(file, []byte(v1alpha1.ServicePlaceholder(s.Name)), 0o600); err != nil {
			return nil, fmt.Errorf("write the placeholder of service %s: %w", s.Name, err)
		}
		env = append(env, "CH_SERVER="+s.URL, "CH_TOKEN_FILE="+file)
	}

	return env, nil
}
