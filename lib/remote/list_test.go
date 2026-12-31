package remote_test

import (
	"crypto/elliptic"
	"encoding/json"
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
	good := listed(t, c.pc, c.laptop, c.phone, c.tablet)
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
	accept("two computers and two phones", good)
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
	browser := newActor(t, "browser", remote.RoleViewer, "Browser", []int64{2})
	_, err := remote.Begin(account, now, browser.device, browser.approval)
	requireRefused(t, "device", err)
	refuse("a list a browser began", nil, firstEntry(t, browser), "device")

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

	// A suite nobody knows has no limit on their number in a key
	// document, so such suites and the name fill an entry up to size.
	sized := func(size int) remote.Signed {
		of := newActor(t, remote.KindPhone, remote.RoleViewer, "P", []int64{1})
		last, _ := good.Newest()
		entry := func() []byte {
			device, err := remote.Encode(of.device)
			require.NoError(t, err)
			entry, err := remote.Encode(remote.Entry{Account: account, At: now, Device: device, Op: remote.OpAdd, Previous: &last, Sequence: 5, Signer: c.pc.id(), V: 1})
			require.NoError(t, err)
			return entry
		}
		keys := of.receivingKeys(1)
		for suite := int64(1000); size-len(entry()) > 60; suite++ {
			keys[0].Suites = append(keys[0].Suites, suite)
			signed, err := remote.KeyDocument{Account: account, At: now, Device: of.id(), Sequence: 1, Keys: keys}.Sign(of.identity)
			require.NoError(t, err)
			of.device.KeyDocument = signed
		}
		of.device.Name += strings.Repeat("a", size-len(entry()))
		document := entry()
		require.Len(t, document, size)
		return signRaw(t, "list-entry", document, c.pc.approval)
	}
	full, err := remote.ReadList(account, good.Entries())
	require.NoError(t, err)
	require.NoError(t, full.Take(sized(remote.MaxDocument)))
	require.Len(t, full.Entries()[4].Document, 16384)
	accept("an entry of 16,384 bytes", full)
	refuse("an entry of 16,385 bytes", good, sized(remote.MaxDocument+1), "size")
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
		{"a phone whose key names another algorithm", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey.Alg = "webauthn-es256" }},
		{"a computer without an approval key", remote.KindPC, host, []int64{1, 2}, func(d *remote.Device) { d.ApprovalKey = nil }},
		{"a computer of no role", remote.KindPC, "", []int64{1, 2}, nil},
		{"a browser, which is no kind of device", "browser", viewer, []int64{2}, nil},
		{"a device of an unknown kind", "watch", viewer, []int64{1}, nil},
		{"a host without suite 2", remote.KindPC, host, []int64{1}, nil},
		{"a host without suite 1", remote.KindPC, host, []int64{2}, nil},
		{"a suite 0", remote.KindPhone, viewer, []int64{0, 1}, nil},
		{"nine suites", remote.KindPhone, viewer, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9}, nil},
		{"a name that hides a character", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.Name = "Phone\u200b" }},
		{"an identity key off the curve", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.IdentityKey = offCurve(d.IdentityKey) }},
		{"an identity key at infinity", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.IdentityKey = []byte{0} }},
		{"an approval key off the curve", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) { d.ApprovalKey.Key = offCurve(d.ApprovalKey.Key) }},
		{"an approval key that is compressed", remote.KindPhone, viewer, []int64{1}, func(d *remote.Device) {
			d.ApprovalKey.Key = append([]byte{2}, d.ApprovalKey.Key[1:33]...)
		}},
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

	shorter, err := remote.ReadList(account, good.Entries()[:3])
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
			l, err := remote.ReadList(file.Account, tc.Entries)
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
			_, err := remote.ReadList(file.Account, tc.Entries)
			requireRefused(t, tc.Refused, err)
			if len(before) == 0 {
				return
			}
			l, err := remote.ReadList(file.Account, before)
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

func TestReadList_Accounts(t *testing.T) {
	_, err := remote.ReadList(account, nil)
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
	older, err := remote.ReadList(account, l.Entries()[:1])
	require.NoError(t, err)
	requireRefused(t, "older", older.GoesOnFrom(last))
}

// unusedBits sets a bit of the last character that no byte holds.
func unusedBits(hash string) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	last := strings.IndexByte(alphabet, hash[42])
	return hash[:42] + string(alphabet[last+1])
}

func TestList_GivesNothingAwayThatChangesIt(t *testing.T) {
	c := newCast(t, 17)
	l := listed(t, c.pc, c.tablet)
	whole := func() string {
		b, err := json.Marshal([]any{l.Entries(), l.Devices()})
		require.NoError(t, err)
		device, _ := l.Device(c.tablet.id())
		d, err := json.Marshal(device)
		require.NoError(t, err)
		return string(b) + string(d)
	}
	before := whole()
	device, _ := l.Device(c.tablet.id())
	device.IdentityKey[1] ^= 1
	device.ApprovalKey.Key[1] ^= 1
	device.KeyDocument.Document[1] ^= 1
	device.KeyDocument.Signature[1] ^= 1
	device.Suites[0] = 9
	l.Entries()[0].Document[1] ^= 1
	l.Entries()[0].Signature[1] ^= 1
	l.Devices()[0] = c.phone.id()
	require.Equal(t, before, whole())

	given := l.Entries()
	taken, err := remote.ReadList(account, given)
	require.NoError(t, err)
	given[0].Document[1] ^= 1
	require.Equal(t, l.Entries(), taken.Entries())
}

func TestBegin_GivesNoListWhereItIsRefused(t *testing.T) {
	c := newCast(t, 18)
	l, err := remote.Begin(account, now, c.pc.device, c.phone.approval)
	requireRefused(t, "signature", err)
	require.Nil(t, l)
}
