package remote_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"math/big"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

type sendCase struct {
	Name   string        `json:"name"`
	Device remote.Device `json:"device"`
	// Send is what the host's own rows say.
	Send      remote.SendApproval `json:"send"`
	Challenge remote.Hash         `json:"challenge"`
	Approval  remote.Approved     `json:"approval"`
	Refused   string              `json:"refused,omitempty"`
}

func TestSendApproval_Vectors(t *testing.T) {
	c := newCast(t, 14)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	withRSA := newActor(t, remote.KindBrowser, remote.RoleViewer, "RSA", []int64{2}, func(d *remote.Device) {
		spki, err := x509.MarshalPKIXPublicKey(&rsaKey.PublicKey)
		require.NoError(t, err)
		d.ApprovalKey.Alg, d.ApprovalKey.Key = remote.AlgorithmWebAuthnRS256, spki
	})
	var value remote.Hash
	_, _ = rand.Read(value[:])
	send := remote.SendApproval{
		Account: account, Button: remote.ButtonAllowOnce, Card: "card-1", Device: c.phone.id(),
		Digest: "0f1e", Host: c.pc.id(), Value: value, V: 1,
	}
	var made []sendCase
	add := func(name string, device remote.Device, s remote.SendApproval, given remote.Approved, refused string) {
		challenge, err := s.Challenge()
		require.NoError(t, err)
		made = append(made, sendCase{name, device, s, challenge, given, refused})
	}
	good, err := send.Sign(c.phone.approval)
	require.NoError(t, err)
	add("a phone's approval", c.phone.device, send, good, "")
	refuse := send
	refuse.Button = remote.ButtonRejectOnce
	refused, err := refuse.Sign(c.phone.approval)
	require.NoError(t, err)
	add("a phone's refusal", c.phone.device, refuse, refused, "")
	add("a refusal read as an approval", c.phone.device, send, refused, "approval")
	otherwise := func(name string, change func(*remote.SendApproval)) {
		other := send
		change(&other)
		add("an approval of another "+name, c.phone.device, other, good, "approval")
	}
	otherwise("card", func(s *remote.SendApproval) { s.Card = "card-2" })
	otherwise("digest", func(s *remote.SendApproval) { s.Digest = "0f1f" })
	otherwise("value", func(s *remote.SendApproval) { s.Value[0] ^= 1 })
	otherwise("host", func(s *remote.SendApproval) { s.Host = c.laptop.id() })
	otherwise("account", func(s *remote.SendApproval) { s.Account += "0" })
	der := good
	der.Signature, err = asn1.Marshal(struct{ R, S *big.Int }{new(big.Int).SetBytes(good.Signature[:32]), new(big.Int).SetBytes(good.Signature[32:])})
	require.NoError(t, err)
	add("a phone's signature in the ASN.1 form", c.phone.device, send, der, "approval")
	always := send
	always.Button = "allow_always"
	forever, err := always.Sign(c.phone.approval)
	require.NoError(t, err)
	add("a button a viewer does not have", c.phone.device, always, forever, "approval")
	add("another device's approval", newActor(t, remote.KindPhone, remote.RoleViewer, "Second phone", []int64{1}).device, send, good, "approval")
	sameKey := c.laptop.device
	sameKey.ApprovalKey = c.phone.device.ApprovalKey
	add("another device with the same approval key", sameKey, send, good, "approval")
	byIdentity, err := send.Sign(c.phone.identity)
	require.NoError(t, err)
	add("signed with the identity key", c.phone.device, send, byIdentity, "approval")
	extra := good
	extra.ClientDataJSON = []byte("{}")
	add("a phone's approval with a passkey's parts", c.phone.device, send, extra, "approval")
	extra = good
	extra.AuthenticatorData = []byte("x")
	add("a phone's approval with an authenticator's data", c.phone.device, send, extra, "approval")

	web := send
	web.Device = c.browser.id()
	const origin, site = "https://chat.example.org", "chat.example.org"
	type assertion struct {
		kind, origin, site, more string
		flags                    byte
	}
	fine := assertion{"webauthn.get", origin, site, "", 0x05}
	// signed signs client data and authenticator data as they are.
	signed := func(client string, data []byte, key crypto.Signer) remote.Approved {
		clientHash := sha256.Sum256([]byte(client))
		digest := sha256.Sum256(append(append([]byte(nil), data...), clientHash[:]...))
		signature, err := key.Sign(rand.Reader, digest[:], crypto.SHA256)
		require.NoError(t, err)
		return remote.Approved{AuthenticatorData: data, ClientDataJSON: []byte(client), Signature: signature}
	}
	authenticator := func(site string, flags byte) []byte {
		siteHash := sha256.Sum256([]byte(site))
		return append(append(siteHash[:], flags), 0, 0, 0, 1)
	}
	assert := func(s remote.SendApproval, a assertion, key crypto.Signer) remote.Approved {
		challenge, err := s.Challenge()
		require.NoError(t, err)
		return signed(`{"type":"`+a.kind+`","challenge":"`+challenge.String()+`","origin":"`+a.origin+`"`+a.more+`}`, authenticator(a.site, a.flags), key)
	}
	var passkey crypto.Signer = (*ecdsa.PrivateKey)(c.browser.approval)
	add("a passkey", c.browser.device, web, assert(web, fine, passkey), "")
	add("a passkey, with members the browser adds", c.browser.device, web, assert(web, assertion{fine.kind, origin, site, `,"crossOrigin":false,"other":1`, 0x1d}, passkey), "")
	byRSA := web
	byRSA.Device = withRSA.id()
	add("an RSA passkey", withRSA.device, byRSA, assert(byRSA, fine, rsaKey), "")
	add("an RSA passkey's signature by another key", withRSA.device, byRSA, assert(byRSA, fine, passkey), "approval")
	bad := func(name string, change func(*assertion)) {
		a := fine
		change(&a)
		add(name, c.browser.device, web, assert(web, a, passkey), "approval")
	}
	bad("a passkey's registration", func(a *assertion) { a.kind = "webauthn.create" })
	bad("another origin", func(a *assertion) { a.origin = "https://console.example.org" })
	bad("another site", func(a *assertion) { a.site = "example.org" })
	bad("in a frame of another site", func(a *assertion) { a.more = `,"crossOrigin":true` })
	bad("the person present and not checked", func(a *assertion) { a.flags = 0x01 })
	bad("the person checked and not present", func(a *assertion) { a.flags = 0x04 })
	flat := assert(web, fine, passkey)
	var pair struct{ R, S *big.Int }
	_, err = asn1.Unmarshal(flat.Signature, &pair)
	require.NoError(t, err)
	flat.Signature = append(pair.R.FillBytes(make([]byte, 32)), pair.S.FillBytes(make([]byte, 32))...)
	add("a passkey's signature as r and s", c.browser.device, web, flat, "approval")
	bad("an origin that is given again", func(a *assertion) { a.more = `,"origin":"` + origin + `"` })
	bad("another member that is given twice", func(a *assertion) { a.more = `,"new":1,"new":2` })
	bad("a cross origin that is no truth value", func(a *assertion) { a.more = `,"crossOrigin":1` })
	written := func(name string, oldNew ...string) {
		challenge, err := web.Challenge()
		require.NoError(t, err)
		text := strings.NewReplacer(oldNew...).Replace(`{"type":"webauthn.get","challenge":"` + challenge.String() + `","origin":"` + origin + `"}`)
		add(name, c.browser.device, web, signed(text, authenticator(site, 0x05), passkey), "approval")
	}
	written("client data in another order", `{"type":"webauthn.get",`, `{`, `"}`, `","type":"webauthn.get"}`)
	written("client data with white space", `{"type"`, `{ "type"`)
	written("client data with white space after its origin", `"}`, `" }`)
	written("client data with a name in capitals", `"origin"`, `"Origin"`)
	written("client data that is cut", `"}`, `",`)
	other := web
	other.Card = "card-2"
	add("a passkey's approval of another card", c.browser.device, web, assert(other, fine, passkey), "approval")
	add("a passkey's signature by another key", c.browser.device, web, assert(web, fine, c.phone.approval), "approval")
	add("authenticator data that is cut", c.browser.device, web,
		signed(string(assert(web, fine, passkey).ClientDataJSON), authenticator(site, 0x05)[:36], passkey), "approval")
	noClient := assert(web, fine, passkey)
	noClient.ClientDataJSON = []byte("hello")
	add("client data that is not JSON", c.browser.device, web, noClient, "approval")
	bare := newActor(t, remote.KindBrowser, remote.RoleViewer, "No passkey", []int64{2}, func(d *remote.Device) { d.ApprovalKey = nil })
	byBare := send
	byBare.Device = bare.id()
	add("a browser without a passkey", bare.device, byBare, good, "approval")

	for _, tc := range vectors(t, "send-approvals.json", made) {
		t.Run(tc.Name, func(t *testing.T) {
			challenge, err := tc.Send.Challenge()
			require.NoError(t, err)
			require.Equal(t, tc.Challenge, challenge)
			requireRefused(t, tc.Refused, tc.Send.Check(tc.Device, tc.Approval))
		})
	}
}
