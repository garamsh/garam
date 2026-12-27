package remote_test

import (
	"crypto"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

// pair is a listed computer and a new phone.
type pair struct {
	cast
	list   *remote.List
	listed remote.AsListed
	new    remote.AsNew
	at     time.Time
}

func newPair(t *testing.T, seed uint64) pair {
	t.Helper()
	c := newCast(t, seed)
	l := listed(t, c.pc)
	return pair{
		cast: c, list: l, at: time.UnixMilli(now),
		listed: remote.AsListed{List: l, Device: c.pc.device, Identity: c.pc.identity, Adds: remote.KindPhone},
		new:    remote.AsNew{Account: account, Device: c.phone.device, Identity: c.phone.identity},
	}
}

// joins has the listed device add the newcomer, and the new one check
// the list.
func (p pair) joins(t *testing.T, newcomer remote.Newcomer, sponsor remote.Sponsor) {
	t.Helper()
	require.Equal(t, p.phone.device, newcomer.Device())
	require.Equal(t, p.pc.device, sponsor.Device())
	over := p.at.Add(remote.ApprovalLasts)
	_, err := p.list.SignAdd(newcomer, over, p.pc.approval)
	requireRefused(t, "ended", err)
	entry, err := p.list.SignAdd(newcomer, over.Add(-time.Millisecond), p.pc.approval)
	require.NoError(t, err)
	requireRefused(t, "approval_list", p.list.Joined(sponsor))
	require.NoError(t, p.list.Take(entry))
	require.NoError(t, p.list.Joined(sponsor))
}

func TestApproval_ByNumbers(t *testing.T) {
	p := newPair(t, 20)
	var tries remote.Tries
	waiting, err := p.listed.BeginNumbers(p.at, &tries)
	require.NoError(t, err)
	commitment, atNew, err := p.new.BeginNumbers(waiting.ApprovalID(), p.at, &tries)
	require.NoError(t, err)

	ofListed, committed, err := waiting.Commitment(commitment, p.at)
	require.NoError(t, err)
	_, _, err = waiting.Commitment(commitment, p.at)
	requireRefused(t, "ended", err)

	ofNew, first, newTyping, err := atNew.Offer(ofListed, p.at)
	require.NoError(t, err)
	_, _, _, err = atNew.Offer(ofListed, p.at)
	requireRefused(t, "ended", err)

	listedTyping, err := committed.Offer(ofNew, p.at)
	require.NoError(t, err)
	_, err = committed.Offer(ofNew, p.at)
	requireRefused(t, "ended", err)

	second, newcomer, err := listedTyping.Typed(first, p.at, &tries)
	require.NoError(t, err)
	_, _, err = listedTyping.Typed(first, p.at, &tries)
	requireRefused(t, "ended", err)
	sponsor, err := newTyping.Typed(second, p.at, &tries)
	require.NoError(t, err)
	_, err = newTyping.Typed(second, p.at, &tries)
	requireRefused(t, "ended", err)
	p.joins(t, newcomer, sponsor)
}

func TestApproval_ByNumbersRefuses(t *testing.T) {
	p := newPair(t, 21)
	late := p.at.Add(remote.ApprovalLasts)
	var tries remote.Tries
	// steps goes up to the step before the typing.
	steps := func() (*remote.ListedTyping, *remote.NewTyping, string) {
		waiting, err := p.listed.BeginNumbers(p.at, &tries)
		require.NoError(t, err)
		commitment, atNew, err := p.new.BeginNumbers(waiting.ApprovalID(), p.at, &tries)
		require.NoError(t, err)
		ofListed, committed, err := waiting.Commitment(commitment, p.at)
		require.NoError(t, err)
		ofNew, first, newTyping, err := atNew.Offer(ofListed, p.at)
		require.NoError(t, err)
		listedTyping, err := committed.Offer(ofNew, p.at)
		require.NoError(t, err)
		return listedTyping, newTyping, first
	}
	listedTyping, newTyping, first := steps()
	second, newcomer, err := listedTyping.Typed("x", p.at, &tries)
	requireRefused(t, "number", err)
	require.Empty(t, second)
	require.Zero(t, newcomer)
	_, _, err = listedTyping.Typed(first, p.at, &tries)
	requireRefused(t, "ended", err)
	sponsor, err := newTyping.Typed("x", p.at, &tries)
	requireRefused(t, "number", err)
	require.Zero(t, sponsor)
	require.Len(t, tries.Wrong, 2)
	_, err = p.list.SignAdd(newcomer, p.at, p.pc.approval)
	requireRefused(t, "ended", err)

	listedTyping, newTyping, first = steps()
	_, _, err = listedTyping.Typed(first, late, &tries)
	requireRefused(t, "ended", err)
	_, _, err = listedTyping.Typed(first, p.at.Add(-time.Millisecond), &tries)
	requireRefused(t, "ended", err)
	_, err = newTyping.Typed("x", late, &tries)
	requireRefused(t, "ended", err)
	require.Len(t, tries.Wrong, 2, "a number that came late is not counted")

	waiting, err := p.listed.BeginNumbers(p.at, &tries)
	require.NoError(t, err)
	commitment, atNew, err := p.new.BeginNumbers(waiting.ApprovalID(), p.at, &tries)
	require.NoError(t, err)
	_, _, err = waiting.Commitment(commitment, late)
	requireRefused(t, "ended", err)
	ofListed, committed, err := waiting.Commitment(commitment, p.at)
	require.NoError(t, err)
	_, _, _, err = atNew.Offer(ofListed, late)
	requireRefused(t, "ended", err)
	swapped, _, _, err := func() (remote.Signed, string, *remote.NewTyping, error) {
		_, other, err := p.new.BeginNumbers(waiting.ApprovalID(), p.at, &tries)
		require.NoError(t, err)
		return other.Offer(ofListed, p.at)
	}()
	require.NoError(t, err)
	_, err = committed.Offer(swapped, late)
	requireRefused(t, "ended", err)
	_, err = committed.Offer(swapped, p.at)
	requireRefused(t, "commit", err)

	wrongKind := p.listed
	wrongKind.Adds = remote.KindPC
	waiting, err = wrongKind.BeginNumbers(p.at, &tries)
	require.NoError(t, err)
	commitment, atNew, err = p.new.BeginNumbers(waiting.ApprovalID(), p.at, &tries)
	require.NoError(t, err)
	ofListed, committed, err = waiting.Commitment(commitment, p.at)
	require.NoError(t, err)
	_, _, _, err = atNew.Offer(ofListed, p.at)
	requireRefused(t, "kind", err)
	asked, err := remote.Offer{Account: account, Approval: waiting.ApprovalID(), At: now, Device: p.phone.device, Way: remote.WayNumbers}.Sign(p.phone.identity)
	require.NoError(t, err)
	_, err = committed.Offer(asked, p.at)
	requireRefused(t, "commit", err)
	waiting, err = wrongKind.BeginNumbers(p.at, &tries)
	require.NoError(t, err)
	asked, err = remote.Offer{Account: account, Approval: waiting.ApprovalID(), At: now, Device: p.phone.device, Way: remote.WayNumbers}.Sign(p.phone.identity)
	require.NoError(t, err)
	_, committed, err = waiting.Commitment(remote.Commit(asked), p.at)
	require.NoError(t, err)
	_, err = committed.Offer(asked, p.at)
	requireRefused(t, "kind", err)
}

func TestApproval_ByACodeOfTheNewDevice(t *testing.T) {
	p := newPair(t, 22)
	late := p.at.Add(remote.ApprovalLasts)
	scan := func() (*remote.ListedScanned, *remote.NewShowing, remote.Signed) {
		scanning := p.listed.BeginScan(p.at)
		shown, showing, err := p.new.ShowCode(scanning.ApprovalID(), p.at)
		require.NoError(t, err)
		require.Equal(t, scanning.ApprovalID(), showing.ApprovalID())
		_, err = scanning.Scan(showing.Code(), late)
		requireRefused(t, "ended", err)
		scanned, err := scanning.Scan(showing.Code(), p.at)
		require.NoError(t, err)
		_, err = scanning.Scan(showing.Code(), p.at)
		requireRefused(t, "ended", err)
		return scanned, showing, shown
	}
	scanned, showing, shown := scan()
	_, _, _, err := scanned.Offer(shown, late)
	requireRefused(t, "ended", err)
	own, proof, newcomer, err := scanned.Offer(shown, p.at)
	require.NoError(t, err)
	_, _, _, err = scanned.Offer(shown, p.at)
	requireRefused(t, "ended", err)
	_, err = showing.Offer(own, proof, late)
	requireRefused(t, "ended", err)
	sponsor, err := showing.Offer(own, proof, p.at)
	require.NoError(t, err)
	_, err = showing.Offer(own, proof, p.at)
	requireRefused(t, "ended", err)
	p.joins(t, newcomer, sponsor)

	scanned, showing, _ = scan()
	_, _, newcomer, err = scanned.Offer(shown, p.at)
	requireRefused(t, "offer", err)
	require.Zero(t, newcomer)

	// Another device's offer in the same approval.
	scanning := p.listed.BeginScan(p.at)
	_, ofOwn, err := p.new.ShowCode(scanning.ApprovalID(), p.at)
	require.NoError(t, err)
	other := newActor(t, remote.KindPhone, remote.RoleViewer, "Another phone", []int64{1})
	swapped, _, err := remote.AsNew{Account: account, Device: other.device, Identity: other.identity}.ShowCode(scanning.ApprovalID(), p.at)
	require.NoError(t, err)
	scanned, err = scanning.Scan(ofOwn.Code(), p.at)
	require.NoError(t, err)
	_, _, _, err = scanned.Offer(swapped, p.at)
	requireRefused(t, "offer", err)
	proof[0] ^= 1
	sponsor, err = showing.Offer(own, proof, p.at)
	requireRefused(t, "proof", err)
	require.Zero(t, sponsor)

	_, elsewhere, err := p.new.ShowCode(remote.NewRandomID(), p.at)
	require.NoError(t, err)
	_, err = p.listed.BeginScan(p.at).Scan(elsewhere.Code(), p.at)
	requireRefused(t, "code", err)
	_, err = p.listed.BeginScan(p.at).Scan("x", p.at)
	requireRefused(t, "code", err)

	wrongKind := p.listed
	wrongKind.Adds = remote.KindBrowser
	scanning = wrongKind.BeginScan(p.at)
	shown, showing, err = p.new.ShowCode(scanning.ApprovalID(), p.at)
	require.NoError(t, err)
	scanned, err = scanning.Scan(showing.Code(), p.at)
	require.NoError(t, err)
	_, _, _, err = scanned.Offer(shown, p.at)
	requireRefused(t, "kind", err)
}

func TestApproval_ByACodeOfTheListedDevice(t *testing.T) {
	p := newPair(t, 23)
	late := p.at.Add(remote.ApprovalLasts)
	shown, showing, err := p.listed.ShowCode(p.at)
	require.NoError(t, err)
	scanned, err := p.new.Scan(showing.Code(), p.at)
	require.NoError(t, err)
	require.Equal(t, showing.ApprovalID(), scanned.ApprovalID())
	_, _, _, err = scanned.Offer(shown, late)
	requireRefused(t, "ended", err)
	own, proof, sponsor, err := scanned.Offer(shown, p.at)
	require.NoError(t, err)
	_, _, _, err = scanned.Offer(shown, p.at)
	requireRefused(t, "ended", err)
	_, err = showing.Offer(own, proof, late)
	requireRefused(t, "ended", err)
	newcomer, err := showing.Offer(own, proof, p.at)
	require.NoError(t, err)
	_, err = showing.Offer(own, proof, p.at)
	requireRefused(t, "ended", err)

	// Where another entry came first, the person is asked again and it
	// is signed anew.
	entry, err := p.list.SignAdd(newcomer, p.at, p.pc.approval)
	require.NoError(t, err)
	between, err := p.list.SignAddUnchecked(p.browser.device, now, p.pc.id(), p.pc.approval)
	require.NoError(t, err)
	require.NoError(t, p.list.Append(between))
	requireRefused(t, "previous", p.list.Append(entry))
	p.joins(t, newcomer, sponsor)

	_, err = p.new.Scan("x", p.at)
	requireRefused(t, "code", err)
	_, second, err := p.listed.ShowCode(p.at)
	require.NoError(t, err)
	scanned, err = p.new.Scan(second.Code(), p.at)
	require.NoError(t, err)
	_, _, sponsor, err = scanned.Offer(shown, p.at)
	requireRefused(t, "offer", err)
	require.Zero(t, sponsor)
	proof[0] ^= 1
	newcomer, err = second.Offer(own, proof, p.at)
	requireRefused(t, "proof", err)
	require.Zero(t, newcomer)

	wrongKind := p.listed
	wrongKind.Adds = remote.KindPC

	// Another offer in the same approval, as only garam could give it.
	hash, sequence := p.list.Newest()
	swapped, err := remote.Offer{
		Account: account, Adds: remote.KindPhone, Approval: second.ApprovalID(), At: now, Device: p.pc.device, Way: remote.WayQR,
		List: &remote.Place{Hash: hash, ID: p.list.ID(), Sequence: sequence},
	}.Sign(p.pc.identity)
	require.NoError(t, err)
	scanned, err = p.new.Scan(second.Code(), p.at)
	require.NoError(t, err)
	_, _, _, err = scanned.Offer(swapped, p.at)
	requireRefused(t, "offer", err)
	shown, third, err := wrongKind.ShowCode(p.at)
	require.NoError(t, err)
	scanned, err = p.new.Scan(third.Code(), p.at)
	require.NoError(t, err)
	_, _, _, err = scanned.Offer(shown, p.at)
	requireRefused(t, "kind", err)

	code, err := remote.ReadQRCode(third.Code(), false)
	require.NoError(t, err)
	asked, err := remote.Offer{Account: account, Approval: third.ApprovalID(), At: now, Device: p.phone.device, Way: remote.WayQR}.Sign(p.phone.identity)
	require.NoError(t, err)
	_, err = third.Offer(asked, code.Prove(asked), p.at)
	requireRefused(t, "kind", err)
	id := remote.NewRandomID()
	_, last, err := p.new.ShowCode(id, p.at)
	require.NoError(t, err)
	code, err = remote.ReadQRCode(last.Code(), true)
	require.NoError(t, err)
	_, err = last.Offer(asked, code.Prove(asked), p.at)
	requireRefused(t, "offer", err)
}

// locked is a key that its store does not give.
type locked struct{ crypto.Signer }

func (locked) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) {
	return nil, errors.New("the key is locked")
}

func TestApproval_GivesNothingWithoutASignature(t *testing.T) {
	p := newPair(t, 26)
	var tries remote.Tries
	own := p.new
	own.Identity = locked{}
	by := p.listed
	by.Identity = locked{}
	id := remote.NewRandomID()

	_, numbers, err := own.BeginNumbers(id, p.at, &tries)
	require.ErrorContains(t, err, "locked")
	require.Nil(t, numbers)
	_, showing, err := own.ShowCode(id, p.at)
	require.ErrorContains(t, err, "locked")
	require.Nil(t, showing)
	_, listedShowing, err := by.ShowCode(p.at)
	require.ErrorContains(t, err, "locked")
	require.Nil(t, listedShowing)

	waiting, err := by.BeginNumbers(p.at, &tries)
	require.NoError(t, err)
	_, committed, err := waiting.Commitment(remote.Hash{}, p.at)
	require.ErrorContains(t, err, "locked")
	require.Nil(t, committed)

	shown, listedShowing, err := p.listed.ShowCode(p.at)
	require.NoError(t, err)
	scanned, err := own.Scan(listedShowing.Code(), p.at)
	require.NoError(t, err)
	_, _, sponsor, err := scanned.Offer(shown, p.at)
	require.ErrorContains(t, err, "locked")
	require.Zero(t, sponsor)

	scanning := by.BeginScan(p.at)
	shown, showing, err = p.new.ShowCode(scanning.ApprovalID(), p.at)
	require.NoError(t, err)
	listedScanned, err := scanning.Scan(showing.Code(), p.at)
	require.NoError(t, err)
	_, _, newcomer, err := listedScanned.Offer(shown, p.at)
	require.ErrorContains(t, err, "locked")
	require.Zero(t, newcomer)
}
