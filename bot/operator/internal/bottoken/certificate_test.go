package bottoken_test

import (
	"bytes"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/certificate"
)

func TestServe_IsTrustedByThePublishedBundleAlone(t *testing.T) {
	s := start(t)
	other := start(t)

	answered := s.call(t, s.api.credentialFor(t, watched, mira), "")
	assert.Equal(t, useNonce, answered.code(), "a client trusting the published bundle is answered")

	s.client = other.client
	request, err := http.NewRequest(http.MethodPost, s.url, nil)
	require.NoError(t, err)
	_, err = s.client.Do(request)
	assert.ErrorContains(t, err, "certificate", "a client trusting another server's bundle is refused")
}

func TestServe_PublishesTheNextCertificateBeforeItServesIt(t *testing.T) {
	const validity, propagation = 3 * time.Second, 1 * time.Second
	s := start(t, func(c *bottoken.Config) { c.Validity, c.Propagation = validity, propagation })
	first := s.trust.published()
	require.Len(t, first, 1)
	current := certificatesOf(t, first[0])
	require.Len(t, current, 1)
	assert.Equal(t, current[0], s.served(t))

	require.Eventually(t, func() bool { return len(s.trust.published()) == 2 }, validity, 20*time.Millisecond)
	published := certificatesOf(t, s.trust.published()[1])
	require.Len(t, published, 2, "the next certificate is published beside the one served")
	next := published[0]
	assert.Equal(t, current[0], published[1])
	assert.Equal(t, current[0], s.served(t), "the next certificate is not served before it propagated")

	assert.Eventually(t, func() bool { return bytes.Equal(s.served(t), next) }, 2*propagation, 20*time.Millisecond,
		"the next certificate is served once it propagated")
}

func TestServe_KeepsServingAndPublishesAgainAfterAFailedPublish(t *testing.T) {
	// Renewal is due at 4 s; the one failed publish is made again 1 s later, before the current
	// certificate expires at 6 s.
	const validity, propagation = 6 * time.Second, 500 * time.Millisecond
	s := start(t, func(c *bottoken.Config) { c.Validity, c.Propagation = validity, propagation })
	current := certificatesOf(t, s.trust.published()[0])[0]
	s.trust.fail(1)

	require.Eventually(t, func() bool { return s.trust.failures() == 1 }, validity, 20*time.Millisecond)
	assert.Equal(t, current, s.served(t), "the current certificate is served while the next is not published")
	assert.Equal(t, useNonce, s.call(t, s.api.credentialFor(t, watched, mira), "").code(), "the server still answers")

	require.Eventually(t, func() bool { return len(s.trust.published()) == 2 }, 2*time.Second, 20*time.Millisecond,
		"the next certificate is published again after a back-off")
	next := certificatesOf(t, s.trust.published()[1])[0]
	assert.Eventually(t, func() bool { return bytes.Equal(s.served(t), next) }, 2*time.Second, 20*time.Millisecond)
}

func TestServe_PublishesTheFirstCertificateAgainBeforeServing(t *testing.T) {
	s := start(t, func(c *bottoken.Config) {
		held, ok := c.Trust.(*trust)
		require.True(t, ok)
		held.fail(1)
	})
	require.Equal(t, 1, s.trust.failures())

	assert.Equal(t, useNonce, s.call(t, s.api.credentialFor(t, watched, mira), "").code(),
		"the server serves once its certificate is published, after a failed publish")
}

// served is the DER of the certificate the server answers a handshake with.
func (s *server) served(t *testing.T) []byte {
	t.Helper()
	address, err := url.Parse(s.url)
	require.NoError(t, err)
	// The certificate is read, not trusted, so the handshake verifies nothing.
	conn, err := tls.Dial("tcp", address.Host, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13}) //nolint:gosec
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	return conn.ConnectionState().PeerCertificates[0].Raw
}

// certificatesOf is the DER of each certificate in bundle, in order.
func certificatesOf(t *testing.T, bundle []byte) [][]byte {
	t.Helper()
	var out [][]byte
	for {
		var block *pem.Block
		block, bundle = pem.Decode(bundle)
		if block == nil {
			return out
		}
		require.Equal(t, "CERTIFICATE", block.Type)
		out = append(out, block.Bytes)
	}
}

// A restart serves the certificate it kept, so a bot's process that trusts the bundle published before it
// is not refused (ADR 0124).
func TestServe_ServesTheKeptCertificateAgainAfterARestart(t *testing.T) {
	kept := &certificates{}
	first := start(t, keeping(kept))
	served := first.served(t)
	require.NotNil(t, kept.current(), "the certificate served first is kept")
	require.Equal(t, served, kept.current().Certificate[0])

	second := start(t, keeping(kept))
	assert.Equal(t, served, second.served(t), "the restarted server serves the certificate it kept")
	assert.Equal(t, [][]byte{served}, certificatesOf(t, second.trust.published()[0]), "and publishes it")
	restarted := *second
	restarted.client = first.client
	assert.Equal(t, useNonce, restarted.call(t, second.api.credentialFor(t, watched, mira), "").code(),
		"a client that trusted the bundle before the restart is answered after it")
	assert.Equal(t, 1, kept.saves(), "nothing is written again for a certificate that is kept")
}

// Control: with nothing kept, a restart makes a new certificate, which a client of the one before refuses.
func TestServe_MakesANewCertificateAfterARestartKeepingNone(t *testing.T) {
	first := start(t)
	second := start(t)
	assert.NotEqual(t, first.served(t), second.served(t))
	request, err := http.NewRequest(http.MethodPost, second.url, nil)
	require.NoError(t, err)
	_, err = first.client.Do(request)
	assert.ErrorContains(t, err, "certificate", "a client of the first is refused by the second")
}

func TestServe_MakesANewCertificateWhereTheKeptOneCannotBeServed(t *testing.T) {
	expiring := func(t *testing.T) *tls.Certificate {
		t.Helper()
		// Valid for 90 days from two thirds of a window ago: its renewal is due.
		cert, err := certificate.Issue("garam-connector bot token", []string{"garam-connector.garam.svc"},
			time.Now().Add(-70*24*time.Hour), 90*24*time.Hour)
		require.NoError(t, err)
		return cert
	}
	for name, test := range map[string]struct {
		kept func(t *testing.T) *tls.Certificate
	}{
		"its renewal is due": {expiring},
		"it names another service": {func(t *testing.T) *tls.Certificate {
			cert, err := certificate.Issue("garam-connector bot token", []string{"another.garam.svc"}, time.Now(),
				90*24*time.Hour)
			require.NoError(t, err)
			return cert
		}},
	} {
		t.Run(name, func(t *testing.T) {
			stale := test.kept(t)
			kept := &certificates{kept: stale}
			s := start(t, keeping(kept))
			assert.NotEqual(t, stale.Certificate[0], s.served(t), "a new certificate is served")
			assert.Equal(t, s.served(t), kept.current().Certificate[0], "and kept")
		})
	}
}

func TestServe_ServesANewCertificateWhereTheKeptOneCannotBeReadOrWritten(t *testing.T) {
	t.Run("not read", func(t *testing.T) {
		stale, err := certificate.Issue("garam-connector bot token", []string{"garam-connector.garam.svc"},
			time.Now(), 90*24*time.Hour)
		require.NoError(t, err)
		s := start(t, keeping(&certificates{kept: stale, loadErr: errors.New("the Secret is not readable")}))
		assert.NotEqual(t, stale.Certificate[0], s.served(t))
		assert.Equal(t, useNonce, s.call(t, s.api.credentialFor(t, watched, mira), "").code())
	})
	t.Run("not written", func(t *testing.T) {
		s := start(t, keeping(&certificates{saveErr: errors.New("the Secret is not writable")}))
		assert.Contains(t, s.logs.String(), "the serving certificate was not kept")
		assert.Equal(t, useNonce, s.call(t, s.api.credentialFor(t, watched, mira), "").code(),
			"the server answers though nothing is kept")
	})
}

// The next certificate is kept once it is served, not once it is published: a restart in the propagation
// delay serves the one every bot's process trusts.
func TestServe_KeepsTheNextCertificateOnceItIsServed(t *testing.T) {
	const validity, propagation = 3 * time.Second, 1 * time.Second
	kept := &certificates{}
	s := start(t, keeping(kept), func(c *bottoken.Config) { c.Validity, c.Propagation = validity, propagation })
	current := s.served(t)

	require.Eventually(t, func() bool { return len(s.trust.published()) == 2 }, validity, 20*time.Millisecond)
	assert.Equal(t, current, kept.current().Certificate[0], "the next certificate is published, not yet kept")

	require.Eventually(t, func() bool { return kept.saves() == 2 }, 2*propagation, 20*time.Millisecond)
	assert.Equal(t, s.served(t), kept.current().Certificate[0], "the certificate kept is the one served")
	assert.NotEqual(t, current, kept.current().Certificate[0])
}
