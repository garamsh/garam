package certificate_test

import (
	"crypto"
	"crypto/x509"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/certificate"
)

const issuedName = "gateway.ns.svc"

func TestIssue_MakesACertificateItsBundleAloneVerifiesForItsNamesWhileValid(t *testing.T) {
	now := time.Now()
	issued, err := certificate.Issue("gateway", []string{issuedName}, now, time.Hour)
	require.NoError(t, err)
	other, err := certificate.Issue("gateway", []string{issuedName}, now, time.Hour)
	require.NoError(t, err)
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(certificate.Bundle(issued)))
	verify := func(name string, at time.Time) error {
		_, err := issued.Leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: name, CurrentTime: at})
		return err
	}

	require.NoError(t, verify(issuedName, now), "control: its name, while it is valid")
	assert.Error(t, verify("another.ns.svc", now), "a name it is not issued for")
	assert.Error(t, verify(issuedName, now.Add(time.Hour+time.Second)), "past its validity")
	_, err = other.Leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: issuedName, CurrentTime: now})
	assert.Error(t, err, "another certificate of the same names is not verified by the bundle")
	assert.Len(t, certificate.Bundle(issued, other), len(certificate.Bundle(issued))+len(certificate.Bundle(other)),
		"a bundle is each certificate's PEM, in order")
}

func TestEncode_IsReadAgainByDecode(t *testing.T) {
	issued, err := certificate.Issue("gateway", []string{issuedName}, time.Now(), time.Hour)
	require.NoError(t, err)
	pemCertificate, pemKey, err := certificate.Encode(issued)
	require.NoError(t, err)

	read, err := certificate.Decode(pemCertificate, pemKey)
	require.NoError(t, err)
	assert.Equal(t, issued.Certificate, read.Certificate)
	assert.True(t, issued.Leaf.Equal(read.Leaf))
	assert.True(t, issued.PrivateKey.(interface{ Equal(crypto.PrivateKey) bool }).Equal(read.PrivateKey),
		"the key read is the key written")
}

func TestDecode_RefusesAKeyThatIsNotTheCertificates(t *testing.T) {
	first, err := certificate.Issue("gateway", []string{issuedName}, time.Now(), time.Hour)
	require.NoError(t, err)
	second, err := certificate.Issue("gateway", []string{issuedName}, time.Now(), time.Hour)
	require.NoError(t, err)
	pemCertificate, _, err := certificate.Encode(first)
	require.NoError(t, err)
	_, otherKey, err := certificate.Encode(second)
	require.NoError(t, err)

	_, err = certificate.Decode(pemCertificate, otherKey)
	assert.Error(t, err)
	_, err = certificate.Decode(nil, nil)
	assert.Error(t, err)
}
