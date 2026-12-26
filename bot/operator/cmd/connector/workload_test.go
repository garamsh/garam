package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func proofFile(t *testing.T, claims string) string {
	t.Helper()
	enc := base64.RawURLEncoding
	path := filepath.Join(t.TempDir(), "token")
	token := enc.EncodeToString([]byte(`{"alg":"RS256"}`)) + "." + enc.EncodeToString([]byte(claims)) + ".sig"
	require.NoError(t, os.WriteFile(path, []byte(token+"\n"), 0o600))
	return path
}

func TestProofClaims_ReadTheIssuerAndSubjectWithoutVerifying(t *testing.T) {
	got, err := proofClaims(proofFile(t, `{"iss":"https://oidc.example","sub":"system:serviceaccount:ns:connector"}`))

	require.NoError(t, err)
	assert.Equal(t, claimsOfProof{Issuer: "https://oidc.example", Subject: "system:serviceaccount:ns:connector"}, got)
}

func TestProofClaims_RefuseWhatIsNotAProofWithASubject(t *testing.T) {
	_, err := proofClaims(proofFile(t, `{"iss":"https://oidc.example"}`))
	assert.ErrorContains(t, err, "names no subject")

	path := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(path, []byte("not-a-jwt"), 0o600))
	_, err = proofClaims(path)
	assert.ErrorContains(t, err, "not a compact JWT")

	_, err = proofClaims(filepath.Join(t.TempDir(), "missing"))
	assert.ErrorContains(t, err, "read the workload proof")
}

func TestIdentityOf_RefusesKeysThatAreNotAJWKSet(t *testing.T) {
	_, err := identityOf(workloadKubernetes, "https://oidc.example", "system:serviceaccount:ns:c", []byte("nope"))
	assert.ErrorContains(t, err, "not a JWK Set")
}

func TestWorkloadIdentity_SPIFFEAsksForTheBundle(t *testing.T) {
	_, err := workloadIdentity(options{workloadProof: workloadProofSPIFFE}, nil)
	assert.ErrorContains(t, err, "--workload-jwks-file")
}
