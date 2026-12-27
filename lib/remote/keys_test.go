package remote_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

type keyVectors struct {
	Account string        `json:"account"`
	Device  remote.Device `json:"device"`
	Cases   []keyCase     `json:"cases"`
}

type keyCase struct {
	Name     string        `json:"name"`
	Held     remote.Signed `json:"held"`
	Next     remote.Signed `json:"next"`
	Refused  string        `json:"refused,omitempty"`
	Sequence int64         `json:"sequence,omitempty"`
}

func TestNextKeyDocument_Vectors(t *testing.T) {
	c := newCast(t, 5)
	pc := c.pc
	made := keyVectors{Account: account, Device: pc.device}
	first, third := pc.keys(t, 1, 1), pc.keys(t, 3, 2)
	add := func(name string, held, next remote.Signed, sequence int64, refused string) {
		made.Cases = append(made.Cases, keyCase{Name: name, Held: held, Next: next, Sequence: sequence, Refused: refused})
	}
	add("a newer document", first, third, 3, "")
	add("the same document", third, third, 3, "")
	add("the same document with another signature", third, signRaw(t, "key-document", third.Document, pc.identity), 3, "")
	add("an older document", third, pc.keys(t, 2, 2), 0, "sequence_low")
	add("the same sequence and another key", third, pc.keys(t, 3, 3), 0, "sequence_same")
	add("another device's document", first, c.laptop.keys(t, 3, 2), 0, "signature")
	add("signed with the approval key", first, signRaw(t, "key-document", third.Document, pc.approval), 0, "signature")
	change := func(name, refused string, oldNew ...string) {
		add(name, first, resign(t, "key-document", third, pc.identity, oldNew...), 0, refused)
	}
	change("another account's document", "account", "user/1000", "user/1001")
	change("a document that names another device", "device", pc.id().String(), c.phone.id().String())
	change("another form", "form", `"v":1`, `"v":1,"x":1`)
	change("sequence 0", "device", `"sequence":3`, `"sequence":0`)
	change("key number 0", "device", `"number":3`, `"number":0`)
	change("a suite of the entry left out", "device", `"suites":[2]`, `"suites":[9]`)
	text := func(b []byte) string { return string(must(t, remote.Bytes(b))) }
	object := func(key string, number int, suites string) string {
		return fmt.Sprintf(`{"key":"%s","number":%d,"suites":[%s]}`, key, number, suites)
	}
	x, p := text(pc.x25519.PublicKey().Bytes()), text(pc.p256.PublicKey().Bytes())
	first1, second := object(x, 3, "1"), object(p, 4, "2")
	one := first1 + "," + second
	change("an X25519 key of 31 bytes", "device", x, text(make([]byte, 31)))
	change("an X25519 key for suite 2", "device", p, x)
	change("a P-256 key for suite 1", "device", x, p)
	change("a P-256 key that is not on the curve", "device", p, text(append([]byte{4}, make([]byte, 64)...)))
	change("a P-256 key at infinity", "device", p, text([]byte{0}))
	compressed := append([]byte{2 + pc.p256.PublicKey().Bytes()[64]&1}, pc.p256.PublicKey().Bytes()[1:33]...)
	change("a compressed P-256 key", "device", p, text(compressed))
	change("one key for both suites", "device", one, object(p, 3, "1,2"))
	change("no key", "device", one, "")
	change("a key without a suite", "device", one, one+","+object(x, 5, ""))
	change("a suite in two keys", "device", one, one+","+object(p, 5, "2"))
	change("a number for two keys", "device", one, one+","+object("AAAA", 4, "3"))
	more := one
	for _, suite := range []string{"3", "4", "5"} {
		more += `,{"key":"AAAA","number":1` + suite + `,"suites":[` + suite + `]}`
	}
	change("five keys", "device", one, more)
	unknown := resign(t, "key-document", third, pc.identity, one, one+","+object("AAAA", 5, "9"))
	add("a key of a suite that is not known is passed over", first, unknown, 3, "")

	other := text(c.laptop.x25519.PublicKey().Bytes())
	fourth := func(is string) remote.Signed {
		return resign(t, "key-document", third, pc.identity, `"sequence":3`, `"sequence":4`, one, is)
	}
	add("a key that stays under its number", third, fourth(one), 4, "")
	add("another key under a number that was given", third, fourth(object(other, 3, "1")+","+second), 0, "device")
	add("a new key with a lower number", third, fourth(object(other, 1, "1")+","+second), 0, "device")

	file := vectors(t, "key-documents.json", made)
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			d, err := remote.NextKeyDocument(tc.Held, tc.Next, file.Account, file.Device)
			requireRefused(t, tc.Refused, err)
			require.Equal(t, tc.Sequence, d.Sequence)
			if tc.Refused == "" {
				for _, suite := range file.Device.Suites {
					found, ok := d.KeyFor(suite)
					require.True(t, ok)
					require.Len(t, found.Key, map[int64]int{remote.SuiteChaCha: 32, remote.SuiteAES: 65}[suite])
				}
			}
		})
	}
	_, ok := remote.KeyDocument{}.KeyFor(1)
	require.False(t, ok)
}

func must(t *testing.T, b remote.Bytes) []byte {
	t.Helper()
	text, err := b.MarshalText()
	require.NoError(t, err)
	return text
}
