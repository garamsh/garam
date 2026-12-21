package machinetoken

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// The client_assertion_type each way of proving the workload is presented under (garam-server ADR-0362
// decision 8, interface 4's WID-5).
const (
	// AssertionTypeKubernetes is a projected ServiceAccount token of the cluster's own OIDC issuer.
	AssertionTypeKubernetes = "urn:garam:params:oauth:client-assertion-type:kubernetes-service-account"
	// AssertionTypeSPIFFE is a JWT-SVID of the cluster's own trust domain.
	AssertionTypeSPIFFE = "urn:ietf:params:oauth:client-assertion-type:jwt-spiffe"
)

// maxWorkloadProof bounds a workload proof read from a file: a projected token or a JWT-SVID is a few KiB.
const maxWorkloadProof = 16 << 10

// Proof is what the connector's workload proves itself by at one exchange: a token, and the
// client_assertion_type it is presented under.
type Proof struct {
	Type  string
	Token string
}

// WorkloadProof answers the proof for the next exchange. It is called at each exchange, so a token the
// cluster replaces is the one the next exchange presents.
type WorkloadProof interface {
	Proof(ctx context.Context) (Proof, error)
}

// FileProof is a WorkloadProof read from a file the cluster keeps fresh: a projected ServiceAccount token
// volume, or a JWT-SVID file a SPIFFE helper or CSI driver writes. Its audience is the exchange's endpoint,
// which the volume or the helper is configured with.
type FileProof struct {
	Type string
	Path string
}

// KubernetesProof is the projected ServiceAccount token at path, the operator's default.
func KubernetesProof(path string) FileProof {
	return FileProof{Type: AssertionTypeKubernetes, Path: path}
}

// SPIFFEProof is the JWT-SVID at path.
func SPIFFEProof(path string) FileProof { return FileProof{Type: AssertionTypeSPIFFE, Path: path} }

// Proof reads the file, without the white space around its token. It answers an error naming the path,
// never the token, for a file that cannot be read, is empty or is larger than a token is.
func (f FileProof) Proof(context.Context) (Proof, error) {
	file, err := os.Open(f.Path)
	if err != nil {
		return Proof{}, fmt.Errorf("read the workload proof: %w", err)
	}
	defer func() { _ = file.Close() }()
	buffer := make([]byte, maxWorkloadProof+1)
	n, err := file.Read(buffer)
	if err != nil && n == 0 {
		return Proof{}, fmt.Errorf("read the workload proof %s: %w", f.Path, err)
	}
	token := strings.TrimSpace(string(buffer[:n]))
	if token == "" || n > maxWorkloadProof {
		return Proof{}, fmt.Errorf("the workload proof %s is empty or larger than %d bytes", f.Path, maxWorkloadProof)
	}
	return Proof{Type: f.Type, Token: token}, nil
}
