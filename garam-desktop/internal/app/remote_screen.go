package app

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// RemoteScreenService is what Settings' Devices screen reads and does.
// The page offers the screen only where Offered answers yes.
type RemoteScreenService struct {
	remote remote.Service
	// name is what the other devices are to call this PC.
	name string
}

// NewRemoteScreenService returns the screen of service.
func NewRemoteScreenService(service remote.Service) *RemoteScreenService {
	host, err := os.Hostname()
	return &RemoteScreenService{remote: service, name: deviceName(host, err)}
}

// deviceName is host as a device's name, or a word for one where the
// system gives none that a list can hold.
func deviceName(host string, err error) string {
	host = strings.TrimSpace(host)
	if runes := []rune(host); len(runes) > 64 {
		host = string(runes[:64])
	}
	if err != nil || !format.ValidName(host) {
		return "PC"
	}
	return host
}

// RemoteDevice is one device of the list.
type RemoteDevice struct {
	ID   string
	Name string
	// Kind is "pc" or "phone".
	Kind string
	// Self is this PC.
	Self bool
	// Added is when it was added, in Unix milliseconds, and By the name
	// of the device that approved it, "" for the one that began the list.
	Added int64
	By    string
	// New is one the person has not yet said they saw.
	New bool
}

// RemoteStatus is how remote use stands.
type RemoteStatus struct {
	On bool
	// Stopped is why it stands still until the person goes on, "" where
	// it does not.
	Stopped string
	// Listed says that this PC is in a list of devices.
	Listed bool
	// Name is what the other devices call this PC.
	Name    string
	Devices []RemoteDevice
	// Problem is the code of why it is not connected, "" where it is or
	// where remote use is off.
	Problem    string
	ClockWrong bool
}

// RemoteOther is the other device of an approval.
type RemoteOther struct {
	Name string
	Kind string
	// Role is "host", "viewer" or "both".
	Role string
}

// RemoteApproval is how the approval under way or ended last stands.
type RemoteApproval struct {
	// ID is what TypeNumber and Confirm take, so that an answer goes to
	// the approval the person was shown.
	ID string
	// Side is "listed" or "new", Way "qr" or "numbers", and Step one of
	// "other", "number", "confirm", "list", "done" and "ended".
	Side string
	Way  string
	Step string
	// QR are the rows of the code to show, a "1" for a dark module.
	QR []string
	// Number is the number to show, "" for none.
	Number string
	Other  *RemoteOther
	// Reason is why it ended: "number", "tries", "late" or "other".
	Reason string
	// Ends is when it is over, in Unix milliseconds.
	Ends int64
}

// Offered says whether the page shows remote use: where this PC has it
// on for who is signed in, or garam answers that it offers it to them.
func (s *RemoteScreenService) Offered(ctx context.Context) bool { return s.remote.Offered(ctx) }

// Status is how remote use stands.
func (s *RemoteScreenService) Status(ctx context.Context) (RemoteStatus, error) {
	status, err := s.remote.Status(ctx)
	if err != nil {
		return RemoteStatus{}, worded(err)
	}
	out := RemoteStatus{
		On:         status.On,
		Stopped:    string(status.Stopped),
		Name:       s.name,
		Devices:    []RemoteDevice{},
		ClockWrong: status.ClockWrong,
	}
	if status.Problem != nil {
		out.Problem = remoteCode(status.Problem)
	}
	names := map[format.Hash]string{}
	for _, one := range status.Devices {
		names[one.ID] = one.Name
	}
	for _, one := range status.Devices {
		by := ""
		if one.By != one.ID {
			by = names[one.By]
		}
		if one.Self {
			out.Listed, out.Name = true, one.Name
		}
		out.Devices = append(out.Devices, RemoteDevice{
			ID:    hex.EncodeToString(one.ID[:]),
			Name:  one.Name,
			Kind:  string(one.Kind),
			Self:  one.Self,
			Added: one.Added.UnixMilli(),
			By:    by,
			New:   one.New,
		})
	}
	return out, nil
}

// Elsewhere says that the account has a list this PC is not in.
func (s *RemoteScreenService) Elsewhere(ctx context.Context) (bool, error) {
	elsewhere, err := s.remote.Elsewhere(ctx)
	return elsewhere, worded(err)
}

// Approvable says that a device began an approval Join would take up.
func (s *RemoteScreenService) Approvable(ctx context.Context) (bool, error) {
	open, err := s.remote.Approvable(ctx)
	return open, worded(err)
}

// TurnOn turns remote use on, after the system's password.
func (s *RemoteScreenService) TurnOn(ctx context.Context) error {
	return worded(s.remote.TurnOn(ctx, remote.Begin{Name: s.name, Role: format.RoleBoth}))
}

// StartAnew begins a new list with this PC, for a person who has no
// device of the old one.
func (s *RemoteScreenService) StartAnew(ctx context.Context) error {
	return worded(s.remote.TurnOn(ctx, remote.Begin{Name: s.name, Role: format.RoleBoth, Anew: true}))
}

// TurnOff turns remote use off.
func (s *RemoteScreenService) TurnOff(ctx context.Context) error {
	return worded(s.remote.TurnOff(ctx))
}

// GoOn goes on after a stop.
func (s *RemoteScreenService) GoOn(ctx context.Context) error {
	return worded(s.remote.GoOn(ctx))
}

// Add begins the approval of a new device: a phone by a QR code it
// scans, a PC by two numbers.
func (s *RemoteScreenService) Add(ctx context.Context, kind string) (RemoteApproval, error) {
	way := format.WayNumbers
	if format.Kind(kind) == format.KindPhone {
		way = format.WayQR
	}
	return approved(s.remote.Approve(ctx, format.Kind(kind), way))
}

// Join has this PC approved by the device that began an approval.
func (s *RemoteScreenService) Join(ctx context.Context) (RemoteApproval, error) {
	return approved(s.remote.Join(ctx, s.name, format.RoleBoth))
}

// Approval is the approval under way or ended last, nil for none.
func (s *RemoteScreenService) Approval(context.Context) (*RemoteApproval, error) {
	a := s.remote.Approval()
	if a == nil {
		return nil, nil
	}
	out, err := approved(*a, nil)
	return &out, err
}

// TypeNumber takes the number the other device shows, in the approval
// of id.
func (s *RemoteScreenService) TypeNumber(ctx context.Context, id, number string) (RemoteApproval, error) {
	approval, err := approvalOf(id)
	if err != nil {
		return RemoteApproval{}, err
	}
	return approved(s.remote.TypeNumber(ctx, approval, number))
}

// Confirm says that the person confirmed the other device of the
// approval of id.
func (s *RemoteScreenService) Confirm(ctx context.Context, id string) (RemoteApproval, error) {
	approval, err := approvalOf(id)
	if err != nil {
		return RemoteApproval{}, err
	}
	return approved(s.remote.ConfirmApproval(ctx, approval))
}

// RemoteRequest is a phone's request that this PC show its approval code
// (ADR-0514).
type RemoteRequest struct {
	ID string
	// Name is what the phone calls itself, made fit to show.
	Name string
	// On says that remote use is on, so that the code shows with nothing
	// more to ask.
	On bool
}

// Request is the request whose window is open, nil for none.
func (s *RemoteScreenService) Request(context.Context) (*RemoteRequest, error) {
	r := s.remote.Request()
	if r == nil {
		return nil, nil
	}
	return &RemoteRequest{ID: r.ID, Name: r.Name, On: r.On}, nil
}

// AcceptRequest shows the code for the phone of the request id, turning
// remote use on first where it is off, after the system's password.
func (s *RemoteScreenService) AcceptRequest(ctx context.Context, id string) (RemoteApproval, error) {
	return approved(s.remote.AcceptRequest(ctx, id, remote.Begin{Name: s.name, Role: format.RoleBoth}))
}

// CloseRequest closes the window of the request id. never has this PC take
// no request from then on.
func (s *RemoteScreenService) CloseRequest(ctx context.Context, id string, never bool) error {
	return worded(s.remote.CloseRequest(ctx, id, never))
}

// TakesRequests is the switch for phones' requests.
func (s *RemoteScreenService) TakesRequests(ctx context.Context) (bool, error) {
	take, err := s.remote.TakesRequests(ctx)
	return take, worded(err)
}

// TakeRequests sets the switch for phones' requests.
func (s *RemoteScreenService) TakeRequests(ctx context.Context, take bool) error {
	return worded(s.remote.TakeRequests(ctx, take))
}

// approvalOf is the approval that id names.
func approvalOf(id string) (format.RandomID, error) {
	var out format.RandomID
	raw, err := hex.DecodeString(id)
	if err != nil || len(raw) != len(out) {
		return out, errorx.New(errorx.KindInvalidArgument, "no such approval")
	}
	copy(out[:], raw)
	return out, nil
}

// Cancel takes back the step the person is being asked about, or ends the
// approval.
func (s *RemoteScreenService) Cancel(ctx context.Context) error {
	return worded(s.remote.CancelApproval(ctx))
}

// Remove removes the device of id from the list.
func (s *RemoteScreenService) Remove(ctx context.Context, id string) error {
	device, err := deviceID(id)
	if err != nil {
		return err
	}
	return worded(s.remote.Remove(ctx, device))
}

// deviceID reads a device's ID as the page holds it.
func deviceID(id string) (format.Hash, error) {
	raw, err := hex.DecodeString(id)
	var device format.Hash
	if err != nil || len(raw) != len(device) {
		return device, errorx.New(errorx.KindInvalidArgument, "no such device")
	}
	copy(device[:], raw)
	return device, nil
}

// Seen records that the person saw that device was added.
func (s *RemoteScreenService) Seen(ctx context.Context, device string) error {
	id, err := deviceID(device)
	if err != nil {
		return err
	}
	err = s.remote.Told(ctx, id)
	if errors.Is(err, remote.ErrOff) || errors.Is(err, remote.ErrOtherAccount) {
		return nil
	}
	return worded(err)
}

func approved(a remote.Approval, err error) (RemoteApproval, error) {
	if err != nil {
		return RemoteApproval{}, worded(err)
	}
	out := RemoteApproval{
		ID:     hex.EncodeToString(a.ID[:]),
		Side:   string(a.Side),
		Way:    string(a.Way),
		Step:   string(a.Step),
		Number: a.Show,
	}
	if !a.Ends.IsZero() {
		out.Ends = a.Ends.UnixMilli()
	}
	if a.Other != nil {
		out.Other = &RemoteOther{Name: a.Other.Name, Kind: string(a.Other.Kind), Role: string(a.Other.Role)}
	}
	if a.Step == remote.StepEnded {
		out.Reason = endReason(a.Err, a.Ends, time.Now())
	}
	if a.Code != "" {
		if out.QR, err = modules(a.Code); err != nil {
			return RemoteApproval{}, err
		}
	}
	return out, nil
}

// endReason is the word for why an approval ended.
func endReason(err error, ends, now time.Time) string {
	switch {
	case errors.Is(err, format.ErrNumber):
		return "number"
	case errors.Is(err, format.ErrTries):
		return "tries"
	case errors.Is(err, format.ErrEnded) && !ends.IsZero() && !now.Before(ends):
		return "late"
	}
	return "other"
}

// modules are the rows of the QR code of text.
func modules(text string) ([]string, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, errorx.Wrap(err, "make the QR code", errorx.KindInternal)
	}
	rows := make([]string, code.Size)
	for y := range rows {
		row := make([]byte, code.Size)
		for x := range row {
			row[x] = '0'
			if code.Black(x, y) {
				row[x] = '1'
			}
		}
		rows[y] = string(row)
	}
	return rows, nil
}

// remoteCodes are the errors the screen words itself.
var remoteCodes = []struct {
	err  error
	code string
}{
	{remote.ErrTooLong, "remote_too_long"},
	{remote.ErrNotConfirmed, "remote_not_confirmed"},
	{remote.ErrCannotConfirm, "remote_cannot_confirm"},
	{remote.ErrNotAsked, "remote_not_asked"},
	{remote.ErrAsAdministrator, "remote_as_administrator"},
	{remote.ErrSignedOut, "remote_signed_out"},
	{remote.ErrOtherAccount, "remote_other_account"},
	{remote.ErrOtherList, "remote_other_list"},
	{remote.ErrKeyringLocked, "remote_keyring_locked"},
	{remote.ErrNoKeyring, "remote_no_keyring"},
	{remote.ErrKeyGone, "remote_key_gone"},
	{remote.ErrEarlierCopy, "remote_earlier_copy"},
	{remote.ErrUnserved, "remote_unserved"},
	{remote.ErrListMoved, "remote_list_moved"},
	{remote.ErrSignInAgain, "remote_sign_in_again"},
	{remote.ErrHasList, "remote_has_list"},
	{remote.ErrBegun, "remote_begun"},
	{remote.ErrStopped, "remote_stopped"},
	{remote.ErrClaimed, "remote_claimed"},
	{remote.ErrKeyring, "remote_keyring_refused"},
	{remote.ErrNoApproval, "remote_no_approval"},
	{remote.ErrWay, "remote_way"},
	{format.ErrTries, "remote_tries"},
	{remote.ErrSigning, "remote_signing"},
}

// remoteCode is the code of err, "remote_failed" for one without words.
func remoteCode(err error) string {
	for _, one := range remoteCodes {
		if errors.Is(err, one.err) {
			return one.code
		}
	}
	return "remote_failed"
}

// worded gives err the code the screen words it by, where it has words
// for it. A nil err stays nil.
func worded(err error) error {
	if err == nil {
		return nil
	}
	code := remoteCode(err)
	if code == "remote_failed" {
		return err
	}
	return errorx.WrapWithCode(err, code, "remote use", nil)
}
