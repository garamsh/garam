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
	change("key number 0", "device", `"number":2`, `"number":0`)
	change("a suite of the entry left out", "device", `"suites":[1,2]`, `"suites":[1]`)
	key := string(must(t, remote.Bytes(pc.receiving.PublicKey().Bytes())))
	change("a key of 31 bytes", "device", key, string(must(t, remote.Bytes(make([]byte, 31)))))
	one := `{"key":"` + key + `","number":2,"suites":[1,2]}`
	change("no key", "device", one, "")
	change("a key without a suite", "device", one, one+`,{"key":"`+key+`","number":3,"suites":[]}`)
	change("a suite in two keys", "device", one, one+`,{"key":"`+key+`","number":3,"suites":[2]}`)
	change("a number for two keys", "device", one, one+`,{"key":"AAAA","number":2,"suites":[3]}`)
	more := one
	for _, suite := range []string{"3", "4", "5", "6"} {
		more += `,{"key":"AAAA","number":1` + suite + `,"suites":[` + suite + `]}`
	}
	change("five keys", "device", one, more)
	unknown := resign(t, "key-document", third, pc.identity, one, one+`,{"key":"AAAA","number":3,"suites":[9]}`)
	add("a key of a suite that is not known is passed over", first, unknown, 3, "")

	keyOf := func(key string, number int) string {
		return fmt.Sprintf(`{"key":"%s","number":%d,"suites":[1,2]}`, key, number)
	}
	otherKey := string(must(t, remote.Bytes(c.laptop.receiving.PublicKey().Bytes())))
	fourth := func(is string) remote.Signed {
		return resign(t, "key-document", third, pc.identity, `"sequence":3`, `"sequence":4`, one, is)
	}
	add("a key that stays under its number", third, fourth(one), 4, "")
	add("another key under a number that was given", third, fourth(keyOf(otherKey, 2)), 0, "device")
	add("a new key with a lower number", third, fourth(keyOf(otherKey, 1)), 0, "device")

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
					require.Len(t, found.Key, 32)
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
