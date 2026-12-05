package httpserver

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// rootValidity outlasts any process: the root's key is held in
	// memory, so a restart makes another.
	rootValidity = 10 * 365 * 24 * time.Hour
	leafValidity = 90 * 24 * time.Hour
	// backdate allows a client's clock to be behind.
	backdate = time.Hour
)

// Certificates is the server's own root, held in memory, and the leaf
// it serves under it. The trust never changes while the process runs,
// so a leaf is replaced without telling any client.
type Certificates struct {
	ip   net.IP
	now  func() time.Time
	root *x509.Certificate
	key  *ecdsa.PrivateKey

	// mu guards leaf.
	mu   sync.Mutex
	leaf *tls.Certificate
}

// NewCertificates makes a root for a server reached at ip.
func NewCertificates(ip net.IP, now func() time.Time) (*Certificates, error) {
	template := &x509.Certificate{
		Subject:   pkix.Name{CommonName: "garam host connector"},
		NotBefore: now().Add(-backdate), NotAfter: now().Add(rootValidity),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true,
		KeyUsage: x509.KeyUsageCertSign,
	}
	root, key, err := issue(template, nil, nil)
	if err != nil {
		return nil, err
	}
	return &Certificates{ip: ip, now: now, root: root, key: key}, nil
}

// Trust is the PEM root a client verifies the server against (T-1).
func (c *Certificates) Trust() string {
	return string(pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: c.root.Raw}))
}

// get answers the leaf, replaced after two thirds of its life.
func (c *Certificates) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.leaf != nil &&
		c.now().Before(c.leaf.Leaf.NotAfter.Add(-leafValidity/3)) {
		return c.leaf, nil
	}
	template := &x509.Certificate{
		Subject:   pkix.Name{CommonName: "garam host connector bot token"},
		NotBefore: c.now().Add(-backdate), NotAfter: c.now().Add(leafValidity),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{c.ip},
	}
	leaf, key, err := issue(template, c.root, c.key)
	if err != nil {
		return nil, err
	}
	c.leaf = &tls.Certificate{Certificate: [][]byte{leaf.Raw},
		PrivateKey: key, Leaf: leaf}
	return c.leaf, nil
}

// issue signs template on a new key, by itself where parent is nil.
func issue(template, parent *x509.Certificate,
	signer *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, errorx.Wrap(err, "make a key", errorx.KindInternal)
	}
	if parent == nil {
		parent, signer = template, key
	}
	template.SerialNumber, err = rand.Int(rand.Reader,
		new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, errorx.Wrap(err, "make a serial",
			errorx.KindInternal)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent,
		&key.PublicKey, signer)
	if err != nil {
		return nil, nil, errorx.Wrap(err, "sign a certificate",
			errorx.KindInternal)
	}
	made, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, errorx.Wrap(err, "read a certificate",
			errorx.KindInternal)
	}
	return made, key, nil
}
