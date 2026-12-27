package remote

import (
	"cmp"
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// listed are the devices of the list, as a screen shows them.
func (d device) listed() ([]Listed, error) {
	added := map[format.Hash]Listed{}
	for _, entry := range d.entries {
		of, err := entry.read()
		if err != nil {
			return nil, err
		}
		if of.Op != format.OpAdd {
			continue
		}
		var one format.Device
		if err := json.Unmarshal(of.Device, &one); err != nil {
			return nil, errorx.Wrap(err, "read a device of the list")
		}
		added[one.ID()] = Listed{
			ID: one.ID(), Name: one.Name, Kind: one.Kind, Role: one.Role,
			Self: one.ID() == d.Device, Left: d.list.Left(one.ID()),
			Added: time.UnixMilli(of.At), By: of.Signer, New: !entry.Told,
		}
	}
	devices := make([]Listed, 0, len(added))
	for _, id := range d.list.Devices() {
		devices = append(devices, added[id])
	}
	return devices, nil
}

// additions are the numbers, in the list, of the entries that added
// device.
func (d device) additions(device format.Hash) ([]int64, error) {
	var numbers []int64
	for i, entry := range d.entries {
		of, err := entry.read()
		if err != nil {
			return nil, err
		}
		if of.Op != format.OpAdd {
			continue
		}
		var one format.Device
		if err := json.Unmarshal(of.Device, &one); err != nil {
			return nil, errorx.Wrap(err, "read a device of the list")
		}
		if one.ID() == device {
			numbers = append(numbers, int64(i)+1)
		}
	}
	return numbers, nil
}

// follow takes the entries garam has after the last one d has, at the
// place garam names, and keeps them (Section 5.3). change is held. It
// answers ErrOff where they removed this PC, whose keys are then
// deleted, and ErrStopped where they are of a list that parted from this
// one.
func (s *service) follow(ctx context.Context, d *device, at Place) error {
	if at.ID != d.list.ID() {
		return ErrOtherList
	}
	if err := s.still(ctx, *d); err != nil {
		return err
	}
	hash, sequence := d.list.Newest()
	if at.Hash == hash {
		return nil
	}
	var taken []Entry
	var refused error = format.ErrPrevious
	if !d.list.Has(at.Hash) {
		entries, err := s.relay.Entries(ctx, at.ID, sequence)
		if err != nil {
			return err
		}
		taken, refused = s.takeEntries(ctx, d, entries)
		if refused == nil && !d.list.Has(at.Hash) {
			refused = format.ErrPrevious
		}
	}
	if errors.Is(refused, format.ErrPrevious) {
		refused = s.judge(ctx, *d)
	}
	// What garam gave out is acted on to its end, also where the call that
	// asked for it is over.
	ctx = context.WithoutCancel(ctx)
	// What held is kept also where something after it did not: a removal
	// counts from the entry on.
	if len(taken) > 0 {
		if err := s.repository.Follow(ctx, d.Folder, taken, d.list.Leavings(), d.list.Devices()); err != nil {
			return err
		}
		if _, still := d.self(); still {
			if err := s.confirmList(ctx, *d, taken); err != nil {
				return err
			}
		}
	}
	if errors.Is(refused, format.ErrFork) {
		if err := s.repository.Stop(ctx, StoppedFork); err != nil {
			return err
		}
		s.look()
		return ErrStopped
	}
	return cmp.Or(s.still(ctx, *d), refused)
}

// still answers nil while the list that is kept here names this PC. Else
// it ends the device, also where the app had no time to as it took the
// removal, and answers ErrOff. change is held.
func (s *service) still(ctx context.Context, d device) error {
	if _, ok := d.self(); ok {
		return nil
	}
	return s.removed(context.WithoutCancel(ctx), d)
}

// takeEntries has d take entries, and answers those it took and why it
// took no more.
func (s *service) takeEntries(ctx context.Context, d *device, entries []format.Signed) ([]Entry, error) {
	var taken []Entry
	for _, signed := range entries {
		if err := d.list.Take(signed); err != nil {
			s.log.WarnContext(ctx, "an entry of the list of devices was refused", "err", err)
			return taken, err
		}
		entry := Entry{Signed: signed}
		of, err := entry.read()
		if err != nil {
			return taken, err
		}
		entry.Told = of.Op != format.OpAdd
		d.entries = append(d.entries, entry)
		taken = append(taken, entry)
	}
	return taken, nil
}

// judge reads garam's whole list where it does not go on from d's:
// ErrFork where it parted from it, ErrOlder where it ends earlier, and
// nil where it ends as d's does, since garam was asked before d's grew.
func (s *service) judge(ctx context.Context, d device) error {
	whole, err := s.relay.Entries(ctx, d.list.ID(), 0)
	if err != nil {
		return err
	}
	newest, _ := d.list.Newest()
	var older error = format.ErrOlder
	for _, entry := range whole {
		hash := entryHash(entry)
		if hash == newest {
			older = nil
		}
		if d.list.Has(hash) {
			continue
		}
		// One that would go on from the last entry was not given as such,
		// so garam's answers do not agree.
		if err := d.list.Take(entry); err != nil {
			return err
		}
		return format.ErrPrevious
	}
	return older
}

// removed ends the device this PC was. The person is told where another
// device did it.
func (s *service) removed(ctx context.Context, d device) error {
	at := s.now()
	for _, entry := range slices.Backward(d.entries) {
		removes, by, err := entry.removes(d.Device)
		if err != nil {
			return err
		}
		if removes {
			if by == d.Device {
				at = time.Time{}
			}
			break
		}
	}
	if err := s.end(ctx, d.Folder, at); err != nil {
		return err
	}
	s.look()
	return ErrOff
}

// removes says whether the entry removes the device id, and by whom.
func (e Entry) removes(id format.Hash) (bool, format.Hash, error) {
	of, err := e.read()
	if err != nil || of.Op != format.OpRemove {
		return false, format.Hash{}, err
	}
	var device format.Hash
	if err := json.Unmarshal(of.Device, &device); err != nil {
		return false, format.Hash{}, errorx.Wrap(err, "read whom an entry of the list removes")
	}
	return device == id, of.Signer, nil
}

// take follows the list to where garam says it stands.
func (s *service) take(ctx context.Context, at Place) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx)
	if err != nil {
		return err
	}
	return s.follow(ctx, &d, at)
}

// leave takes a browser's leaving (Section 5.6).
func (s *service) leave(ctx context.Context, d *device, leaving format.Signed) error {
	if err := d.list.Leave(leaving); err != nil {
		return err
	}
	return s.repository.Follow(ctx, d.Folder, nil, d.list.Leavings(), d.list.Devices())
}

// learn takes the key documents and leavings garam has. One that does
// not hold is passed over, and the last one taken stays.
func (s *service) learn(ctx context.Context) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx)
	if err != nil {
		return err
	}
	known, err := s.relay.Known(ctx)
	if err != nil {
		return err
	}
	for _, one := range known {
		of, ok := d.list.Device(one.Device)
		if !ok {
			continue
		}
		if one.Leaving != nil && !d.list.Left(one.Device) {
			if err := s.leave(ctx, &d, *one.Leaving); err != nil {
				s.log.WarnContext(ctx, "a browser's leaving was refused", "device", one.Device, "err", err)
			}
		}
		held := d.document(one.Device, of)
		if slices.Equal(held.Document, one.Document.Document) {
			continue
		}
		_, err := format.NextKeyDocument(held, one.Document, d.Account, of)
		switch {
		case one.Device == d.Device && (err == nil || errors.Is(err, format.ErrSequenceSame) || errors.Is(err, format.ErrDevice)):
			// It is signed by this PC, which does not know it: a later one,
			// or one that names other keys than its own.
			return ErrEarlierCopy
		case one.Device == d.Device && errors.Is(err, format.ErrSequenceLow):
			if err := s.publish(ctx, d.documents[d.Device]); err != nil {
				return err
			}
		case err != nil:
			s.log.WarnContext(ctx, "a device's key document was refused", "device", one.Device, "err", err)
		default:
			if err := s.repository.KeepDocument(ctx, d.Folder, Document{Device: one.Device, Signed: one.Document, Published: true}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Remove implements Service.
func (s *service) Remove(ctx context.Context, id format.Hash) error {
	ctx, e, done := s.errand(ctx)
	defer done()
	err := s.sign(ctx, e, []format.Hash{id}, func(d device) (Act, error) {
		one, ok := d.list.Device(id)
		if !ok {
			return Act{}, format.ErrDeviceUnknown
		}
		return Act{Kind: ActRemove, Devices: []format.Device{one}}, nil
	}, func(d device, approval crypto.Signer) (format.Signed, error) {
		return d.list.SignRemove(id, s.now().UnixMilli(), d.Device, approval)
	})
	if err != nil {
		return err
	}
	// The removal is done, also where the call is over.
	ctx = context.WithoutCancel(ctx)
	use, err := s.repository.Use(ctx)
	if err != nil || use.Stopped != StoppedEntry || use.By != id {
		return err
	}
	// The device whose word stopped remote use is gone.
	if err := s.repository.Go(ctx, use); err != nil {
		return err
	}
	s.look()
	return nil
}

// sign has the person confirm what act says of the list as garam has it,
// and only then reads the approval key and gives garam the entry that
// entry signs. Where the list changed while the person was asked it
// answers ErrListMoved and signs nothing (Section 5.2).
func (s *service) sign(ctx context.Context, e *errand, removing []format.Hash, act func(device) (Act, error), entry func(device, crypto.Signer) (format.Signed, error)) error {
	shown, err := s.newest(ctx, removing...)
	if err != nil {
		return err
	}
	asked, err := act(shown)
	if err != nil {
		return err
	}
	var left []format.Hash
	for _, id := range shown.list.Devices() {
		one, _ := shown.list.Device(id)
		if shown.list.Left(id) && !slices.ContainsFunc(asked.Devices, func(d format.Device) bool { return d.ID() == id }) {
			left, asked.Left = append(left, id), append(asked.Left, one)
		}
	}
	if err := s.ready(ctx); err != nil {
		return err
	}
	if err := s.confirmer.Confirm(ctx, asked); err != nil {
		return err
	}
	// What is signed from here on reaches garam, or says why not.
	if ctx, err = s.commit(ctx, e); err != nil {
		return err
	}
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx, removing...)
	if err != nil {
		return err
	}
	was, _ := shown.list.Newest()
	if is, _ := d.list.Newest(); is != was {
		return ErrListMoved
	}
	approval, err := s.signer(ctx, approvalRef(d.Folder))
	if err != nil {
		return err
	}
	for _, id := range left {
		removal, err := d.list.SignRemove(id, s.now().UnixMilli(), d.Device, approval)
		if err != nil {
			return err
		}
		if err := s.give(ctx, &d, removal); err != nil {
			return err
		}
		// Whoever added something since changed what the person confirmed.
		if last, _ := d.list.Newest(); last != entryHash(removal) {
			return ErrListMoved
		}
	}
	signed, err := entry(d, approval)
	if err != nil {
		return err
	}
	return s.give(ctx, &d, signed)
}

// newest is the device with the list as garam has it now.
func (s *service) newest(ctx context.Context, removing ...format.Hash) (device, error) {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx, removing...)
	if err != nil {
		return device{}, err
	}
	if err := s.catchUp(ctx, &d); err != nil {
		return device{}, err
	}
	return d, nil
}

func (s *service) catchUp(ctx context.Context, d *device) error {
	at, err := s.relay.Standing(ctx)
	switch {
	case err != nil:
		return err
	case at.Account != d.Account:
		return ErrOtherAccount
	case at.List == nil:
		return ErrOtherList
	}
	return s.follow(ctx, d, *at.List)
}

// give gives garam an entry this PC signed. The PC acts by it only once
// it is in the list garam gives out (Section 5.2), which also tells
// whether garam took it where the answer was lost. The PC's own removal
// ends its session with garam, so that one counts as garam takes it.
func (s *service) give(ctx context.Context, d *device, entry format.Signed) error {
	refused := s.relay.Append(ctx, d.list.ID(), entry)
	if refused == nil {
		own, _, err := Entry{Signed: entry}.removes(d.Device)
		if err != nil {
			return err
		}
		if own {
			if err := s.end(context.WithoutCancel(ctx), d.Folder, time.Time{}); err != nil {
				return err
			}
			s.look()
			return nil
		}
	}
	followed := s.catchUp(ctx, d)
	if d.list.Has(entryHash(entry)) {
		if errors.Is(followed, ErrOff) {
			return nil
		}
		return followed
	}
	return cmp.Or[error](refused, followed, ErrListMoved)
}
