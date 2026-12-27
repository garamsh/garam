package remote_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

type offerCase struct {
	Name string `json:"name"`
	// By is "new" or "listed", whose offer this is.
	By      string          `json:"by"`
	ID      remote.RandomID `json:"approval"`
	Way     remote.Way      `json:"way"`
	Kind    remote.Kind     `json:"kind"`
	Offer   remote.Signed   `json:"offer"`
	Refused string          `json:"refused,omitempty"`
}

type qrCase struct {
	Name     string        `json:"name"`
	ByNew    bool          `json:"byNew"`
	Text     string        `json:"text"`
	Shown    remote.Signed `json:"shown"`
	Scanning remote.Signed `json:"scanning"`
	Proof    remote.Hash   `json:"proof"`
	Refused  string        `json:"refused,omitempty"`
}

type numberCase struct {
	Name       string        `json:"name"`
	Commitment remote.Hash   `json:"commitment"`
	New        remote.Signed `json:"new"`
	Listed     remote.Signed `json:"listed"`
	First      string        `json:"first,omitempty"`
	Second     string        `json:"second,omitempty"`
	Refused    string        `json:"refused,omitempty"`
}

type typedCase struct {
	Name    string `json:"name"`
	Right   string `json:"right"`
	Typed   string `json:"typed"`
	Refused string `json:"refused,omitempty"`
}

// triesCase is a device on which a wrong number was typed at each time
// of Wrong, and that begins an approval by numbers at At.
type triesCase struct {
	Name    string  `json:"name"`
	Wrong   []int64 `json:"wrong"`
	At      int64   `json:"at"`
	Refused string  `json:"refused,omitempty"`
}

type joinCase struct {
	Name    string          `json:"name"`
	Own     remote.Device   `json:"own"`
	Listed  remote.Signed   `json:"listed"`
	Entries []remote.Signed `json:"entries"`
	Refused string          `json:"refused,omitempty"`
}

type claimCase struct {
	Name    string        `json:"name"`
	Session string        `json:"session"`
	Claim   remote.Signed `json:"claim"`
	Refused string        `json:"refused,omitempty"`
}

type approvalVectors struct {
	Account string       `json:"account"`
	Offers  []offerCase  `json:"offers"`
	QR      []qrCase     `json:"qr"`
	Numbers []numberCase `json:"numbers"`
	Typed   []typedCase  `json:"typed"`
	Tries   []triesCase  `json:"tries"`
	Joins   []joinCase   `json:"joins"`
}

// offers are the two offers of one approval.
func offers(t *testing.T, id remote.RandomID, way remote.Way, new, by actor, l *remote.List) (ofNew, ofListed remote.Signed) {
	t.Helper()
	hash, sequence := l.Newest()
	ofNew, err := remote.Offer{Account: account, Approval: id, At: now, Device: new.device, Way: way}.Sign(new.identity)
	require.NoError(t, err)
	ofListed, err = remote.Offer{
		Account: account, Adds: new.device.Kind, Approval: id, At: now, Device: by.device, Way: way,
		List: &remote.Place{Hash: hash, ID: l.ID(), Sequence: sequence},
	}.Sign(by.identity)
	require.NoError(t, err)
	return ofNew, ofListed
}

func TestApproval_Vectors(t *testing.T) {
	c := newCast(t, 6)
	l := listed(t, c.pc, c.phone)
	id := remote.NewRandomID()
	made := approvalVectors{Account: account}

	ofNew, ofListed := offers(t, id, remote.WayNumbers, c.laptop, c.pc, l)
	offer := func(name, by string, kind remote.Kind, o remote.Signed, refused string) {
		made.Offers = append(made.Offers, offerCase{name, by, id, remote.WayNumbers, kind, o, refused})
	}
	offer("the new device's", "new", remote.KindPC, ofNew, "")
	offer("the listed device's", "listed", remote.KindPC, ofListed, "")
	offer("a new device of another kind than was chosen", "new", remote.KindBrowser, ofNew, "kind")
	offer("a listed device that adds another kind", "listed", remote.KindBrowser, ofListed, "kind")
	offer("the listed device's where the new one's belongs", "new", remote.KindPC, ofListed, "offer")
	offer("the new device's where the listed one's belongs", "listed", remote.KindPC, ofNew, "offer")
	changeNew := func(name, refused string, oldNew ...string) {
		offer(name, "new", remote.KindPC, resign(t, "approval-offer", ofNew, c.laptop.identity, oldNew...), refused)
	}
	changeNew("another account", "offer", `{"account":"`+account, `{"account":"`+account+"0")
	changeNew("another approval", "offer", string(must(t, id[:])), "AAAAAAAAAAAAAAAAAAAAAA")
	changeNew("another way", "offer", `"way":"numbers"`, `"way":"qr"`)
	changeNew("a device with an unknown member", "form", `"kind":"pc"`, `"kind":"pc","length":1`)
	offer("the listed device's with an unknown member", "listed", remote.KindPC, resign(t, "approval-offer", ofListed, c.pc.identity, `"v":1,"way"`, `"v":1,"w":1,"way"`), "form")
	changeNew("a device that breaks a rule", "device", `"role":"host"`, `"role":"guest"`)
	adds, place := `"adds":"pc",`, listMember(t, ofListed)
	changeNew("the new device's that adds", "offer", `"approval":"`, adds+`"approval":"`)
	changeNew("the new device's with a list", "offer", `"random":`, place+`"random":`)
	offer("the listed device's that adds nothing", "listed", remote.KindPC, resign(t, "approval-offer", ofListed, c.pc.identity, adds, ""), "offer")
	offer("the listed device's without a list", "listed", remote.KindPC, resign(t, "approval-offer", ofListed, c.pc.identity, place, ""), "offer")
	offer("signed by another key", "new", remote.KindPC, signRaw(t, "approval-offer", ofNew.Document, c.phone.identity), "offer")
	_, byBrowser := offers(t, id, remote.WayNumbers, c.laptop, c.browser, l)
	offer("a browser that approves", "listed", remote.KindPC, byBrowser, "offer")

	first, second := remote.TwoNumbers(ofNew, ofListed)
	again, _ := offers(t, id, remote.WayNumbers, c.laptop, c.pc, l)
	_, mitm := offers(t, id, remote.WayNumbers, c.laptop, c.phone, l)
	otherFirst, otherSecond := remote.TwoNumbers(ofNew, mitm)
	made.Numbers = []numberCase{
		{"two computers", remote.Commit(ofNew), ofNew, ofListed, first, second, ""},
		{"another device in the listed one's place", remote.Commit(ofNew), ofNew, mitm, otherFirst, otherSecond, ""},
		{"an offer other than the one committed to", remote.Commit(ofNew), again, ofListed, "", "", "commit"},
		{"a commitment made for another purpose", remote.PurposeOffer.Hash(ofNew.Document), ofNew, ofListed, "", "", "commit"},
	}
	require.NotEqual(t, first, otherFirst)
	require.NotEqual(t, second, otherSecond)

	made.Typed = []typedCase{
		{"the number", "012345", "012345", ""},
		{"another number", "012345", "012346", "number"},
		{"without its zero", "012345", "12345", "number"},
		{"nothing", "012345", "", "number"},
	}
	const hour = 60 * minute
	made.Tries = []triesCase{
		{"none was wrong", []int64{}, now, ""},
		{"four within an hour", []int64{now, now + 1, now + 2, now + 3}, now + 4, ""},
		{"five within an hour", []int64{now, now + 1, now + 2, now + 3, now + hour - 1}, now + hour - 1, "tries"},
		{"almost an hour after the fifth", []int64{now, now + 1, now + 2, now + 3, now + 4}, now + hour + 3, "tries"},
		{"an hour after the fifth", []int64{now, now + 1, now + 2, now + 3, now + 4}, now + hour + 4, ""},
		{"the first one an hour before the fifth", []int64{now, now + 1, now + 2, now + 3, now + hour}, now + hour, ""},
	}

	phoneNew, phoneListed := offers(t, id, remote.WayQR, c.browser, c.phone, l)
	for _, byNew := range []bool{true, false} {
		shown, scanning, side := phoneNew, phoneListed, "the new device shows it"
		if !byNew {
			shown, scanning, side = phoneListed, phoneNew, "the listed device shows it"
		}
		code := remote.NewQRCode(id, byNew, shown)
		proof := code.Prove(scanning)
		wrong := code
		wrong.Secret[0] ^= 1
		made.QR = append(made.QR,
			qrCase{side, byNew, code.Text(), shown, scanning, proof, ""},
			qrCase{side + ", read as the other side's", !byNew, code.Text(), shown, scanning, proof, "code"},
			qrCase{side + ", and garam carries another offer", byNew, code.Text(), ofNew, scanning, proof, "offer"},
			qrCase{side + ", and the proof is by another secret", byNew, code.Text(), shown, scanning, wrong.Prove(scanning), "proof"},
			qrCase{side + ", and the proof is of another offer", byNew, code.Text(), shown, scanning, code.Prove(shown), "proof"},
		)
	}
	text := made.QR[0].Text
	require.Len(t, text, 112)
	for _, bad := range [][2]string{
		{"a link", "https://example.org/" + text},
		{"a code without its first four letters", text[4:]},
		{"a code with a letter that is none of base64url", text[:111] + "*"},
		{"a code that is cut", text[:108]},
		{"a code with padding", text + "="},
	} {
		made.QR = append(made.QR, qrCase{bad[0], true, bad[1], phoneNew, phoneListed, made.QR[0].Proof, "code"})
	}

	raw, err := base64.RawURLEncoding.DecodeString(made.QR[5].Text[4:])
	require.NoError(t, err)
	raw[0] = 3
	neither := "RD1." + base64.RawURLEncoding.EncodeToString(raw)
	made.QR = append(made.QR, qrCase{"a side that is neither", false, neither, phoneListed, phoneNew, made.QR[5].Proof, "code"})

	joined, err := remote.ReadList(account, l.Entries(), nil)
	require.NoError(t, err)
	take := func(on *remote.List, device remote.Device, by actor) {
		entry, err := on.SignAddUnchecked(device, now, by.id(), by.approval)
		require.NoError(t, err)
		require.NoError(t, on.Take(entry))
	}
	take(joined, c.laptop.device, c.pc)
	join := func(name string, own remote.Device, on *remote.List, refused string, placeChanged ...string) {
		ofListed := ofListed
		if len(placeChanged) > 0 {
			ofListed = resign(t, "approval-offer", ofListed, c.pc.identity, placeChanged...)
		}
		made.Joins = append(made.Joins, joinCase{name, own, ofListed, on.Entries(), refused})
	}
	join("the list goes on and adds this device", c.laptop.device, joined, "")
	later := listed(t, c.pc, c.phone)
	take(later, c.browser.device, c.phone)
	take(later, c.laptop.device, c.pc)
	at, _ := l.Newest()
	unknown := c.pc.id().String()
	join("another list's ID", c.laptop.device, joined, "approval_list", `"id":"`+l.ID().String(), `"id":"`+unknown)
	join("another sequence than the entry's", c.laptop.device, joined, "approval_list", `"sequence":2`, `"sequence":1`)
	join("a hash that is nowhere, with the sequence 0", c.laptop.device, joined, "approval_list",
		`"hash":"`+at.String(), `"hash":"`+unknown, `"sequence":2`, `"sequence":0`)
	join("another entry came between", c.laptop.device, later, "")
	join("the list does not add this device", c.laptop.device, l, "approval_list")
	other := listed(t, c.pc, c.phone)
	take(other, c.laptop.device, c.phone)
	join("another device signed", c.laptop.device, other, "approval_list")
	anew := listed(t, c.pc)
	take(anew, c.laptop.device, c.pc)
	join("a list without the place that was told", c.laptop.device, anew, "approval_list")
	renamed := c.laptop.device
	renamed.Role = remote.RoleBoth
	changed := listed(t, c.pc, c.phone)
	take(changed, renamed, c.pc)
	join("the entry gives this device another role", c.laptop.device, changed, "approval_list")
	before := listed(t, c.pc, c.laptop, c.phone)
	own := string(must(t, c.pc.device.ApprovalKey.Key))
	join("the offer had another approval key than the entry", c.laptop.device, joined, "approval_list",
		own, string(must(t, c.phone.device.ApprovalKey.Key)))
	gone := listed(t, c.pc, c.phone)
	take(gone, c.laptop.device, c.pc)
	removal, err := gone.SignRemove(c.pc.id(), now, c.phone.id(), c.phone.approval)
	require.NoError(t, err)
	require.NoError(t, gone.Take(removal))
	join("the device that signed was removed since", c.laptop.device, gone, "approval_list")
	join("the entry stands before the place that was told", c.laptop.device, before, "approval_list")

	file := vectors(t, "approvals.json", made)
	for _, tc := range file.Offers {
		t.Run("offer/"+tc.Name, func(t *testing.T) {
			err := remote.ReadOffer(file.Account, tc.ID, tc.Way, tc.By == "new", tc.Kind, tc.Offer)
			requireRefused(t, tc.Refused, err)
		})
	}
	for _, tc := range file.Numbers {
		t.Run("numbers/"+tc.Name, func(t *testing.T) {
			err := remote.CheckCommitment(tc.Commitment, tc.New)
			requireRefused(t, tc.Refused, err)
			if err != nil {
				return
			}
			first, second := remote.TwoNumbers(tc.New, tc.Listed)
			require.Equal(t, []string{tc.First, tc.Second}, []string{first, second})
			require.Len(t, first+second, 12)
		})
	}
	for _, tc := range file.QR {
		t.Run("qr/"+tc.Name, func(t *testing.T) {
			code, err := remote.ReadQRCode(tc.Text, tc.ByNew)
			if err == nil {
				require.Equal(t, tc.Text, code.Text())
				err = code.CheckOffer(tc.Shown)
			}
			if err == nil {
				err = code.CheckProof(tc.Scanning, tc.Proof)
			}
			requireRefused(t, tc.Refused, err)
		})
	}
	for _, tc := range file.Typed {
		t.Run("typed/"+tc.Name, func(t *testing.T) {
			requireRefused(t, tc.Refused, remote.TypeNumber(tc.Right, tc.Typed, time.UnixMilli(now), &remote.Tries{}))
		})
	}
	for _, tc := range file.Tries {
		t.Run("tries/"+tc.Name, func(t *testing.T) {
			var tries remote.Tries
			for _, at := range tc.Wrong {
				requireRefused(t, "number", remote.TypeNumber("012345", "012346", time.UnixMilli(at), &tries))
				// Kept across a restart.
				b, err := json.Marshal(tries)
				require.NoError(t, err)
				tries = remote.Tries{}
				require.NoError(t, json.Unmarshal(b, &tries))
			}
			at := time.UnixMilli(tc.At)
			_, err := remote.AsListed{List: l, Device: c.pc.device, Identity: c.pc.identity, Adds: remote.KindPC}.BeginNumbers(at, &tries)
			requireRefused(t, tc.Refused, err)
			_, _, err = remote.AsNew{Account: account, Device: c.laptop.device, Identity: c.laptop.identity}.BeginNumbers(id, at, &tries)
			requireRefused(t, tc.Refused, err)
			requireRefused(t, tc.Refused, remote.TypeNumber("012345", "012345", at, &tries))
		})
	}
	for _, tc := range file.Joins {
		t.Run("join/"+tc.Name, func(t *testing.T) {
			l, err := remote.ReadList(file.Account, tc.Entries, nil)
			require.NoError(t, err)
			sponsor, err := remote.SponsorOf(file.Account, tc.Own, remote.WayNumbers, id, tc.Listed)
			require.NoError(t, err)
			requireRefused(t, tc.Refused, l.Joined(sponsor))
		})
	}
}

// listMember is the member list of an offer, as the document writes it.
func listMember(t *testing.T, offer remote.Signed) string {
	t.Helper()
	text := string(offer.Document)
	from, to := strings.Index(text, `"list":`), strings.Index(text, `"random":`)
	require.Less(t, from, to)
	return text[from:to]
}

func TestReadClaim_Vectors(t *testing.T) {
	c := newCast(t, 7)
	l := listed(t, c.pc, c.browser)
	type claimVectors struct {
		Account string          `json:"account"`
		Entries []remote.Signed `json:"entries"`
		Cases   []claimCase     `json:"cases"`
	}
	claim, err := remote.Claim{Account: account, At: now, Device: c.pc.id(), Session: "session-1"}.Sign(c.pc.identity)
	require.NoError(t, err)
	stranger, err := remote.Claim{Account: account, At: now, Device: c.phone.id(), Session: "session-1"}.Sign(c.phone.identity)
	require.NoError(t, err)
	file := vectors(t, "sessions.json", claimVectors{Account: account, Entries: l.Entries(), Cases: []claimCase{
		{"this session", "session-1", claim, ""},
		{"another session", "session-2", claim, "claim"},
		{"another form", "session-1", resign(t, "session", claim, c.pc.identity, `"v":1`, `"v":1,"x":1`), "form"},
		{"another key", "session-1", signRaw(t, "session", claim.Document, c.browser.identity), "signature"},
		{"another purpose", "session-1", signRaw(t, "leaving", claim.Document, c.pc.identity), "signature"},
		{"another account", "session-1", resign(t, "session", claim, c.pc.identity, "user/1000", "user/1001"), "account"},
		{"a device that is not listed", "session-1", stranger, "device_unknown"},
	}})
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			l, err := remote.ReadList(file.Account, file.Entries, nil)
			require.NoError(t, err)
			_, err = l.ReadClaim(tc.Claim, tc.Session)
			requireRefused(t, tc.Refused, err)
		})
	}

	entry, _ := l.Newest()
	own, err := remote.Claim{Account: account, At: now, Device: c.browser.id(), Session: "s"}.Sign(c.browser.identity)
	require.NoError(t, err)
	id, err := l.ReadClaim(own, "s")
	require.NoError(t, err)
	require.Equal(t, c.browser.id(), id)
	leaving, err := remote.Leaving{Account: account, Device: c.browser.id(), Entry: entry}.Sign(c.browser.identity)
	require.NoError(t, err)
	require.NoError(t, l.Leave(leaving))
	_, err = l.ReadClaim(own, "s")
	requireRefused(t, "device_unknown", err)
}
