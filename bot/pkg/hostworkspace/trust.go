package hostworkspace

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/egresssocket"
)

// trustBundleName is the file, in the egress proxy's socket folder, of the roots a workspace that
// reaches the PC's egress gateway trusts: the host's own and the CA the gateway makes for its Bot,
// which the gateway's TLS to a destination it puts a secret in for chains to (bot ADR 0096).
const trustBundleName = "ca-bundle.pem"

// trustVariables are the variables that name the file of trusted roots to the tools a workspace
// runs: OpenSSL's and Go's, Python's requests, curl, git, and Node's extra roots, as sluice names
// them for a Machine (sluice docs/egress-gateway.md). Each is reserved in a task's environment
// (interface 2's ENV-1), so no task points a tool elsewhere.
var trustVariables = []string{"SSL_CERT_FILE", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE", "GIT_SSL_CAINFO", "NODE_EXTRA_CA_CERTS"}

// hostRootFiles are the files a Linux host keeps its trusted roots in, as Go's crypto/x509 looks
// for them: the first that exists is the host's.
var hostRootFiles = []string{
	"/etc/ssl/certs/ca-certificates.crt",
	"/etc/pki/tls/certs/ca-bundle.crt",
	"/etc/ssl/ca-bundle.pem",
	"/etc/pki/tls/cacert.pem",
	"/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem",
	"/etc/ssl/cert.pem",
}

// hostRoots reads the host's trusted roots from the first of files that exists, and nil where none
// does or the one found holds nothing.
func hostRoots(files []string) []byte {
	for _, path := range files {
		data, err := os.ReadFile(path) //nolint:gosec // a fixed system path
		if err != nil {
			continue
		}
		if len(bytes.TrimSpace(data)) == 0 {
			return nil
		}

		return data
	}

	return nil
}

// gatewayTrust keeps one workspace's file of trusted roots in step with the CA the desktop wrote
// for its Bot (egresssocket.CAFile): the host's roots, and the CA after them once there is one. The
// file is in the folder the workspace sees read-only, and is replaced whole, so a tool that opens it
// reads the old roots or the new ones. A process reads it when it starts, so one already running
// when a Bot is first given a secret trusts the CA from its next start, whether or not the workspace
// reached the gateway in between (follow).
type gatewayTrust struct {
	// file is the host path of the workspace's file, and roots the host's roots.
	file  string
	roots []byte

	mu sync.Mutex
	// ca is the CA the file holds now, and written whether the file is written yet.
	ca      string
	written bool
}

// newGatewayTrust writes the file of trusted roots of the Bot bot of the gateway in gatewayDir into
// folder, and answers nil where the host keeps no roots, so the workspace's tools keep their own.
func newGatewayTrust(folder, gatewayDir, bot string, roots []byte) (*gatewayTrust, error) {
	if len(roots) == 0 {
		return nil, nil
	}
	t := &gatewayTrust{file: filepath.Join(folder, trustBundleName), roots: roots}
	if err := t.refresh(gatewayDir, bot); err != nil {
		return nil, err
	}

	return t, nil
}

// refresh writes the file where the CA the desktop wrote for bot in gatewayDir is not the one it
// holds, or where it is not written yet.
func (t *gatewayTrust) refresh(gatewayDir, bot string) error {
	ca, err := egresssocket.ReadCA(gatewayDir, bot)
	if err != nil {
		return fmt.Errorf("the egress gateway's CA: %w", err)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.written && ca == t.ca {
		return nil
	}
	if err := t.write(ca); err != nil {
		return err
	}
	t.ca, t.written = ca, true

	return nil
}

// trustEvery is how often a workspace's file of trusted roots is compared with the CA the desktop wrote.
const trustEvery = time.Second

// follow refreshes the file every trustEvery until done is closed. A failure is logged once, until a
// refresh succeeds.
func (t *gatewayTrust) follow(done <-chan struct{}, gatewayDir, bot string, log *slog.Logger) {
	tick := time.NewTicker(trustEvery)
	defer tick.Stop()
	failed := false
	for {
		select {
		case <-done:
			return
		case <-tick.C:
		}
		err := t.refresh(gatewayDir, bot)
		if err != nil && !failed {
			log.Warn("the egress gateway's CA could not be given to the workspace", "error", err)
		}
		failed = err != nil
	}
}

// write replaces the file with the host's roots and ca.
func (t *gatewayTrust) write(ca string) error {
	data := bytes.Clone(t.roots)
	if ca != "" {
		if !bytes.HasSuffix(data, []byte("\n")) {
			data = append(data, '\n')
		}
		data = append(data, ca...)
	}
	f, err := os.CreateTemp(filepath.Dir(t.file), "."+trustBundleName+".*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(f.Name(), t.file)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}

	return err
}
