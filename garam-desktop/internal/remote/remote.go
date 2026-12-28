// Package remote makes this PC one of the devices its owner uses their
// bots from, or with (ADR-0447, ADR-0457): its keys, the signed list it
// follows, how a device is approved and removed, and its one connection
// to garam. What is signed and checked is lib/remote's, by
// specs/remote-devices/spec.md, whose sections the comments name.
//
// Remote use is off until the person turns it on here. While it is off
// garam is asked nothing and no key is made.
package remote

import (
	"encoding/json"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

var (
	// ErrNoKeyring is a computer where no keyring answers. Remote use
	// cannot be turned on there, since the keys are kept nowhere else.
	ErrNoKeyring = errorx.New(errorx.KindUnavailable,
		"no Secret Service keyring answers on this computer, and remote use needs one for its keys")
	// ErrKeyringLocked is a keyring that is locked.
	ErrKeyringLocked = errorx.New(errorx.KindUnavailable, "the Secret Service keyring is locked")
	// ErrKeyring is a keyring that refused to keep, read or delete a key.
	ErrKeyring = errorx.New(errorx.KindUnavailable, "the Secret Service keyring refused")
	// ErrKeyGone is a key the keyring no longer holds. The PC then has to
	// be approved anew.
	ErrKeyGone = errorx.New(errorx.KindDataLoss, "the keyring no longer holds this PC's keys: approve this PC anew")

	// ErrOff is remote use that is off.
	ErrOff = errorx.New(errorx.KindFailedPrecondition, "remote use is off on this PC")
	// ErrStopped is remote use that stands still until the person
	// chooses, by GoOn or Forget.
	ErrStopped = errorx.New(errorx.KindFailedPrecondition, "remote use was stopped on this PC: choose how to go on")
	// ErrHasList is an account that has a list this PC is not in: another
	// device approves the PC, or the list is begun anew.
	ErrHasList = errorx.New(errorx.KindFailedPrecondition, "the account has devices already: approve this PC on one of them")
	// ErrOtherAccount is a sign-in of an account other than the list's.
	ErrOtherAccount = errorx.New(errorx.KindFailedPrecondition, "another account is signed in than the one whose devices this PC follows")
	// ErrOtherList is a garam whose list is not the one this PC follows.
	ErrOtherList = errorx.New(errorx.KindFailedPrecondition, "the account has begun another list of devices")
	// ErrEarlierCopy is a PC whose keys changed since what it holds: it
	// was put back to an earlier copy of itself.
	ErrEarlierCopy = errorx.New(errorx.KindDataLoss, "this PC was put back to an earlier copy: approve this PC anew")
	// ErrSignedOut is a sign-in that garam ended, as it does with that of
	// a device that is removed. Which of the two it was, the list says once
	// somebody signed in again: garam's answer alone deletes no key.
	ErrSignedOut = errorx.New(errorx.KindUnauthenticated,
		"the sign-in of this PC ended, and another device may have removed this PC: sign in again")
	// ErrClaimed is a sign-in that garam knows as another device, as where
	// that one's keys were lost. Only a new sign-in is a device of its own.
	ErrClaimed = errorx.New(errorx.KindFailedPrecondition, "this sign-in is another device's: sign out of garam and in again")
	// ErrBegun is a device that is in a list already.
	ErrBegun = errorx.New(errorx.KindFailedPrecondition, "this PC follows a list already")

	// ErrNoApproval is a time with no approval open.
	ErrNoApproval = errorx.New(errorx.KindNotFound, "no approval is open: begin it on a device you use")
	// ErrApprovalStep is a step the approval is not at.
	ErrApprovalStep = errorx.New(errorx.KindFailedPrecondition, "the approval is not at this step")
	// ErrSigning is a cancel that came after the signing began.
	ErrSigning = errorx.New(errorx.KindFailedPrecondition, "it is being signed and can no longer be canceled")
	// ErrWay is a way of approval that this PC cannot take with that
	// device, since it has no camera.
	ErrWay = errorx.New(errorx.KindInvalidArgument, "approve this device by two numbers")
)

// Stopped is why remote use stands still until the person chooses.
type Stopped string

// StoppedFork is a list that parted from the one this PC follows
// (Section 5.3).
const StoppedFork Stopped = "fork"

// StoppedEntry is an entry that a device named and garam's list does not
// have (Section 8.4, check 6).
const StoppedEntry Stopped = "entry"

// Use says whether remote use is on.
type Use struct {
	On      bool
	Stopped Stopped
	// By is the device that named the entry of a StoppedEntry.
	By format.Hash
	// Web says that this PC serves the browsers of the list.
	Web bool
	// Agreed is the latest time of this PC's clock while garam's agreed
	// with it, in milliseconds.
	Agreed int64
	// Claimed is the session of garam's that said last it is this PC.
	Claimed string
	// Removed is when another device removed this PC, zero where none
	// did since remote use was last turned on.
	Removed time.Time
}

// State is where a device of this PC stands.
type State string

const (
	// StateMade is a device that is in no list yet.
	StateMade State = "made"
	// StateListed is the device this PC is.
	StateListed State = "listed"
	// StateEnded is a device whose keys are still to be deleted.
	StateEnded State = "ended"
)

// Own is a device this PC is or was.
type Own struct {
	// Folder names where the keyring keeps its private keys.
	Folder  string
	State   State
	Account string
	// Device is its ID, and zero until its keys were made.
	Device format.Hash
	// Entry is the first entry of a list it begins, before garam took it.
	Entry *format.Signed
}

// Receiving is one of this PC's receiving keys, without the key.
type Receiving struct {
	Number int64
	Made   time.Time
	// Replaced is when a newer one took its place, zero for the one in
	// use.
	Replaced time.Time
}

// Entry is one entry of the list a device follows.
type Entry struct {
	format.Signed
	// Told is false for one that added a device the person has not yet
	// said they saw.
	Told bool
}

// Followed is the list a device follows, as it is stored.
type Followed struct {
	Entries  []Entry
	Leavings []format.Signed
}

// Document is the last key document taken of a device.
type Document struct {
	Device format.Hash
	Signed format.Signed
	// Published is false for this PC's own that garam has yet to take.
	Published bool
}

// Listed is one device of the list, as a screen shows it.
type Listed struct {
	ID   format.Hash
	Name string
	Kind format.Kind
	Role format.Role
	// Self is this PC.
	Self bool
	// Left is a browser that signed out.
	Left bool
	// Added is when it was added, and By the device that approved it.
	Added time.Time
	By    format.Hash
	// New is one the person has not yet said they saw.
	New bool
	// Released is a browser that this PC serves no more, for 30 days
	// without use.
	Released bool
	// LimitedAt is when this PC last found a browser at a limit of
	// messages, zero for never.
	LimitedAt time.Time
}

// Status is how remote use stands.
type Status struct {
	Use
	// Connected says that garam sends this PC what is sealed to it.
	Connected bool
	// Problem is why it is not connected, nil where it is or where remote
	// use is off.
	Problem error
	// ClockWrong says that this PC's clock and garam's are more than 5
	// minutes apart.
	ClockWrong bool
	Devices    []Listed
}

// Act is what the person is asked to confirm with the system's password.
type Act struct {
	Kind ActKind
	// Devices are those it is about: the one that is added, or those that
	// are removed.
	Devices []format.Device
	// Left are browsers that signed out, which are removed with it
	// (Section 5.6).
	Left []format.Device
	// Leaves are the devices of the list this PC follows, where the act
	// ends that and deletes this PC's keys for it.
	Leaves []format.Device
}

// ActKind is a kind of Act.
type ActKind string

// The acts that need the person.
const (
	ActTurnOn ActKind = "turn_on"
	// ActAnew begins a new list in the place of the account's, which ends
	// for every device in it.
	ActAnew ActKind = "begin_anew"
	ActJoin ActKind = "join"
	// ActLeave joins the account's list and leaves the one this PC
	// follows.
	ActLeave  ActKind = "leave_and_join"
	ActAdd    ActKind = "add"
	ActRemove ActKind = "remove"
	ActGoOn   ActKind = "go_on"
	ActForget ActKind = "forget"
)

// device is this PC's listed device with what it follows.
type device struct {
	Own
	list      *format.List
	entries   []Entry
	documents map[format.Hash]Document
	receiving []Receiving
}

// self is the device as its entry has it.
func (d device) self() (format.Device, bool) { return d.list.Device(d.Device) }

// document is the newest key document of a listed device: the last one
// taken, else the one of its entry.
func (d device) document(id format.Hash, of format.Device) format.Signed {
	if held, ok := d.documents[id]; ok {
		return held.Signed
	}
	return of.KeyDocument
}

// entryHash is what the list knows an entry by.
func entryHash(entry format.Signed) format.Hash { return format.PurposeListEntry.Hash(entry.Document) }

// read is what an entry of a list says. The list took it, so it is in
// its form.
func (e Entry) read() (format.Entry, error) {
	var of format.Entry
	return of, errorx.Wrap(json.Unmarshal(e.Document, &of), "read an entry of the list")
}
