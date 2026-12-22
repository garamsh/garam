package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/go-jose/go-jose/v4"
	"k8s.io/client-go/kubernetes"

	"github.com/garamsh/garam/bot/operator/internal/clusteridentity"
)

// jwksPath is the API server's service account issuer discovery document of its signing keys. A
// ServiceAccount may read it by the system:service-account-issuer-discovery ClusterRole, which a cluster
// binds to every ServiceAccount by default.
const jwksPath = "/openid/v1/jwks"

// workloadIdentity reads the identity the connector's workload proof (--workload-proof-file) carries, as
// cluster-connection WID-1 has it. The issuer and subject are the proof's own iss and sub, so the
// administrator names neither; the kubernetes keys are the API server's, read from its discovery, and the
// spiffe keys are the bundle file --workload-jwks-file holds.
// workloadReader reads the workload identity the connector registers with garam.
type workloadReader = func(context.Context) (clusteridentity.WorkloadIdentity, error)

func workloadIdentity(o options, kube kubernetes.Interface) (workloadReader, error) {
	file := o.workloadProofFile
	if file == "" {
		file = defaultWorkloadProofFile
	}
	switch o.workloadProof {
	case workloadProofKubernetes, "":
		return func(ctx context.Context) (clusteridentity.WorkloadIdentity, error) {
			claims, err := proofClaims(file)
			if err != nil {
				return clusteridentity.WorkloadIdentity{}, err
			}
			keys, err := kube.Discovery().RESTClient().Get().AbsPath(jwksPath).DoRaw(ctx)
			if err != nil {
				return clusteridentity.WorkloadIdentity{},
					fmt.Errorf("read the API server's service account keys at %s: %w", jwksPath, err)
			}
			return identityOf(workloadKubernetes, claims.Issuer, claims.Subject, keys)
		}, nil
	case workloadProofSPIFFE:
		if o.workloadJWKSFile == "" {
			return nil, errors.New("--workload-jwks-file is required where --workload-proof is spiffe: the trust bundle's keys")
		}
		return func(context.Context) (clusteridentity.WorkloadIdentity, error) {
			claims, err := proofClaims(file)
			if err != nil {
				return clusteridentity.WorkloadIdentity{}, err
			}
			parsed, err := url.Parse(claims.Subject)
			if err != nil || parsed.Scheme != "spiffe" || parsed.Host == "" {
				return clusteridentity.WorkloadIdentity{}, errors.New("the workload proof's subject is not a SPIFFE ID")
			}
			keys, err := os.ReadFile(o.workloadJWKSFile)
			if err != nil {
				return clusteridentity.WorkloadIdentity{}, fmt.Errorf("read the trust bundle's keys: %w", err)
			}
			return identityOf(workloadSPIFFE, "spiffe://"+parsed.Host, claims.Subject, keys)
		}, nil
	}
	return nil, fmt.Errorf("--workload-proof is %q, and must be %s or %s",
		o.workloadProof, workloadProofKubernetes, workloadProofSPIFFE)
}

const (
	workloadKubernetes = "kubernetes"
	workloadSPIFFE     = "spiffe"
)

// identityOf is the identity of kind whose keys are the JWK Set keys, normalised so that the same keys
// always read the same, and the identity is sent again only where they change (WID-3).
func identityOf(kind, issuer, subject string, keys []byte) (clusteridentity.WorkloadIdentity, error) {
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(keys, &set); err != nil {
		return clusteridentity.WorkloadIdentity{}, fmt.Errorf("the workload's keys are not a JWK Set: %w", err)
	}
	normal, err := json.Marshal(set)
	if err != nil {
		return clusteridentity.WorkloadIdentity{}, fmt.Errorf("write the workload's keys: %w", err)
	}
	return clusteridentity.WorkloadIdentity{Kind: kind, Issuer: issuer, Subject: subject, JWKS: normal}, nil
}

type claimsOfProof struct {
	Issuer  string `json:"iss"`
	Subject string `json:"sub"`
}

// proofClaims reads the iss and sub of the proof file's token without verifying it: garam verifies the
// proof, and what is read here is only what the record is asked to hold.
func proofClaims(path string) (claimsOfProof, error) {
	read, err := os.ReadFile(path)
	if err != nil {
		return claimsOfProof{}, fmt.Errorf("read the workload proof: %w", err)
	}
	parts := strings.Split(strings.TrimSpace(string(read)), ".")
	if len(parts) != 3 {
		return claimsOfProof{}, errors.New("the workload proof is not a compact JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claimsOfProof{}, errors.New("the workload proof's claims are not base64url")
	}
	var claims claimsOfProof
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Subject == "" {
		return claimsOfProof{}, errors.New("the workload proof names no subject")
	}
	return claims, nil
}
