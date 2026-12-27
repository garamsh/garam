package remote_test

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/remote"
)

var update = flag.Bool("update", false, "write the test vectors anew")

const (
	account = "grn:example/iam/user/1000"
	// now is when the vectors are of, in milliseconds.
	now    = int64(1_800_000_000_000)
	minute = int64(60_000)
)

// vectors compares made with the committed file of that name, which
// -update writes, and answers the file as a reader of any language
// finds it.
func vectors[T any](t *testing.T, name string, made T) T {
	t.Helper()
	path := filepath.Join("..", "..", "specs", "remote-devices", "vectors", name)
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	require.NoError(t, enc.Encode(made))
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, b.Bytes(), 0o644))
	}
	committed, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, b.String(), string(committed), "%s is not what the test makes: run with -update and read the change", name)
	var read T
	require.NoError(t, json.Unmarshal(committed, &read))
	return read
}

// requireRefused checks err against the reason a vector names, empty
// for none.
func requireRefused(t *testing.T, reason string, err error) {
	t.Helper()
	if reason == "" {
		require.NoError(t, err)
		return
	}
	require.Error(t, err)
	code, _, _ := errorx.CodeOf(err)
	require.Equal(t, "remote."+reason, code)
}

// actor is a device with its private keys.
type actor struct {
	identity, approval *ecdsa.PrivateKey
	receiving          *ecdh.PrivateKey
	device             remote.Device
}

func (a actor) id() remote.Hash { return a.device.ID() }

// newActor makes a device with fresh keys. change alters it before its
// key document is made.
func newActor(t *testing.T, kind remote.Kind, role remote.Role, name string, suites []int64, change ...func(*remote.Device)) actor {
	t.Helper()
	a := actor{identity: newKey(t), approval: newKey(t)}
	var err error
	a.receiving, err = ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	a.device = remote.Device{
		ApprovalKey: &remote.ApprovalKey{Alg: remote.AlgorithmP256, Key: point(t, a.approval)},
		IdentityKey: point(t, a.identity), Kind: kind, Name: name, Role: role, Suites: suites,
	}
	if kind == remote.KindBrowser {
		spki, err := x509.MarshalPKIXPublicKey(a.approval.Public())
		require.NoError(t, err)
		a.device.ApprovalKey = &remote.ApprovalKey{
			Alg: remote.AlgorithmWebAuthnES256, Credential: []byte("credential 1"), Key: spki,
			Origin: "https://chat.example.org", RPID: "chat.example.org",
		}
	}
	for _, one := range change {
		one(&a.device)
	}
	a.device.KeyDocument = a.keys(t, 1, 1)
	return a
}

// keys signs a key document of the receiving key under number.
func (a actor) keys(t *testing.T, sequence, number int64) remote.Signed {
	t.Helper()
	signed, err := remote.KeyDocument{
		Account: account, At: now, Device: a.id(), Sequence: sequence,
		Keys: []remote.ReceivingKey{{Key: a.receiving.PublicKey().Bytes(), Number: number, Suites: a.device.Suites}},
	}.Sign(a.identity)
	require.NoError(t, err)
	return signed
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return key
}

func point(t *testing.T, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	b, err := key.PublicKey.Bytes()
	require.NoError(t, err)
	return b
}

// signRaw signs any bytes for a purpose, as the specification writes
// it and not by the package's own code.
func signRaw(t *testing.T, purpose string, document []byte, key *ecdsa.PrivateKey) remote.Signed {
	t.Helper()
	digest := sha256.Sum256(append([]byte("remote-devices/v1/"+purpose+"\x00"), document...))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	require.NoError(t, err)
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return remote.Signed{Document: document, Signature: signature}
}

// resign changes a signed document's text and signs it again.
func resign(t *testing.T, purpose string, s remote.Signed, key *ecdsa.PrivateKey, oldNew ...string) remote.Signed {
	t.Helper()
	changed := strings.NewReplacer(oldNew...).Replace(string(s.Document))
	require.NotEqual(t, string(s.Document), changed, "the change changed nothing")
	return signRaw(t, purpose, []byte(changed), key)
}

// cast is the devices the vectors are of.
type cast struct{ pc, laptop, phone, browser actor }

func newCast(t *testing.T, seed uint64) cast {
	t.Helper()
	cryptotest.SetGlobalRandom(t, seed)
	return cast{
		pc:      newActor(t, remote.KindPC, remote.RoleBoth, "Studio PC", []int64{1, 2}),
		laptop:  newActor(t, remote.KindPC, remote.RoleHost, "노트북", []int64{1, 2}),
		phone:   newActor(t, remote.KindPhone, remote.RoleViewer, "Phone 📱", []int64{1}),
		browser: newActor(t, remote.KindBrowser, remote.RoleViewer, "Browser", []int64{2}),
	}
}

// listed is a list of devices, the first of which signed for all.
func listed(t *testing.T, first actor, others ...actor) *remote.List {
	t.Helper()
	l, err := remote.Begin(account, now, first.device, first.approval)
	require.NoError(t, err)
	for _, one := range others {
		entry, err := l.SignAddUnchecked(one.device, now, first.id(), first.approval)
		require.NoError(t, err)
		require.NoError(t, l.Take(entry))
	}
	return l
}
