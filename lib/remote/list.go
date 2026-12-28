package remote

import (
	"bytes"
	"crypto"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// MaxDevices is how many devices a list has at once.
const MaxDevices = 32

// Op is what an entry does.
type Op string

// The two things an entry does.
const (
	OpAdd    Op = "add"
	OpRemove Op = "remove"
)

// Entry is one entry of the list, which adds or removes one device.
type Entry struct {
	Account string `json:"account"`
	At      int64  `json:"at"`
	// Device is the Device an entry adds, or the ID of the one it
	// removes.
	Device json.RawMessage `json:"device"`
	Op     Op              `json:"op"`
	// Previous is nil for the first entry alone.
	Previous *Hash `json:"previous,omitempty"`
	Sequence int64 `json:"sequence"`
	// Signer is the device whose approval key signs.
	Signer Hash  `json:"signer"`
	V      int64 `json:"v"`
}

// List is the signed list of an owner's devices, as far as it was
// taken. Its zero value is no list: Begin and ReadList make one.
type List struct {
	account string
	entries []Signed
	hashes  []Hash
	listed  map[Hash]Device
	order   []Hash
	// known holds every device that was ever added.
	known map[Hash]bool
}

// Begin makes a list whose first entry adds device and is signed by its
// approval key. at is the time in milliseconds, as everywhere here.
func Begin(account string, at int64, device Device, approval crypto.Signer) (*List, error) {
	l := newList(account)
	entry, err := l.sign(OpAdd, device, at, device.ID(), approval)
	if err != nil {
		return nil, err
	}
	if err := l.Take(entry); err != nil {
		return nil, err
	}
	return l, nil
}

func newList(account string) *List {
	return &List{account: account, listed: map[Hash]Device{}, known: map[Hash]bool{}}
}

// ReadList takes entries, the first one first, of the list of account.
func ReadList(account string, entries []Signed) (*List, error) {
	l := newList(account)
	for _, entry := range entries {
		if err := l.Take(entry); err != nil {
			return nil, err
		}
	}
	if len(l.entries) == 0 {
		return nil, ErrFirst
	}
	return l, nil
}

// SignAdd makes the entry that adds the device an approval checked,
// signed by the approval key of the device that took part in it. It is
// not part of l until Take takes it. Where garam took another entry
// first, the person is asked again and it is signed anew, within the
// time of the approval.
func (l *List) SignAdd(newcomer Newcomer, now time.Time, approval crypto.Signer) (Signed, error) {
	if newcomer.approval == nil || !newcomer.approval.open(now) {
		return Signed{}, ErrEnded
	}
	return l.sign(OpAdd, newcomer.device, now.UnixMilli(), newcomer.by, approval)
}

// SignRemove makes the entry that removes the device id.
func (l *List) SignRemove(id Hash, at int64, signer Hash, approval crypto.Signer) (Signed, error) {
	return l.sign(OpRemove, id, at, signer, approval)
}

func (l *List) sign(op Op, device any, at int64, signer Hash, approval crypto.Signer) (Signed, error) {
	raw, err := Encode(device)
	if err != nil {
		return Signed{}, err
	}
	entry := Entry{
		Account: l.account, At: at, Device: raw, Op: op,
		Sequence: int64(len(l.entries)) + 1, Signer: signer, V: Version,
	}
	if n := len(l.hashes); n > 0 {
		entry.Previous = &l.hashes[n-1]
	}
	return signDocument(PurposeListEntry, entry, approval)
}

// Take adds a signed entry to l, on a device. An entry that is refused
// changes nothing. ErrFork says that the entry would have held in the
// place of one that l has, which only garam or a copied key can bring
// about, since garam gives out entries of one chain.
func (l *List) Take(entry Signed) error {
	err := l.Append(entry)
	if errors.Is(err, ErrPrevious) && l.forks(entry) {
		return ErrFork
	}
	return err
}

// Append adds a signed entry to l, at garam. Two devices may well sign
// on top of the same entry, so the later one is refused with
// ErrPrevious and is no fork: its device takes the new entries and asks
// its person again.
func (l *List) Append(entry Signed) error {
	e, err := l.check(entry)
	if err != nil {
		return err
	}
	if e.Op == OpAdd {
		var device Device
		if err := decodeInner(e.Device, &device); err != nil {
			return err
		}
		id := device.ID()
		l.listed[id], l.known[id] = device, true
		l.order = append(l.order, id)
	} else {
		var id Hash
		if err := decodeInner(e.Device, &id); err != nil {
			return err
		}
		delete(l.listed, id)
		l.order = slices.DeleteFunc(l.order, func(one Hash) bool { return one == id })
	}
	l.entries = append(l.entries, entry.clone())
	l.hashes = append(l.hashes, PurposeListEntry.Hash(entry.Document))
	return nil
}

func (l *List) check(entry Signed) (Entry, error) {
	var e Entry
	if err := decode(entry.Document, &e); err != nil {
		return Entry{}, err
	}
	if e.Account != l.account || !validAccount(e.Account) {
		return Entry{}, ErrAccount
	}
	if len(l.entries) == 0 {
		return e, l.checkFirst(entry, e)
	}
	if e.Previous == nil || *e.Previous != l.hashes[len(l.hashes)-1] || e.Sequence != int64(len(l.entries))+1 {
		return Entry{}, ErrPrevious
	}
	signer, ok := l.listed[e.Signer]
	switch {
	case !ok:
		return Entry{}, ErrSigner
	case !verify(PurposeListEntry, entry.Document, entry.Signature, signer.ApprovalKey.Key):
		return Entry{}, ErrSignature
	}
	switch e.Op {
	case OpAdd:
		var device Device
		if err := decodeInner(e.Device, &device); err != nil {
			return Entry{}, err
		}
		if err := device.check(l.account); err != nil {
			return Entry{}, err
		}
		if l.known[device.ID()] {
			return Entry{}, ErrDeviceKnown
		}
		if len(l.listed) >= MaxDevices {
			return Entry{}, ErrTooMany
		}
	case OpRemove:
		var id Hash
		if err := decodeInner(e.Device, &id); err != nil {
			return Entry{}, err
		}
		if _, ok := l.listed[id]; !ok {
			return Entry{}, ErrDeviceUnknown
		}
	default:
		return Entry{}, ErrForm
	}
	return e, nil
}

func (l *List) checkFirst(entry Signed, e Entry) error {
	var device Device
	if e.Sequence != 1 || e.Previous != nil || e.Op != OpAdd {
		return ErrFirst
	}
	if err := decodeInner(e.Device, &device); err != nil {
		return err
	}
	if err := device.check(l.account); err != nil {
		return err
	}
	switch {
	case e.Signer != device.ID():
		return ErrFirst
	case !verify(PurposeListEntry, entry.Document, entry.Signature, device.ApprovalKey.Key):
		return ErrSignature
	}
	return nil
}

// forks says whether an entry that does not go on from the last one
// would have been taken in another's place.
func (l *List) forks(entry Signed) bool {
	var e Entry
	if decode(entry.Document, &e) != nil || l.Has(PurposeListEntry.Hash(entry.Document)) {
		return false
	}
	at := -1
	if e.Previous != nil {
		at = slices.Index(l.hashes, *e.Previous)
	}
	then := newList(l.account)
	for _, one := range l.entries[:at+1] {
		if then.Append(one) != nil {
			return false
		}
	}
	return then.Append(entry) == nil
}

// decodeInner reads a member that has more than one type. The document
// it is of was compared with its one form without looking into it, so
// that is done here.
func decodeInner(raw json.RawMessage, to any) error {
	read := json.NewDecoder(bytes.NewReader(raw))
	read.DisallowUnknownFields()
	if err := read.Decode(to); err != nil {
		return ErrForm
	}
	again, err := Encode(to)
	if err != nil || !bytes.Equal(again, raw) {
		return ErrForm
	}
	return nil
}

// ID is the hash of the first entry.
func (l *List) ID() Hash { return l.hashes[0] }

// Newest is the hash of the last entry and its sequence.
func (l *List) Newest() (Hash, int64) { return l.hashes[len(l.hashes)-1], int64(len(l.hashes)) }

// Has says whether l has the entry of that hash.
func (l *List) Has(hash Hash) bool { return slices.Contains(l.hashes, hash) }

// GoesOnFrom refuses a list that does not hold the last entry a device
// took before.
func (l *List) GoesOnFrom(last Hash) error {
	if !l.Has(last) {
		return ErrOlder
	}
	return nil
}

// Entries are the entries as they were signed.
func (l *List) Entries() []Signed {
	entries := make([]Signed, len(l.entries))
	for i, entry := range l.entries {
		entries[i] = entry.clone()
	}
	return entries
}

// Device is the listed device of that ID, and whether there is one:
// ask before anything is sealed to a device or opened from it.
func (l *List) Device(id Hash) (Device, bool) {
	device, ok := l.listed[id]
	return device.clone(), ok
}

// Devices are the IDs of the listed devices, in the order they were
// added.
func (l *List) Devices() []Hash { return slices.Clone(l.order) }
