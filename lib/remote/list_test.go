package remote_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

type listCase struct {
	Name    string          `json:"name"`
	Entries []remote.Signed `json:"entries"`
	// Refused is why the last entry is refused. Every other is taken.
	Refused string `json:"refused,omitempty"`
	// ID, Newest and Devices are of what was taken.
	ID      remote.Hash   `json:"id"`
	Newest  remote.Hash   `json:"newest"`
	Devices []remote.Hash `json:"devices"`
}

type listVectors struct {
	Account string     `json:"account"`
	Cases   []listCase `json:"cases"`
	// After are whole lists given to a device that took Last before.
	After []afterCase `json:"after"`
}

type afterCase struct {
	Name    string          `json:"name"`
	Last    remote.Hash     `json:"last"`
	Entries []remote.Signed `json:"entries"`
	Refused string          `json:"refused,omitempty"`
}

func TestList_Vectors(t *testing.T) {
	c := newCast(t, 1)
	good := listed(t, c.pc, c.laptop, c.phone, c.browser)
	made := listVectors{Account: account}
	taken := func(l *remote.List) listCase {
		newest, _ := l.Newest()
		return listCase{Entries: l.Entries(), ID: l.ID(), Newest: newest, Devices: l.Devices()}
	}
	accept := func(name string, l *remote.List) {
		one := taken(l)
		one.Name = name
		made.Cases = append(made.Cases, one)
	}
	refuse := func(name string, on *remote.List, entry remote.Signed, reason string) {
		one := listCase{Name: name, Refused: reason, Entries: []remote.Signed{entry}, Devices: []remote.Hash{}}
		if on != nil {
			one = taken(on)
			one.Name, one.Refused, one.Entries = name, reason, append(one.Entries, entry)
		}
		made.Cases = append(made.Cases, one)
	}
	add := func(l *remote.List, device remote.Device, by actor) remote.Signed {
		entry, err := l.SignAddUnchecked(device, now, by.id(), by.approval)
		require.NoError(t, err)
		return entry
	}
	remove := func(l *remote.List, id remote.Hash, by actor) remote.Signed {
		entry, err := l.SignRemove(id, now, by.id(), by.approval)
		require.NoError(t, err)
		return entry
	}

	accept("one device", listed(t, c.pc))
	accept("a list a phone began", listed(t, c.phone))
	accept("two computers, a phone and a browser", good)
	bare := newActor(t, remote.KindBrowser, remote.RoleViewer, "No passkey", []int64{2}, func(d *remote.Device) { d.ApprovalKey = nil })
	accept("a browser without a passkey", listed(t, c.pc, bare))
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	withRSA := func(public *rsa.PublicKey) func(*remote.Device) {
		return func(d *remote.Device) {
			spki, err := x509.MarshalPKIXPublicKey(public)
			require.NoError(t, err)
			d.ApprovalKey.Alg, d.ApprovalKey.Key = remote.AlgorithmWebAuthnRS256, spki
		}
	}
	accept("a browser with an RSA passkey", listed(t, c.pc,
		newActor(t, remote.KindBrowser, remote.RoleViewer, "RSA", []int64{2}, withRSA(&rsaKey.PublicKey))))
	removed := listed(t, c.pc, c.laptop, c.phone)
	require.NoError(t, removed.Take(remove(removed, c.laptop.id(), c.phone)))
	accept("a phone removed a computer", removed)

	stranger := newActor(t, remote.KindPhone, remote.RoleViewer, "Stranger", []int64{1})
	// The first entry.
	first := good.Entries()[0]
	refuse("a first entry whose signer is not the device it adds", nil,
		resign(t, "list-entry", first, c.pc.approval, `"signer":"`+c.pc.id().String(), `"signer":"`+stranger.id().String()), "first")
	refuse("a first entry with a later sequence", nil, resign(t, "list-entry", first, c.pc.approval, `"sequence":1,"signer"`, `"sequence":2,"signer"`), "first")
	refuse("a later entry in the first one's place", nil, good.Entries()[1], "first")
	refuse("a first entry with a previous one", nil, resign(t, "list-entry", first, c.pc.approval, `"sequence":1,"signer"`, `"previous":"`+good.ID().String()+`","sequence":1,"signer"`), "first")
	refuse("a first entry that removes", nil, resign(t, "list-entry", first, c.pc.approval, `"op":"add"`, `"op":"remove"`), "first")
	refuse("a first entry signed by another key", nil, signRaw(t, "list-entry", first.Document, stranger.approval), "signature")
	_, err = remote.Begin(account, now, c.browser.device, c.browser.approval)
	requireRefused(t, "signer_kind", err)
	refuse("a list a browser began", nil, firstEntry(t, c.browser), "signer_kind")

	// The place of an entry.
	next := newActor(t, remote.KindPhone, remote.RoleViewer, "New phone", []int64{1})
	fine := add(good, next.device, c.pc)
	older := listed(t, c.pc, c.laptop)
	refuse("an entry that skips one", older, fine, "previous")
	refuse("an entry that is there already", good, good.Entries()[3], "previous")
	refuse("a second entry in the place of another", good, add(older, next.device, c.laptop), "fork")
	refuse("a second entry in the place of another, that would not hold there", good, signRaw(t, "list-entry", add(older, next.device, c.laptop).Document, stranger.approval), "previous")
	refuse("a sequence that skips one", good, resign(t, "list-entry", fine, c.pc.approval, `"sequence":5`, `"sequence":6`), "previous")
	last, _ := good.Newest()
	refuse("the last sequence and another previous one", good, resign(t, "list-entry", fine, c.pc.approval, last.String(), c.pc.id().String()), "previous")
	refuse("a later entry without a previous one", good, resign(t, "list-entry", fine, c.pc.approval, `"previous":"`+last.String()+`",`, ""), "previous")
	refuse("another account's entry", good, resign(t, "list-entry", fine, c.pc.approval, "user/1000", "user/1001"), "account")
	refuse("another version", good, resign(t, "list-entry", fine, c.pc.approval, `"v":1}`, `"v":2}`), "version")
	refuse("an unknown thing to do", good, resign(t, "list-entry", fine, c.pc.approval, `"op":"add"`, `"op":"put"`), "form")

	// Who signs.
	refuse("a signer that is not listed", good, add(good, next.device, stranger), "signer")
	afterRemoval := remove(removed, c.phone.id(), c.laptop)
	refuse("a signer that was removed", removed, afterRemoval, "signer")
	refuse("a browser that signs", good, add(good, next.device, c.browser), "signer_kind")
	refuse("a signature by the identity key", good, signRaw(t, "list-entry", fine.Document, c.pc.identity), "signature")
	refuse("no signature", good, remote.Signed{Document: fine.Document, Signature: []byte{}}, "signature")
	refuse("a signature made for another purpose", good, signRaw(t, "send-approval", fine.Document, c.pc.approval), "signature")
	refuse("a signature of 63 bytes", good, remote.Signed{Document: fine.Document, Signature: fine.Signature[:63]}, "signature")

	order := elliptic.P256().Params().N.FillBytes(make([]byte, 32))
	for _, bad := range []struct {
		name string
		r, s []byte
	}{
		{"a signature whose r is 0", make([]byte, 32), fine.Signature[32:]},
		{"a signature whose s is 0", fine.Signature[:32], make([]byte, 32)},
		{"a signature whose r is the order of the curve", order, fine.Signature[32:]},
		{"a signature whose s is the order of the curve", fine.Signature[:32], order},
	} {
		refuse(bad.name, good, remote.Signed{Document: fine.Document, Signature: slices.Concat(bad.r, bad.s)}, "signature")
	}

	// The form of the device in an entry.
	refuse("a device with an unknown member", good, resign(t, "list-entry", fine, c.pc.approval, `"kind":"phone"`, `"kind":"phone","length":1`), "form")
	refuse("a device with a repeated member", good, resign(t, "list-entry", fine, c.pc.approval, `"kind":"phone"`, `"kind":"phone","kind":"phone"`), "form")
	refuse("a removal that holds a device", good, resign(t, "list-entry", fine, c.pc.approval, `"op":"add"`, `"op":"remove"`), "form")
	refuse("a first entry whose device has an unknown member", nil, resign(t, "list-entry", first, c.pc.approval, `"kind":"pc"`, `"kind":"pc","length":1`), "form")
	refuse("a device without a member", good, resign(t, "list-entry", fine, c.pc.approval, `"kind":"phone",`, ""), "form")
	refuse("a device whose name has half a character", good, resign(t, "list-entry", fine, c.pc.approval, "New phone", `New \ud83d`), "form")

	// An origin has no limit of its own, so it fills an entry up.
	sized := func(origin int) remote.Signed {
		of := newActor(t, remote.KindBrowser, remote.RoleViewer, "Browser", []int64{2}, func(d *remote.Device) {
			d.ApprovalKey.Origin = "https://" + strings.Repeat("a", origin)
		})
		document, err := remote.Encode(of.device)
		require.NoError(t, err)
		last, _ := good.Newest()
		entry, err := remote.Encode(remote.Entry{Account: account, At: now, Device: document, Op: remote.OpAdd, Previous: &last, Sequence: 5, Signer: c.pc.id(), V: 1})
		require.NoError(t, err)
		return signRaw(t, "list-entry", entry, c.pc.approval)
	}
	room := remote.MaxDocument - len(sized(0).Document)
	full, err := remote.ReadList(account, good.Entries(), nil)
	require.NoError(t, err)
	require.NoError(t, full.Take(sized(room)))
	require.Len(t, full.Entries()[4].Document, 16384)
	accept("an entry of 16,384 bytes", full)
	refuse("an entry of 16,385 bytes", good, sized(room+1), "size")
	_, err = remote.Claim{Account: account, Session: strings.Repeat("s", remote.MaxDocument)}.Sign(c.pc.identity)
	requireRefused(t, "size", err)

	// Which device.
	refuse("a device that is listed", good, add(good, c.phone.device, c.pc), "device_known")
	refuse("a device that was removed before", removed, add(removed, c.laptop.device, c.pc), "device_known")
	refuse("removing a device that is not listed", good, remove(good, stranger.id(), c.pc), "device_unknown")
	many := listed(t, c.pc)
	for len(many.Devices()) < remote.MaxDevices {
		require.NoError(t, many.Take(add(many, newActor(t, remote.KindPhone, remote.RoleViewer, "Phone", []int64{1}).device, c.pc)))
	}
	refuse("a device too many", many, add(many, next.device, c.pc), "too_many")

	// The rules of a device.
	otherCurve, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	p384, err := x509.MarshalPKIXPublicKey(otherCurve.Public())
	require.NoError(t, err)
	viewer, host := remote.RoleViewer, remote.RoleHost
	for _, bad := range []struct {
		name   string
		kind   remote.Kind
		role   remote.Role
		suites []int64
		change func(*remote.Device)
	}{
		{"a phone that is a host", remote.KindPhone, host, []int64{1, 2}, nil},
		{"a phone without an approval key", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey = nil }},
		{"a phone with a passkey", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey = c.browser.device.ApprovalKey }},
		{"a phone whose key names another algorithm", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey.Alg = remote.AlgorithmWebAuthnES256 }},
		{"a phone whose key has a credential", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey.Credential = []byte("c") }},
		{"a phone whose key has an origin", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey.Origin = "https://example.org" }},
		{"a phone whose key has a site", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey.RPID = "example.org" }},
		{"a computer without an approval key", remote.KindPC, host, []int64{1, 2}, func(d *remote.Device) { d.ApprovalKey = nil }},
		{"a computer of no role", remote.KindPC, "", []int64{1, 2}, nil},
		{"a browser that is both", remote.KindBrowser, remote.RoleBoth, []int64{1, 2}, nil},
		{"a browser with a key that signs the list", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey = c.pc.device.ApprovalKey }},
		{"a device of an unknown kind", "watch", viewer, []int64{1}, nil},
		{"a host without the browsers' suite", remote.KindPC, host, []int64{1}, nil},
		{"a host without the phones' suite", remote.KindPC, host, []int64{2}, nil},
		{"a suite 0", remote.KindPhone, viewer, []int64{0, 1}, nil},
		{"nine suites", remote.KindPhone, viewer, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9}, nil},
		{"a name that hides a character", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.Name = "Phone\u200b" }},
		{"an identity key off the curve", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.IdentityKey = offCurve(d.IdentityKey) }},
		{"an identity key at infinity", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.IdentityKey = []byte{0} }},
		{"an approval key off the curve", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey.Key = offCurve(d.ApprovalKey.Key) }},
		{"an approval key that is compressed", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) {
			d.ApprovalKey.Key = append([]byte{2}, d.ApprovalKey.Key[1:33]...)
		}},
		{"a passkey with bytes after its key", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey.Key = append(d.ApprovalKey.Key, 0) }},
		{"a passkey whose key is written another way", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey.Key = shifted(d.ApprovalKey.Key) }},
		{"a passkey without its site", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey.RPID = "" }},
		{"a passkey without its origin", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey.Origin = "" }},
		{"a passkey without its credential", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey.Credential = nil }},
		{"a passkey with a credential of 1,024 bytes", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey.Credential = make([]byte, 1024) }},
		{"a passkey of another algorithm than its key", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey.Alg = remote.AlgorithmWebAuthnRS256 }},
		{"an RSA key of 1,024 bits", remote.KindBrowser, viewer, []int64{2}, withRSA(&rsa.PublicKey{N: new(big.Int).Rsh(rsaKey.N, 1024), E: 65537})},
		{"an RSA key of 4,097 bits", remote.KindBrowser, viewer, []int64{2}, withRSA(&rsa.PublicKey{N: new(big.Int).SetBit(rsaKey.N, 4096, 1), E: 65537})},
		{"a passkey on the curve P-384", remote.KindBrowser, viewer, []int64{2}, func(d *remote.Device) { d.ApprovalKey.Key = p384 }},
		{"an RSA key with the exponent 3", remote.KindBrowser, viewer, []int64{2}, withRSA(&rsa.PublicKey{N: rsaKey.N, E: 3})},
	} {
		var change []func(*remote.Device)
		if bad.change != nil {
			change = append(change, bad.change)
		}
		refuse(bad.name, good, add(good, newActor(t, bad.kind, bad.role, "Device", bad.suites, change...).device, c.pc), "device")
	}
	numbered := newActor(t, remote.KindPhone, viewer, "Phone", []int64{1})
	numbered.device.KeyDocument = numbered.keys(t, 1, 0)
	refuse("a first key document with the key number 0", good, add(good, numbered.device, c.pc), "device")
	swapped := next.device
	swapped.KeyDocument = stranger.device.KeyDocument
	refuse("a key document of another device", good, add(good, swapped, c.pc), "device")
	for _, bad := range []struct {
		name   string
		suites []int64
	}{{"a key document that lacks a suite", []int64{1, 3}}, {"a suite named twice", []int64{1, 1}}, {"no suite", []int64{}}} {
		device := next.device
		device.Suites = bad.suites
		refuse(bad.name, good, add(good, device, c.pc), "device")
	}

	refuse("a device whose key document has an unknown member beside its two", good, resign(t, "list-entry", fine, c.pc.approval, `"keyDocument":{`, `"keyDocument":{"a":1,`), "form")

	shorter, err := remote.ReadList(account, good.Entries()[:3], nil)
	require.NoError(t, err)
	third, _ := shorter.Newest()
	made.After = []afterCase{
		{"the same list", last, good.Entries(), ""},
		{"a list that went on", third, good.Entries(), ""},
		{"a list that ends before", last, shorter.Entries(), "older"},
		{"another list", last, listed(t, stranger).Entries(), "older"},
	}

	file := vectors(t, "list.json", made)
	for _, tc := range file.After {
		t.Run("after/"+tc.Name, func(t *testing.T) {
			l, err := remote.ReadList(file.Account, tc.Entries, nil)
			require.NoError(t, err)
			requireRefused(t, tc.Refused, l.GoesOnFrom(tc.Last))
		})
	}
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			before := tc.Entries[:len(tc.Entries)-1]
			if tc.Refused == "" {
				before = tc.Entries
			}
			_, err := remote.ReadList(file.Account, tc.Entries, nil)
			requireRefused(t, tc.Refused, err)
			if len(before) == 0 {
				return
			}
			l, err := remote.ReadList(file.Account, before, nil)
			require.NoError(t, err)
			if tc.Refused != "" {
				entry := tc.Entries[len(before)]
				require.Error(t, l.Take(entry))
				// garam calls no entry a fork.
				atGaram := tc.Refused
				if atGaram == "fork" {
					atGaram = "previous"
				}
				requireRefused(t, atGaram, l.Append(entry))
			}
			newest, sequence := l.Newest()
			require.Equal(t, tc.Newest, newest)
			require.Equal(t, int64(len(before)), sequence)
			require.Equal(t, tc.ID, l.ID())
			require.Equal(t, tc.Devices, l.Devices())
		})
	}
}

// firstEntry is a first entry of a, whatever a is.
func firstEntry(t *testing.T, a actor) remote.Signed {
	t.Helper()
	device, err := remote.Encode(a.device)
	require.NoError(t, err)
	document, err := remote.Encode(remote.Entry{Account: account, At: now, Device: device, Op: remote.OpAdd, Sequence: 1, Signer: a.id(), V: 1})
	require.NoError(t, err)
	return signRaw(t, "list-entry", document, a.approval)
}

func offCurve(key []byte) []byte {
	moved := append([]byte(nil), key...)
	moved[64] ^= 1
	return moved
}

// shifted writes the point of a P-256 key one bit further on, with an
// unused bit at its end, which some parsers read as the same key.
func shifted(spki []byte) []byte {
	moved := append([]byte(nil), spki...)
	at := len(moved) - 65
	moved[at-1] = 1
	for i := at; i < len(moved); i++ {
		moved[i] <<= 1
		if i+1 < len(moved) {
			moved[i] |= spki[i+1] >> 7
		}
	}
	return moved
}

func TestReadList_Accounts(t *testing.T) {
	_, err := remote.ReadList(account, nil, nil)
	requireRefused(t, "first", err)
	for name, valid := range map[string]bool{
		strings.Repeat("a", 200): true, strings.Repeat("a", 201): false, "": false, "a b": false, "a\u00e9": false,
	} {
		signed, err := remote.KeyDocument{Keys: []remote.ReceivingKey{}}.Sign(newKey(t))
		require.NoError(t, err)
		_, err = remote.Begin(name, now, remote.Device{Suites: []int64{1}, KeyDocument: signed}, newKey(t))
		if valid {
			requireRefused(t, "device", err)
		} else {
			requireRefused(t, "account", err)
		}
	}
}

func TestList_GoesOnFromTheLastEntryTaken(t *testing.T) {
	c := newCast(t, 2)
	l := listed(t, c.pc, c.phone)
	last, _ := l.Newest()
	require.NoError(t, listed(t, c.pc).GoesOnFrom(l.ID()))
	require.NoError(t, l.GoesOnFrom(last))
	older, err := remote.ReadList(account, l.Entries()[:1], nil)
	require.NoError(t, err)
	requireRefused(t, "older", older.GoesOnFrom(last))
}

type leavingVectors struct {
	Account string          `json:"account"`
	Entries []remote.Signed `json:"entries"`
	Cases   []struct {
		Name    string        `json:"name"`
		Leaving remote.Signed `json:"leaving"`
		Device  remote.Hash   `json:"device"`
		Refused string        `json:"refused,omitempty"`
	} `json:"cases"`
}

// The leaving is the smallest document, so the ways a document can be
// written wrongly are tried on it.
func TestLeave_Vectors(t *testing.T) {
	c := newCast(t, 3)
	l := listed(t, c.pc, c.phone, c.browser)
	entry, _ := l.Newest()
	made := leavingVectors{Account: account, Entries: l.Entries()}
	add := func(name string, leaving remote.Signed, of actor, refused string) {
		made.Cases = append(made.Cases, struct {
			Name    string        `json:"name"`
			Leaving remote.Signed `json:"leaving"`
			Device  remote.Hash   `json:"device"`
			Refused string        `json:"refused,omitempty"`
		}{name, leaving, of.id(), refused})
	}
	good, err := remote.Leaving{Account: account, Device: c.browser.id(), Entry: entry}.Sign(c.browser.identity)
	require.NoError(t, err)
	add("a browser leaves", good, c.browser, "")
	change := func(name, refused string, oldNew ...string) {
		add(name, resign(t, "leaving", good, c.browser.identity, oldNew...), c.browser, refused)
	}
	change("white space", "form", `{"account"`, `{ "account"`)
	change("a line break at the end", "form", `}`, "}\n")
	change("members in another order", "form", `"account":"`+account+`",`, "", `,"v":1`, `,"account":"`+account+`","v":1`)
	change("a repeated member", "form", `"v":1`, `"v":1,"v":1`)
	change("an unknown member", "form", `"v":1`, `"v":1,"z":1`)
	change("a missing member", "form", `"entry":"`+entry.String()+`",`, "")
	change("a member in capitals", "form", `"account"`, `"Account"`)
	change("an escape that is not needed", "form", "grn:", `\u0067rn:`)
	change("a number that is written otherwise", "form", `"v":1`, `"v":1.0`)
	change("a hash with padding", "form", entry.String(), entry.String()+"=")
	change("a hash with unused bits", "form", entry.String(), unusedBits(entry.String()))
	change("a hash that is too short", "form", entry.String(), entry.String()[:42])
	change("half a character", "form", "grn:", `grn\ud83d:`)
	change("bytes that are not UTF-8", "form", "grn:", "gr\xff:")
	change("version 2", "version", `"v":1`, `"v":2`)
	change("version 2 with a member of its own", "version", `"v":1`, `"new":true,"v":2`)
	change("no version", "form", `,"v":1`, "")
	change("over the size", "size", "user/1000", strings.Repeat("1", remote.MaxDocument))
	change("another account", "account", "user/1000", "user/1001")
	change("another device's entry", "device", entry.String(), l.ID().String())
	change("an entry that is not there", "device", entry.String(), c.phone.id().String())
	add("signed by another key", signRaw(t, "leaving", good.Document, c.phone.identity), c.browser, "signature")
	add("signed for another purpose", signRaw(t, "session", good.Document, c.browser.identity), c.browser, "signature")
	ofPhone := remote.PurposeListEntry.Hash(l.Entries()[1].Document)
	phone, err := remote.Leaving{Account: account, Device: c.phone.id(), Entry: ofPhone}.Sign(c.phone.identity)
	require.NoError(t, err)
	add("a phone does not leave so", phone, c.phone, "device")
	gone, err := remote.Leaving{Account: account, Device: c.laptop.id(), Entry: entry}.Sign(c.laptop.identity)
	require.NoError(t, err)
	add("a device that is not listed", gone, c.laptop, "device_unknown")

	file := vectors(t, "leaving.json", made)
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			l, err := remote.ReadList(file.Account, file.Entries, nil)
			require.NoError(t, err)
			requireRefused(t, tc.Refused, l.Leave(tc.Leaving))
			require.Equal(t, tc.Refused == "", l.Left(tc.Device))
			require.Len(t, l.Devices(), 3, "a leaving is no entry")
		})
	}
}

// unusedBits sets a bit of the last character that no byte holds.
func unusedBits(hash string) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	last := strings.IndexByte(alphabet, hash[42])
	return hash[:42] + string(alphabet[last+1])
}

func TestList_ABrowserThatLeftIsRemovedByAnEntry(t *testing.T) {
	c := newCast(t, 4)
	l := listed(t, c.pc, c.browser)
	entry, _ := l.Newest()
	leaving, err := remote.Leaving{Account: account, Device: c.browser.id(), Entry: entry}.Sign(c.browser.identity)
	require.NoError(t, err)
	require.NoError(t, l.Leave(leaving))
	_, ok := l.Device(c.browser.id())
	require.True(t, ok, "it is still in the list")
	_, ok = l.Reachable(c.browser.id())
	require.False(t, ok)
	_, ok = l.Reachable(c.pc.id())
	require.True(t, ok)
	_, ok = l.Reachable(c.phone.id())
	require.False(t, ok)
	again, err := remote.ReadList(account, l.Entries(), l.Leavings())
	require.NoError(t, err)
	require.True(t, again.Left(c.browser.id()))
	wrong := signRaw(t, "leaving", leaving.Document, c.pc.identity)
	_, err = remote.ReadList(account, l.Entries(), []remote.Signed{wrong})
	requireRefused(t, "signature", err)
	removal, err := l.SignRemove(c.browser.id(), now, c.pc.id(), c.pc.approval)
	require.NoError(t, err)
	require.NoError(t, l.Take(removal))
	require.Equal(t, []remote.Hash{c.pc.id()}, l.Devices())
	require.False(t, l.Left(c.browser.id()))
	require.Empty(t, l.Leavings())
	_, err = remote.ReadList(account, l.Entries(), []remote.Signed{leaving})
	require.NoError(t, err, "the leaving of a browser that was removed since is passed over")
	never := resign(t, "leaving", leaving, c.browser.identity, c.browser.id().String(), c.phone.id().String())
	_, err = remote.ReadList(account, l.Entries(), []remote.Signed{never})
	requireRefused(t, "device_unknown", err)
	without, err := remote.ReadList(account, l.Entries(), nil)
	require.NoError(t, err, "a device that never saw the leaving takes the same entries")
	require.Equal(t, l.Devices(), without.Devices())
}

func TestList_GivesNothingAwayThatChangesIt(t *testing.T) {
	c := newCast(t, 17)
	l := listed(t, c.pc, c.browser)
	entry, _ := l.Newest()
	leaving, err := remote.Leaving{Account: account, Device: c.browser.id(), Entry: entry}.Sign(c.browser.identity)
	require.NoError(t, err)
	require.NoError(t, l.Leave(leaving))
	whole := func() string {
		b, err := json.Marshal([]any{l.Entries(), l.Leavings(), l.Devices()})
		require.NoError(t, err)
		device, _ := l.Device(c.browser.id())
		d, err := json.Marshal(device)
		require.NoError(t, err)
		return string(b) + string(d)
	}
	before := whole()
	device, _ := l.Device(c.browser.id())
	device.IdentityKey[1] ^= 1
	device.ApprovalKey.Key[1] ^= 1
	device.ApprovalKey.Credential[0] ^= 1
	device.KeyDocument.Document[1] ^= 1
	device.KeyDocument.Signature[1] ^= 1
	device.Suites[0] = 9
	l.Entries()[0].Document[1] ^= 1
	l.Entries()[0].Signature[1] ^= 1
	l.Leavings()[0].Document[1] ^= 1
	leaving.Document[1] ^= 1
	l.Devices()[0] = c.phone.id()
	require.Equal(t, before, whole())

	given := l.Entries()
	taken, err := remote.ReadList(account, given, nil)
	require.NoError(t, err)
	given[0].Document[1] ^= 1
	require.Equal(t, l.Entries(), taken.Entries())
}

func TestBegin_GivesNoListWhereItIsRefused(t *testing.T) {
	c := newCast(t, 18)
	l, err := remote.Begin(account, now, c.browser.device, c.browser.approval)
	requireRefused(t, "signer_kind", err)
	require.Nil(t, l)
}
