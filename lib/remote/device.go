package remote

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"slices"
)

// Kind is what a device is.
type Kind string

// The kinds of device.
const (
	KindPC      Kind = "pc"
	KindPhone   Kind = "phone"
	KindBrowser Kind = "browser"
)

// Role says which side of the talk a device takes.
type Role string

// The roles of a device.
const (
	RoleHost   Role = "host"
	RoleViewer Role = "viewer"
	RoleBoth   Role = "both"
)

// Hosts says whether a device of the role runs bots for the others.
func (r Role) Hosts() bool { return r == RoleHost || r == RoleBoth }

// Views says whether a device of the role asks a host.
func (r Role) Views() bool { return r == RoleViewer || r == RoleBoth }

// Algorithm is what an approval key signs with.
type Algorithm string

// The algorithms of an approval key. The last two are passkeys.
const (
	AlgorithmP256          Algorithm = "p256"
	AlgorithmWebAuthnES256 Algorithm = "webauthn-es256"
	AlgorithmWebAuthnRS256 Algorithm = "webauthn-rs256"
)

// ApprovalKey is the public part of the key a person unlocks to approve.
type ApprovalKey struct {
	Alg Algorithm `json:"alg"`
	// Credential, Origin and RPID are a passkey's.
	Credential Bytes `json:"credential,omitempty"`
	// Key is an uncompressed point for p256 and a SubjectPublicKeyInfo
	// for a passkey.
	Key    Bytes  `json:"key"`
	Origin string `json:"origin,omitempty"`
	RPID   string `json:"rpId,omitempty"`
}

// Device is what the others know a device by. It is changed only by
// approving the device anew, with new keys.
type Device struct {
	// ApprovalKey is nil only for a browser without a passkey.
	ApprovalKey *ApprovalKey `json:"approvalKey,omitempty"`
	IdentityKey Bytes        `json:"identityKey"`
	KeyDocument Signed       `json:"keyDocument"`
	Kind        Kind         `json:"kind"`
	Name        string       `json:"name"`
	Role        Role         `json:"role"`
	Suites      []int64      `json:"suites"`
}

// clone shares nothing with d that could be written to.
func (d Device) clone() Device {
	if d.ApprovalKey != nil {
		key := *d.ApprovalKey
		key.Credential, key.Key = slices.Clone(key.Credential), slices.Clone(key.Key)
		d.ApprovalKey = &key
	}
	d.IdentityKey, d.KeyDocument, d.Suites = slices.Clone(d.IdentityKey), d.KeyDocument.clone(), slices.Clone(d.Suites)
	return d
}

// ID is the hash of the device's identity key.
func (d Device) ID() Hash { return PurposeDeviceID.Hash(d.IdentityKey) }

// check says whether d keeps the rules of its kind, its first key
// document among them.
func (d Device) check(account string) error {
	if _, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), d.IdentityKey); err != nil {
		return ErrDevice
	}
	if !ValidName(d.Name) || len(d.Suites) < 1 || len(d.Suites) > 8 || repeated(d.Suites) || slices.Contains(d.Suites, 0) {
		return ErrDevice
	}
	switch d.Kind {
	case KindPC:
		if !d.Role.Hosts() && !d.Role.Views() || !d.ApprovalKey.signsEntries() {
			return ErrDevice
		}
	case KindPhone:
		if d.Role != RoleViewer || !d.ApprovalKey.signsEntries() {
			return ErrDevice
		}
	case KindBrowser:
		if d.Role != RoleViewer || d.ApprovalKey != nil && !d.ApprovalKey.passkey() {
			return ErrDevice
		}
	default:
		return ErrDevice
	}
	if d.Role.Hosts() && (!slices.Contains(d.Suites, SuiteChaCha) || !slices.Contains(d.Suites, SuiteAES)) {
		return ErrDevice
	}
	if _, err := readKeyDocument(d.KeyDocument, account, d); err != nil {
		return ErrDevice
	}
	return nil
}

// signsEntries says whether k is a key that may sign the list.
func (k *ApprovalKey) signsEntries() bool {
	if k == nil || k.Alg != AlgorithmP256 || k.Credential != nil || k.Origin != "" || k.RPID != "" {
		return false
	}
	_, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), k.Key)
	return err == nil
}

func (k *ApprovalKey) passkey() bool {
	if len(k.Credential) < 1 || len(k.Credential) > 1023 || k.Origin == "" || k.RPID == "" {
		return false
	}
	parsed, err := x509.ParsePKIXPublicKey(k.Key)
	if err != nil {
		return false
	}
	// Two writings of one key would be two documents.
	if again, err := x509.MarshalPKIXPublicKey(parsed); err != nil || !bytes.Equal(again, k.Key) {
		return false
	}
	switch public := parsed.(type) {
	case *ecdsa.PublicKey:
		return k.Alg == AlgorithmWebAuthnES256 && public.Curve == elliptic.P256()
	case *rsa.PublicKey:
		bits := public.N.BitLen()
		return k.Alg == AlgorithmWebAuthnRS256 && public.E == 65537 && bits >= 2048 && bits <= 4096
	}
	return false
}

func repeated(numbers []int64) bool {
	sorted := slices.Sorted(slices.Values(numbers))
	return len(slices.Compact(sorted)) != len(numbers)
}
