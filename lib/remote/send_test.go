package remote_test

import (
	"crypto/rand"
	"encoding/asn1"
	"math/big"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

type sendCase struct {
	Name   string        `json:"name"`
	Device remote.Device `json:"device"`
	// Send is what the host's own rows say.
	Send     remote.SendApproval `json:"send"`
	Approval remote.Approved     `json:"approval"`
	Refused  string              `json:"refused,omitempty"`
}

func TestSendApproval_Vectors(t *testing.T) {
	c := newCast(t, 14)
	var value remote.Hash
	_, _ = rand.Read(value[:])
	send := remote.SendApproval{
		Account: account, Button: remote.ButtonAllowOnce, Card: "card-1", Device: c.phone.id(),
		Digest: "0f1e", Host: c.pc.id(), Value: value, V: 1,
	}
	var made []sendCase
	add := func(name string, device remote.Device, s remote.SendApproval, given remote.Approved, refused string) {
		made = append(made, sendCase{name, device, s, given, refused})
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
	keyless := c.phone.device
	keyless.ApprovalKey = nil
	requireRefused(t, "approval", send.Check(keyless, good))

	for _, tc := range vectors(t, "send-approvals.json", made) {
		t.Run(tc.Name, func(t *testing.T) {
			requireRefused(t, tc.Refused, tc.Send.Check(tc.Device, tc.Approval))
		})
	}
}
