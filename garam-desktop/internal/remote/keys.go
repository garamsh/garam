package remote

import (
	"context"
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// refPrefix starts the keyring reference of each of these keys, apart
// from the session's, the hub's secrets and the connectors' tokens.
const refPrefix = "remote-device/"

// suites are those this PC opens. A host has both (Section 4.2).
var suites = []int64{format.SuiteChaCha, format.SuiteAES}

func identityRef(folder string) string { return refPrefix + folder + "/identity" }
func approvalRef(folder string) string { return refPrefix + folder + "/approval" }
func receivingRef(folder string, number int64) string {
	return refPrefix + folder + "/receiving/" + strconv.FormatInt(number, 10)
}

// made is a device whose keys were just made.
type made struct {
	folder             string
	device             format.Device
	identity, approval crypto.Signer
}

// make makes a device with its three keys. The database names it before
// the keyring has a key of it, so that no key is left without a name.
func (s *service) make(ctx context.Context, account, name string, role format.Role) (made, error) {
	folder := rand.Text()
	if err := s.repository.Make(ctx, folder, account); err != nil {
		return made{}, err
	}
	m, err := s.makeKeys(ctx, folder, account, name, role)
	if err != nil {
		s.abandon(ctx, folder)
		return made{}, err
	}
	return m, nil
}

func (s *service) makeKeys(ctx context.Context, folder, account, name string, role format.Role) (made, error) {
	identity, err := s.makeSigner(ctx, identityRef(folder))
	if err != nil {
		return made{}, err
	}
	approval, err := s.makeSigner(ctx, approvalRef(folder))
	if err != nil {
		return made{}, err
	}
	point, err := identity.PublicKey.Bytes()
	if err != nil {
		return made{}, err
	}
	approvalPoint, err := approval.PublicKey.Bytes()
	if err != nil {
		return made{}, err
	}
	device := format.Device{
		ApprovalKey: &format.ApprovalKey{Alg: format.AlgorithmP256, Key: approvalPoint},
		IdentityKey: point, Kind: format.KindPC, Name: name, Role: role, Suites: suites,
	}
	device.KeyDocument, err = s.makeReceiving(ctx, folder, 1, format.KeyDocument{
		Account: account, Device: device.ID(), Sequence: 1,
	}, identity)
	return made{folder: folder, device: device, identity: identity, approval: approval}, err
}

// makeSigner makes a P-256 key and keeps it under ref.
func (s *service) makeSigner(ctx context.Context, ref string) (*ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := key.Bytes()
	if err != nil {
		return nil, err
	}
	return key, s.keep(ctx, ref, raw)
}

// makeReceiving makes the receiving key number and signs of, the key
// document that names it.
func (s *service) makeReceiving(ctx context.Context, folder string, number int64, of format.KeyDocument, identity crypto.Signer) (format.Signed, error) {
	now := s.now()
	if err := s.repository.AddReceiving(ctx, folder, Receiving{Number: number, Made: now}); err != nil {
		return format.Signed{}, err
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return format.Signed{}, err
	}
	if err := s.keep(ctx, receivingRef(folder, number), key.Bytes()); err != nil {
		return format.Signed{}, err
	}
	of.At = now.UnixMilli()
	of.Keys = []format.ReceivingKey{{Key: key.PublicKey().Bytes(), Number: number, Suites: suites}}
	return of.Sign(identity)
}

// keep keeps a private key under ref and reads it back, since others are
// told of a key only once it is known to be kept.
func (s *service) keep(ctx context.Context, ref string, key []byte) error {
	value := Secret(base64.RawURLEncoding.EncodeToString(key))
	if err := s.keyring.Set(ctx, ref, value); err != nil {
		return err
	}
	kept, err := s.keyring.Get(ctx, ref)
	if err != nil {
		return err
	}
	if kept != value {
		return errorx.Wrap(ErrKeyring, "keep "+ref)
	}
	return nil
}

// signer reads a P-256 key.
func (s *service) signer(ctx context.Context, ref string) (*ecdsa.PrivateKey, error) {
	value, err := s.keyring.Get(ctx, ref)
	if err != nil {
		return nil, err
	}
	raw, err := base64.RawURLEncoding.DecodeString(string(value))
	if err != nil {
		return nil, errorx.Wrap(ErrKeyGone, "read "+ref)
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, errorx.Wrap(ErrKeyGone, "read "+ref)
	}
	return key, nil
}

// identity is the key that signs what the device says of itself.
func (s *service) identity(ctx context.Context, own Own) (*ecdsa.PrivateKey, error) {
	return s.signer(ctx, identityRef(own.Folder))
}

// turnKeys changes the receiving key once it is a week old, and deletes
// each one 8 days after a newer took its place (Section 4.3). change is
// held.
func (s *service) turnKeys(ctx context.Context) error {
	d, err := s.active(ctx)
	if err != nil {
		return err
	}
	self, ok := d.self()
	if !ok {
		return ErrOff
	}
	held := d.documents[d.Device]
	last, err := format.NextKeyDocument(held.Signed, held.Signed, d.Account, self)
	if err != nil {
		return errorx.Wrap(err, "read this PC's key document")
	}
	number := last.Keys[0].Number
	if held.Published && s.due(d.receiving, number) {
		identity, err := s.identity(ctx, d.Own)
		if err != nil {
			return err
		}
		number++
		next := format.KeyDocument{Account: d.Account, Device: d.Device, Sequence: last.Sequence + 1}
		signed, err := s.makeReceiving(ctx, d.Folder, number, next, identity)
		if err != nil {
			return err
		}
		held = Document{Device: d.Device, Signed: signed}
		if err := s.repository.KeepDocument(ctx, d.Folder, held); err != nil {
			return err
		}
	}
	if !held.Published {
		if err := s.publish(ctx, held); err != nil {
			return err
		}
		if err := s.repository.Published(ctx, d.Folder, d.Device, number, s.now()); err != nil {
			return err
		}
	}
	return s.destroy(ctx, d.Folder)
}

// due says whether the key number is to be changed: it is a week old, or
// was made by a clock that was ahead.
func (s *service) due(receiving []Receiving, number int64) bool {
	at := slices.IndexFunc(receiving, func(r Receiving) bool { return r.Number == number })
	if at < 0 {
		return true
	}
	age := s.now().Sub(receiving[at].Made)
	return age >= format.KeyLasts || age < -format.ClockTolerance
}

func (s *service) publish(ctx context.Context, d Document) error {
	err := s.relay.Publish(ctx, d.Device, d.Signed)
	if errors.Is(err, ErrSequence) {
		return ErrEarlierCopy
	}
	return err
}

// keyOver says whether the time of a key that was replaced is over.
func (s *service) keyOver(one Receiving) bool {
	return !one.Replaced.IsZero() && s.now().Sub(one.Replaced) >= format.KeyKept
}

// destroy deletes the private halves whose time is over.
func (s *service) destroy(ctx context.Context, folder string) error {
	receiving, err := s.repository.Receiving(ctx, folder)
	if err != nil {
		return err
	}
	for _, one := range receiving {
		if !s.keyOver(one) {
			continue
		}
		if err := s.keyring.Delete(ctx, receivingRef(folder, one.Number)); err != nil {
			return err
		}
		if err := s.repository.ForgetReceiving(ctx, folder, one.Number); err != nil {
			return err
		}
	}
	return nil
}

// sweep deletes the keys of every device that ended. What the keyring
// does not let go now is tried again as the app next starts or connects.
func (s *service) sweep(ctx context.Context) {
	ended, err := s.repository.Devices(ctx, StateEnded)
	if err == nil {
		for _, one := range ended {
			err = errors.Join(err, s.wipe(ctx, one.Folder))
		}
	}
	if err != nil {
		s.log.WarnContext(ctx, "keys of a device this PC no longer is are not deleted yet", "err", err)
	}
}

func (s *service) wipe(ctx context.Context, folder string) error {
	receiving, err := s.repository.Receiving(ctx, folder)
	if err != nil {
		return err
	}
	refs := []string{identityRef(folder), approvalRef(folder)}
	for _, one := range receiving {
		refs = append(refs, receivingRef(folder, one.Number))
	}
	for _, ref := range refs {
		if err := s.keyring.Delete(ctx, ref); err != nil {
			return err
		}
	}
	return s.repository.Forget(ctx, folder)
}
