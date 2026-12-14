package mvmd

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/mvmd/lib/machineapi"

	"github.com/garamsh/garam/lib/errorx"
)

// callTimeout bounds one call of the Machine API, which runs on this PC.
const callTimeout = 30 * time.Second

// renewWindow is how long before its end a caller certificate renews,
// the window the Machine API takes a renewal in.
const renewWindow = 30 * 24 * time.Hour

// pair is garam's caller key and certificate, read from host's files.
type pair struct {
	key  crypto.Signer
	cert *x509.Certificate
	tls  tls.Certificate
}

// readPair reads the caller key and certificate host names.
func readPair(host Host) (pair, error) {
	conf, err := tls.LoadX509KeyPair(host.Certificate, host.Key)
	if err != nil {
		return pair{}, errorx.Wrap(ErrCredential, err.Error())
	}
	key, ok := conf.PrivateKey.(crypto.Signer)
	if !ok || conf.Leaf == nil {
		return pair{}, errorx.Wrap(ErrCredential, "the caller key cannot sign")
	}
	return pair{key: key, cert: conf.Leaf, tls: conf}, nil
}

// dial is a client of host's Machine API presenting garam's caller
// certificate and trusting host's authority alone. It goes through no
// proxy: the Machine API is on this PC.
func dial(host Host) (*machineapi.Client, pair, error) {
	hc, p, err := httpClient(host)
	if err != nil {
		return nil, pair{}, err
	}
	client, err := machineapi.New(host.MachineAPI, hc)
	if err != nil {
		return nil, pair{}, errorx.Wrap(ErrCredential, err.Error())
	}
	return client, p, nil
}

// httpClient is the HTTP client dial's Machine API client sends
// through, with the caller pair it presents.
func httpClient(host Host) (*http.Client, pair, error) {
	if !host.Ready() {
		return nil, pair{}, ErrNotReady
	}
	p, err := readPair(host)
	if err != nil {
		return nil, pair{}, err
	}
	roots, err := os.ReadFile(host.CA)
	if err != nil {
		return nil, pair{}, errorx.Wrap(ErrCredential, err.Error())
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(roots) {
		return nil, pair{}, errorx.Wrap(ErrCredential, host.CA+" holds no certificate")
	}
	return &http.Client{
		Timeout: callTimeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, Certificates: []tls.Certificate{p.tls}},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, p, nil
}

// renew renews host's caller certificate for a new key where it is in
// its last 30 days at now, writing the new key and certificate over the
// old, and answers host with the new end. One not due is left alone.
func renew(ctx context.Context, host Host, now time.Time) (Host, error) {
	if now.Before(host.NotAfter.Add(-renewWindow)) {
		return host, nil
	}
	client, current, err := dial(host)
	if err != nil {
		return host, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return host, fmt.Errorf("make a caller key: %w", err)
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return host, fmt.Errorf("make a certificate request: %w", err)
	}
	answer, err := client.Renew(ctx, current.key, current.cert, csr)
	if err != nil {
		return host, called(err)
	}
	next, err := x509.ParseCertificate(answer.Certificate)
	if err != nil {
		return host, errorx.Wrap(ErrUnreachable, "the renewal answered a certificate that does not parse")
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return host, fmt.Errorf("encode the caller key: %w", err)
	}
	// The certificate renews once, so the new pair must be kept whole:
	// both files are written beside the old ones first, and the key is
	// put in place before the certificate that names it.
	if err := replace(host.Key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}),
		host.Certificate, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: next.Raw})); err != nil {
		return host, err
	}
	host.NotAfter = next.NotAfter
	return host, nil
}

// replace writes key and cert beside keyPath and certPath, each 0600,
// then renames each over its file.
func replace(keyPath string, key []byte, certPath string, cert []byte) error {
	keyNext, err := writeBeside(keyPath, key)
	if err != nil {
		return err
	}
	certNext, err := writeBeside(certPath, cert)
	if err != nil {
		_ = os.Remove(keyNext)
		return err
	}
	if err := os.Rename(keyNext, keyPath); err != nil {
		_ = os.Remove(certNext)
		return errorx.Wrap(ErrCredential, err.Error())
	}
	if err := os.Rename(certNext, certPath); err != nil {
		return errorx.Wrap(ErrCredential, err.Error())
	}
	return nil
}

// writeBeside writes content to a new file of mode 0600 in path's
// directory and answers its name.
func writeBeside(path string, content []byte) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return "", errorx.Wrap(ErrCredential, err.Error())
	}
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", errorx.Wrap(ErrCredential, err.Error())
	}
	return f.Name(), nil
}
