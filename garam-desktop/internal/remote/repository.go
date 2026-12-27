package remote

import (
	"context"
	"time"

	format "github.com/garamsh/garam/lib/remote"
)

// Repository keeps what this PC knows of its devices, and none of their
// private keys.
type Repository interface {
	Use(ctx context.Context) (Use, error)
	// TurnOn records that remote use is on, with nothing stopped and no
	// removal.
	TurnOn(ctx context.Context) error
	TurnOff(ctx context.Context) error
	// Stop has remote use stand still until Go.
	Stop(ctx context.Context, why Stopped) error
	Go(ctx context.Context) error

	// Tries are the wrong numbers typed at this PC.
	Tries(ctx context.Context) (format.Tries, error)
	KeepTries(ctx context.Context, tries format.Tries) error

	// Devices are the devices in state.
	Devices(ctx context.Context, state State) ([]Own, error)
	// Make keeps a new device, before any key of it is made.
	Make(ctx context.Context, folder, account string) error
	// Identify keeps the ID of a device that is made, and the first entry
	// of the list it begins, nil where it joins one.
	Identify(ctx context.Context, folder string, id format.Hash, entry *format.Signed) error
	// List makes the device that was made the one this PC is, following
	// f, and turns remote use on. The one before has ended.
	List(ctx context.Context, folder string, f Followed, own Document) error
	// End ends a device: what it followed is deleted, and its keys are to
	// be. Where it was removed by another device, at, remote use is off.
	End(ctx context.Context, folder string, removed time.Time) error
	// Forget deletes a device that ended, once its keys are deleted.
	Forget(ctx context.Context, folder string) error

	// Followed is the list a device follows.
	Followed(ctx context.Context, folder string) (Followed, error)
	// Follow adds the entries that follow those kept, puts leavings in
	// place of those kept, and forgets the key documents of the devices
	// that are not in listed.
	Follow(ctx context.Context, folder string, added []Entry, leavings []format.Signed, listed []format.Hash) error
	// Told records that the person saw which devices were added, up to an
	// entry.
	Told(ctx context.Context, folder string, through int64) error
	Documents(ctx context.Context, folder string) ([]Document, error)
	KeepDocument(ctx context.Context, folder string, d Document) error

	// Receiving are the receiving keys of a device, by number.
	Receiving(ctx context.Context, folder string) ([]Receiving, error)
	// AddReceiving keeps the number of a key before the key is made.
	AddReceiving(ctx context.Context, folder string, r Receiving) error
	// Published records that garam has the device's own key document, whose
	// key is number: every key before it was replaced at.
	Published(ctx context.Context, folder string, id format.Hash, number int64, at time.Time) error
	// ForgetReceiving deletes the row of a key, once the key is deleted.
	ForgetReceiving(ctx context.Context, folder string, number int64) error
}
