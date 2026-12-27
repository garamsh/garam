package remote

import (
	"bytes"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"slices"
	"time"
)

// An approval is a row of steps. Each has a type of its own that only
// the step before it gives, so none can be left out or taken before its
// time, and what a device said of itself comes out only at the end, as
// a Newcomer or a Sponsor. A step is taken once, whatever becomes of
// it: with any refusal the approval is over. The steps of one approval are
// not for two goroutines at once.
//
// By numbers, the listed device goes AsListed.BeginNumbers, Commitment,
// Offer, Typed, and the new one AsNew.BeginNumbers, Offer, Typed. By
// code, the showing one goes ShowCode, Offer, and the scanning one
// BeginScan (where it is the listed one), Scan, Offer.

// ApprovalLasts is how long an approval is open, by each device's own
// clock.
const ApprovalLasts = 2 * time.Minute

// RandomID names an approval or a word. The device that begins it draws
// it.
type RandomID [16]byte

// MarshalText writes the ID as base64url.
func (id RandomID) MarshalText() ([]byte, error) { return Bytes(id[:]).MarshalText() }

// UnmarshalText reads 16 bytes of base64url.
func (id *RandomID) UnmarshalText(text []byte) error {
	var b Bytes
	if err := b.UnmarshalText(text); err != nil {
		return err
	}
	if len(b) != len(id) {
		return ErrForm
	}
	copy(id[:], b)
	return nil
}

// NewRandomID draws an ID.
func NewRandomID() RandomID {
	var id RandomID
	_, _ = rand.Read(id[:])
	return id
}

// approval is what the steps of one approval on one device share.
type approval struct {
	reading
	began time.Time
	// taken is how many steps were taken.
	taken int
}

func (a *approval) open(now time.Time) bool {
	return !now.Before(a.began) && now.Sub(a.began) < ApprovalLasts
}

// step takes the step n, which is given once and in time.
func (a *approval) step(n int, now time.Time) error {
	if a.taken != n || !a.open(now) {
		return ErrEnded
	}
	a.taken++
	return nil
}

// AsNew is a device that is to be approved.
type AsNew struct {
	Account string
	Device  Device
	// Identity signs with the device's identity key.
	Identity crypto.Signer
}

// AsListed is a listed device that approves another.
type AsListed struct {
	List *List
	// Device is the device as its entry has it. Its key document may be
	// a newer one.
	Device   Device
	Identity crypto.Signer
	// Adds is the kind of device the person chose to add.
	Adds Kind
}

func (d AsNew) begin(id RandomID, way Way, now time.Time) *approval {
	return &approval{reading: reading{account: d.Account, id: id, way: way}, began: now}
}

func (d AsNew) offer(a *approval, now time.Time) (Signed, error) {
	return offer{Account: a.account, Approval: a.id, At: now.UnixMilli(), Device: d.Device, Way: a.way}.Sign(d.Identity)
}

func (d AsListed) begin(way Way, now time.Time) *approval {
	return &approval{reading: reading{account: d.List.account, id: NewRandomID(), way: way, adds: d.Adds}, began: now}
}

func (d AsListed) offer(a *approval, now time.Time) (Signed, error) {
	hash, sequence := d.List.Newest()
	return offer{
		Account: a.account, Adds: a.adds, Approval: a.id, At: now.UnixMilli(), Device: d.Device, Way: a.way,
		List: &place{Hash: hash, ID: d.List.ID(), Sequence: sequence},
	}.Sign(d.Identity)
}

// Newcomer is a new device that was checked on the listed one. Once the
// person confirmed it, List.SignAdd adds it.
type Newcomer struct {
	approval *approval
	device   Device
	by       Hash
}

// Device is the new device, for the person to confirm.
func (n Newcomer) Device() Device { return n.device.clone() }

func (d AsListed) newcomer(a *approval, of offer) Newcomer {
	return Newcomer{approval: a, device: of.Device, by: d.Device.ID()}
}

// Sponsor is the listed device that was checked on the new one. Once
// the person confirmed it, List.Joined checks the list by it.
type Sponsor struct {
	own, device Device
	list        place
}

// Device is the listed device, for the person to confirm.
func (s Sponsor) Device() Device { return s.device.clone() }

func (d AsNew) sponsor(of offer) Sponsor {
	return Sponsor{own: d.Device.clone(), device: of.Device, list: *of.List}
}

// ListedNumbers waits on the listed device for the new one's commitment.
type ListedNumbers struct {
	*approval
	as AsListed
}

// ApprovalID is the ID the listed device drew.
func (s *ListedNumbers) ApprovalID() RandomID { return s.id }

// BeginNumbers begins an approval by two numbers on the listed device.
func (d AsListed) BeginNumbers(now time.Time, tries *Tries) (*ListedNumbers, error) {
	if !tries.Open(now) {
		return nil, ErrTries
	}
	return &ListedNumbers{approval: d.begin(WayNumbers, now), as: d}, nil
}

// Commitment takes the new device's commitment and only then makes the
// listed device's offer, to be given to garam.
func (s *ListedNumbers) Commitment(commitment Hash, now time.Time) (own Signed, next *ListedCommitted, err error) {
	if err := s.step(0, now); err != nil {
		return Signed{}, nil, err
	}
	if own, err = s.as.offer(s.approval, now); err != nil {
		return Signed{}, nil, err
	}
	return own, &ListedCommitted{approval: s.approval, as: s.as, commitment: commitment, own: own}, nil
}

// ListedCommitted waits on the listed device for the new one's offer.
type ListedCommitted struct {
	*approval
	as         AsListed
	commitment Hash
	own        Signed
}

// Offer takes the new device's offer, which has to be the one that was
// committed to.
func (s *ListedCommitted) Offer(given Signed, now time.Time) (*ListedTyping, error) {
	if err := s.step(1, now); err != nil {
		return nil, err
	}
	if err := checkCommitment(s.commitment, given); err != nil {
		return nil, err
	}
	of, err := s.readNew(given)
	if err != nil {
		return nil, err
	}
	first, second := numbers(given, s.own)
	return &ListedTyping{typing{s.approval, first}, second, s.as.newcomer(s.approval, of)}, nil
}

// typing is a device that waits for a person to type the number the
// other one shows.
type typing struct {
	*approval
	right string
}

func (s typing) typed(step int, number string, now time.Time, tries *Tries) error {
	if !tries.Open(now) {
		return ErrTries
	}
	if err := s.step(step, now); err != nil {
		return err
	}
	if !hmac.Equal([]byte(number), []byte(s.right)) {
		tries.add(now)
		return ErrNumber
	}
	return nil
}

// ListedTyping waits on the listed device for the first number.
type ListedTyping struct {
	typing
	second   string
	newcomer Newcomer
}

// Typed takes the number the person typed. Once it is right, second is
// what the listed device shows. tries is stored before the answer is
// shown.
func (s *ListedTyping) Typed(number string, now time.Time, tries *Tries) (second string, newcomer Newcomer, err error) {
	if err := s.typed(2, number, now, tries); err != nil {
		return "", Newcomer{}, err
	}
	return s.second, s.newcomer, nil
}

// NewNumbers waits on the new device for the listed one's offer.
type NewNumbers struct {
	*approval
	as  AsNew
	own Signed
}

// BeginNumbers begins the approval id by two numbers on the new device.
// The commitment alone is given to garam.
func (d AsNew) BeginNumbers(id RandomID, now time.Time, tries *Tries) (commitment Hash, next *NewNumbers, err error) {
	if !tries.Open(now) {
		return Hash{}, nil, ErrTries
	}
	a := d.begin(id, WayNumbers, now)
	own, err := d.offer(a, now)
	if err != nil {
		return Hash{}, nil, err
	}
	return commit(own), &NewNumbers{approval: a, as: d, own: own}, nil
}

// Offer takes the listed device's offer. Only then own, the new
// device's, is given to garam, and first is shown.
func (s *NewNumbers) Offer(given Signed, now time.Time) (own Signed, first string, next *NewTyping, err error) {
	if err := s.step(0, now); err != nil {
		return Signed{}, "", nil, err
	}
	of, err := s.readListed(given, s.as.Device.Kind)
	if err != nil {
		return Signed{}, "", nil, err
	}
	first, second := numbers(s.own, given)
	return s.own, first, &NewTyping{typing{s.approval, second}, s.as.sponsor(of)}, nil
}

// NewTyping waits on the new device for the second number.
type NewTyping struct {
	typing
	sponsor Sponsor
}

// Typed takes the number the person typed. tries is stored before the
// answer is shown.
func (s *NewTyping) Typed(number string, now time.Time, tries *Tries) (Sponsor, error) {
	if err := s.typed(1, number, now, tries); err != nil {
		return Sponsor{}, err
	}
	return s.sponsor, nil
}

// showing is a device that shows a code.
type showing struct {
	*approval
	code qrCode
}

// Code is the text of the code. Its secret never goes to garam.
func (s showing) Code() string { return s.code.text() }

// ApprovalID is the ID of the approval.
func (s showing) ApprovalID() RandomID { return s.id }

func (s showing) scanned(scanning Signed, proof Hash, now time.Time) error {
	if err := s.step(0, now); err != nil {
		return err
	}
	return s.code.checkProof(scanning, proof)
}

// ListedShowing waits on the listed device for the new one that scans.
type ListedShowing struct {
	showing
	as AsListed
}

// ShowCode begins an approval by a code on the listed device. own is
// given to garam.
func (d AsListed) ShowCode(now time.Time) (own Signed, next *ListedShowing, err error) {
	a := d.begin(WayQR, now)
	if own, err = d.offer(a, now); err != nil {
		return Signed{}, nil, err
	}
	return own, &ListedShowing{showing{a, newQRCode(a.id, false, own)}, d}, nil
}

// Offer takes the offer of the device that scanned, and its proof.
func (s *ListedShowing) Offer(scanning Signed, proof Hash, now time.Time) (Newcomer, error) {
	if err := s.scanned(scanning, proof, now); err != nil {
		return Newcomer{}, err
	}
	of, err := s.readNew(scanning)
	if err != nil {
		return Newcomer{}, err
	}
	return s.as.newcomer(s.approval, of), nil
}

// NewShowing waits on the new device for the listed one that scans.
type NewShowing struct {
	showing
	as AsNew
}

// ShowCode begins the approval id by a code on the new device. own is
// given to garam.
func (d AsNew) ShowCode(id RandomID, now time.Time) (own Signed, next *NewShowing, err error) {
	a := d.begin(id, WayQR, now)
	if own, err = d.offer(a, now); err != nil {
		return Signed{}, nil, err
	}
	return own, &NewShowing{showing{a, newQRCode(id, true, own)}, d}, nil
}

// Offer takes the offer of the device that scanned, and its proof.
func (s *NewShowing) Offer(scanning Signed, proof Hash, now time.Time) (Sponsor, error) {
	if err := s.scanned(scanning, proof, now); err != nil {
		return Sponsor{}, err
	}
	of, err := s.readListed(scanning, s.as.Device.Kind)
	if err != nil {
		return Sponsor{}, err
	}
	return s.as.sponsor(of), nil
}

// ListedScan waits on the listed device for the code of the new one.
type ListedScan struct {
	*approval
	as AsListed
}

// BeginScan begins an approval on the listed device, which scans. The
// new device is told its ID through garam and shows the code.
func (d AsListed) BeginScan(now time.Time) *ListedScan {
	return &ListedScan{approval: d.begin(WayQR, now), as: d}
}

// ApprovalID is the ID the listed device drew.
func (s *ListedScan) ApprovalID() RandomID { return s.id }

// Scan takes the text of the code, which has to be of this approval.
func (s *ListedScan) Scan(text string, now time.Time) (*ListedScanned, error) {
	if err := s.step(0, now); err != nil {
		return nil, err
	}
	code, err := readQRCode(text, true)
	if err != nil {
		return nil, err
	}
	if code.Approval != s.id {
		return nil, ErrQRCode
	}
	return &ListedScanned{approval: s.approval, as: s.as, code: code}, nil
}

// ListedScanned waits on the listed device for the new one's offer.
type ListedScanned struct {
	*approval
	as   AsListed
	code qrCode
}

// Offer takes the offer of the device that shows the code. own and
// proof are given to garam.
func (s *ListedScanned) Offer(shown Signed, now time.Time) (own Signed, proof Hash, newcomer Newcomer, err error) {
	if err := s.step(1, now); err != nil {
		return Signed{}, Hash{}, Newcomer{}, err
	}
	if err := s.code.checkOffer(shown); err != nil {
		return Signed{}, Hash{}, Newcomer{}, err
	}
	of, err := s.readNew(shown)
	if err != nil {
		return Signed{}, Hash{}, Newcomer{}, err
	}
	if own, err = s.as.offer(s.approval, now); err != nil {
		return Signed{}, Hash{}, Newcomer{}, err
	}
	return own, s.code.prove(own), s.as.newcomer(s.approval, of), nil
}

// NewScanned waits on the new device for the listed one's offer.
type NewScanned struct {
	*approval
	as   AsNew
	code qrCode
}

// Scan begins, on the new device, the approval that the code names.
func (d AsNew) Scan(text string, now time.Time) (*NewScanned, error) {
	code, err := readQRCode(text, false)
	if err != nil {
		return nil, err
	}
	return &NewScanned{approval: d.begin(code.Approval, WayQR, now), as: d, code: code}, nil
}

// ApprovalID is the ID the code names.
func (s *NewScanned) ApprovalID() RandomID { return s.id }

// Offer takes the offer of the device that shows the code. own and
// proof are given to garam.
func (s *NewScanned) Offer(shown Signed, now time.Time) (own Signed, proof Hash, sponsor Sponsor, err error) {
	if err := s.step(0, now); err != nil {
		return Signed{}, Hash{}, Sponsor{}, err
	}
	if err := s.code.checkOffer(shown); err != nil {
		return Signed{}, Hash{}, Sponsor{}, err
	}
	of, err := s.readListed(shown, s.as.Device.Kind)
	if err != nil {
		return Signed{}, Hash{}, Sponsor{}, err
	}
	if own, err = s.as.offer(s.approval, now); err != nil {
		return Signed{}, Hash{}, Sponsor{}, err
	}
	return own, s.code.prove(own), s.as.sponsor(of), nil
}

// Tries counts the wrong numbers typed on a device. One is kept
// for a device across its approvals and restarts.
type Tries struct {
	// Wrong holds when each of the latest wrong ones was typed.
	Wrong []time.Time `json:"wrong"`
	// Until is when approvals by numbers are taken again.
	Until time.Time `json:"until"`
}

// add notes a wrong number. The fifth within an hour ends approvals by
// numbers for an hour.
func (t *Tries) add(now time.Time) {
	t.Wrong = slices.DeleteFunc(t.Wrong, func(at time.Time) bool { return now.Sub(at) >= time.Hour })
	t.Wrong = append(t.Wrong, now)
	if len(t.Wrong) >= 5 {
		t.Wrong, t.Until = nil, now.Add(time.Hour)
	}
}

// Open says whether an approval by numbers may begin.
func (t *Tries) Open(now time.Time) bool { return !now.Before(t.Until) }

// Joined refuses a list other than the one of the approval: it goes on
// from the place the listed device's offer names and adds the new
// device, as its own offer has it, by that device's signature.
func (l *List) Joined(sponsor Sponsor) error {
	added, err := Encode(sponsor.own)
	if err != nil {
		return err
	}
	approval, err := Encode(sponsor.device.ApprovalKey)
	if err != nil {
		return err
	}
	at := slices.Index(l.hashes, sponsor.list.Hash)
	if at < 0 || l.ID() != sponsor.list.ID || int64(at)+1 != sponsor.list.Sequence {
		return ErrApprovalList
	}
	by := sponsor.device.ID()
	for _, entry := range l.entries[at+1:] {
		var e Entry
		if err := decode(entry.Document, &e); err != nil {
			return err
		}
		if e.Op != OpAdd || !bytes.Equal(e.Device, added) {
			continue
		}
		if e.Signer != by {
			return ErrApprovalList
		}
		// One that was removed since has no key here.
		if key, err := Encode(l.listed[by].ApprovalKey); err != nil || !bytes.Equal(key, approval) {
			return ErrApprovalList
		}
		return nil
	}
	return ErrApprovalList
}
