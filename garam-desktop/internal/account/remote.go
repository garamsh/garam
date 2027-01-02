package account

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	devices "github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	format "github.com/garamsh/garam/lib/remote"
	"github.com/garamsh/garam/lib/session"
)

// remoteLine is the longest line of a device's stream: an envelope is
// under 100,000 characters.
const remoteLine = 1 << 20

// remotePages bounds how many pages garam may answer for one list, each
// of 100 entries or devices.
const remotePages = 100

// remoteAnswer bounds one answer of these routes. The longest is a page
// of 100 devices, each with two signed documents of 16 KiB in base64.
const remoteAnswer = 5 << 20

// The reasons garam refuses a remote route with that a device acts by.
const (
	reasonListMoved  = "remote.list_moved"
	reasonOtherList  = "remote.other_list"
	reasonNoApproval = "remote.no_approval"
	reasonSequence   = "remote.sequence"
	reasonSignIn     = "sign_in_again"
	reasonBoxFull    = "remote.box_full"
	reasonOther      = "remote.other_device"
)

// Remote carries what the person's devices say to each other
// (ADR-0447), as the person.
type Remote struct {
	Client *Client
	// Open opens a page in the person's browser.
	Open func(url string) error
	// Finish waits for the person to come back from the sign-in, and does
	// all that a sign-in to the app does. It answers
	// session.ErrOtherPerson, and changes nothing, for another's.
	Finish func(ctx context.Context, person string) error
	// idle is how long the stream may say nothing; zero is liveIdle.
	idle time.Duration
}

var _ devices.Relay = Remote{}

// SignInAgain implements remote.Relay.
func (r Remote) SignInAgain(ctx context.Context, account string) error {
	shown, err := r.Client.StartSignInAgain(ctx)
	if err != nil {
		return err
	}
	if err := r.Open(shown.URL); err != nil {
		return errorx.Wrap(err, "open the sign-in in the browser", errorx.KindUnavailable)
	}
	err = r.Finish(ctx, account)
	if errors.Is(err, session.ErrOtherPerson) {
		return devices.ErrOtherAccount
	}
	return err
}

// remoteRefusal is refusal, as package remote knows it.
func remoteRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var said refused
	errors.As(err, &said)
	switch said.code {
	case reasonListMoved:
		return devices.ErrListMoved
	case reasonOtherList:
		return devices.ErrOtherList
	case reasonNoApproval:
		return devices.ErrNoApproval
	case reasonSequence:
		return devices.ErrSequence
	case reasonSignIn:
		return devices.ErrSignInAgain
	case reasonBoxFull:
		return devices.ErrBoxFull
	}
	if resp.StatusCode == http.StatusNotFound {
		return devices.ErrUnserved
	}
	return err
}

// call makes one bounded call of garam as the person, and refuses every
// status but want.
func (r Remote) call(ctx context.Context, what string, want int, do func(context.Context, *platformsdk.ClientWithResponses) (*http.Response, []byte, error)) error {
	ctx, cancel := r.Client.bounded(ctx)
	defer cancel()
	api, err := r.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	client, ok := api.ClientInterface.(*platformsdk.Client)
	if !ok {
		return errorx.New(errorx.KindInternal, "the API client is of another kind")
	}
	short := *client
	short.Client = shortAnswers{client.Client}
	resp, body, err := do(ctx, &platformsdk.ClientWithResponses{ClientInterface: &short})
	if err != nil {
		return errorx.Wrap(err, what, errorx.KindUnavailable)
	}
	if resp.StatusCode != want {
		return remoteRefusal(resp, body)
	}
	return nil
}

// shortAnswers fails the reading of an answer longer than remoteAnswer.
type shortAnswers struct{ platformsdk.HttpRequestDoer }

func (s shortAnswers) Do(r *http.Request) (*http.Response, error) {
	resp, err := s.HttpRequestDoer.Do(r)
	if err == nil {
		resp.Body = http.MaxBytesReader(nil, resp.Body, remoteAnswer)
	}
	return resp, err
}

// unread is an answer of garam's that is not in its form.
func unread(what string, err error) error {
	return errorx.Wrap(err, "read "+what, errorx.KindUnavailable)
}

func placeOf(l *platformsdk.RemoteList) (*devices.Place, error) {
	if l == nil {
		return nil, nil
	}
	p := &devices.Place{Sequence: l.Sequence}
	if err := errors.Join(p.ID.UnmarshalText([]byte(l.Id)), p.Hash.UnmarshalText([]byte(l.Hash))); err != nil {
		return nil, unread("where the list of devices stands", err)
	}
	return p, nil
}

func signedOf(d platformsdk.RemoteSignedDocument) (format.Signed, error) {
	var s format.Signed
	err := errors.Join(s.Document.UnmarshalText([]byte(d.Document)), s.Signature.UnmarshalText([]byte(d.Signature)))
	if err != nil {
		return format.Signed{}, unread("a signed document", err)
	}
	return s, nil
}

func signedOrNone(d *platformsdk.RemoteSignedDocument) (*format.Signed, error) {
	if d == nil {
		return nil, nil
	}
	s, err := signedOf(*d)
	return &s, err
}

func hashOrNone(text *string) (*format.Hash, error) {
	if text == nil {
		return nil, nil
	}
	var h format.Hash
	if err := h.UnmarshalText([]byte(*text)); err != nil {
		return nil, unread("a hash", err)
	}
	return &h, nil
}

// textOf is b as garam is given it.
func textOf(b format.Bytes) string {
	text, _ := b.MarshalText()
	return string(text)
}

func documentOf(s format.Signed) platformsdk.RemoteSignedDocument {
	return platformsdk.RemoteSignedDocument{Document: textOf(s.Document), Signature: textOf(s.Signature)}
}

func approvalID(id format.RandomID) string { return textOf(id[:]) }

// Standing implements remote.Relay.
func (r Remote) Standing(ctx context.Context) (devices.Standing, error) {
	var got *platformsdk.RemoteState
	err := r.call(ctx, "read where the list of devices stands", http.StatusOK, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.GetMyRemoteWithResponse(ctx)
		if err != nil {
			return nil, nil, err
		}
		got = resp.JSON200
		return resp.HTTPResponse, resp.Body, nil
	})
	if err != nil {
		return devices.Standing{}, err
	}
	// An answer that names nobody is not garam's yes.
	if got == nil || got.Account == "" {
		return devices.Standing{}, unread("where the list of devices stands", errNoBody)
	}
	if err := r.Client.session.KnownAs(got.Account); err != nil {
		return devices.Standing{}, err
	}
	list, err := placeOf(got.List)
	return devices.Standing{Account: got.Account, Session: got.Session, List: list}, err
}

// errNoBody is an answer without the body its status has.
var errNoBody = errorx.New(errorx.KindUnavailable, "the API answered no body")

// Begin implements remote.Relay.
func (r Remote) Begin(ctx context.Context, entry format.Signed, replaces *format.Hash) error {
	body := platformsdk.RemoteListBegin{Entry: documentOf(entry)}
	if replaces != nil {
		last := replaces.String()
		body.Replaces = &last
	}
	return r.call(ctx, "begin a list of devices", http.StatusCreated, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.BeginMyRemoteListWithResponse(ctx, body)
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}

// Entries implements remote.Relay.
func (r Remote) Entries(ctx context.Context, list format.Hash, after int64) ([]format.Signed, error) {
	var all []format.Signed
	params := &platformsdk.ListMyRemoteEntriesParams{After: &after}
	for range remotePages {
		var page *platformsdk.RemoteEntryPage
		err := r.call(ctx, "read the list of devices", http.StatusOK, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
			resp, err := api.ListMyRemoteEntriesWithResponse(ctx, list.String(), params)
			if err != nil {
				return nil, nil, err
			}
			page = resp.JSON200
			return resp.HTTPResponse, resp.Body, nil
		})
		if err != nil {
			return nil, err
		}
		if page == nil {
			return nil, unread("the list of devices", errNoBody)
		}
		for _, entry := range page.Entries {
			signed, err := signedOf(entry)
			if err != nil {
				return nil, err
			}
			all = append(all, signed)
		}
		if text(page.NextPageToken) == "" {
			return all, nil
		}
		params.PageToken = page.NextPageToken
	}
	return nil, errorx.New(errorx.KindResourceExhausted, "the list of devices is longer than this app reads")
}

// Append implements remote.Relay.
func (r Remote) Append(ctx context.Context, list format.Hash, entry format.Signed) error {
	return r.call(ctx, "add to the list of devices", http.StatusCreated, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.AppendMyRemoteEntryWithResponse(ctx, list.String(), documentOf(entry))
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}

// Known implements remote.Relay.
func (r Remote) Known(ctx context.Context) ([]devices.Known, error) {
	var all []devices.Known
	params := &platformsdk.ListMyRemoteDevicesParams{}
	for range remotePages {
		var page *platformsdk.RemoteDevicePage
		err := r.call(ctx, "read the devices' keys", http.StatusOK, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
			resp, err := api.ListMyRemoteDevicesWithResponse(ctx, params)
			if err != nil {
				return nil, nil, err
			}
			page = resp.JSON200
			return resp.HTTPResponse, resp.Body, nil
		})
		if err != nil {
			return nil, err
		}
		if page == nil {
			return nil, unread("the devices' keys", errNoBody)
		}
		for _, one := range page.Devices {
			known := devices.Known{Connected: one.Connected}
			if err := known.Device.UnmarshalText([]byte(one.Device)); err != nil {
				return nil, unread("a device's ID", err)
			}
			if known.Document, err = signedOf(one.KeyDocument); err != nil {
				return nil, err
			}
			all = append(all, known)
		}
		if text(page.NextPageToken) == "" {
			return all, nil
		}
		params.PageToken = page.NextPageToken
	}
	return nil, errorx.New(errorx.KindResourceExhausted, "there are more devices than this app reads")
}

// Publish implements remote.Relay.
func (r Remote) Publish(ctx context.Context, device format.Hash, document format.Signed) error {
	return r.call(ctx, "publish this PC's key", http.StatusNoContent, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.PutMyRemoteKeyDocumentWithResponse(ctx, device.String(), documentOf(document))
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}

// Claim implements remote.Relay.
func (r Remote) Claim(ctx context.Context, device format.Hash, claim format.Signed) error {
	err := r.call(ctx, "say that this sign-in is this PC's", http.StatusNoContent, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.ClaimMyRemoteDeviceWithResponse(ctx, device.String(), documentOf(claim))
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
	var said refused
	if errors.As(err, &said) && said.code == reasonOther {
		return devices.ErrClaimed
	}
	return err
}

// Follow implements remote.Relay. A stream that says nothing for
// liveIdle, not even garam's comment line, has ended.
func (r Remote) Follow(ctx context.Context, device format.Hash, on func(devices.Event) error) error {
	return r.follow(ctx, "follow what is sent to this PC", func(ctx context.Context, api *platformsdk.Client) (*http.Response, error) {
		return api.StreamMyRemoteDevice(ctx, device.String())
	}, on)
}

// FollowAsks implements remote.Relay. Whatever else comes on the stream is
// dropped.
func (r Remote) FollowAsks(ctx context.Context, on func(devices.Asked) error) error {
	return r.follow(ctx, "follow the requests to this PC", func(ctx context.Context, api *platformsdk.Client) (*http.Response, error) {
		return api.StreamMyRemoteRequests(ctx)
	}, func(e devices.Event) error {
		if e.Asked == nil {
			return nil
		}
		return on(*e.Asked)
	})
}

// Answer implements remote.Relay.
func (r Remote) Answer(ctx context.Context, ask string, answer devices.Answer) error {
	body := platformsdk.RemoteAskAnswer{Answer: platformsdk.RemoteAskAnswerAnswer(answer)}
	return r.call(ctx, "answer the request to this PC", http.StatusNoContent, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.AnswerMyRemoteAskWithResponse(ctx, ask, body)
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}

// follow holds one of this PC's streams, which ends where it says nothing
// for longer than garam's beats.
func (r Remote) follow(ctx context.Context, what string, open func(context.Context, *platformsdk.Client) (*http.Response, error), on func(devices.Event) error) error {
	signedIn, err := r.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	quiet := cmp.Or(r.idle, liveIdle)
	idle := time.AfterFunc(quiet, cancel)
	defer idle.Stop()
	api, ok := signedIn.ClientInterface.(*platformsdk.Client)
	if !ok {
		return errorx.New(errorx.KindInternal, "the API client is of another kind")
	}
	resp, err := open(ctx, api)
	if err != nil {
		return errorx.Wrap(err, what, errorx.KindUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return remoteRefusal(resp, body)
	}
	return readRemote(resp.Body, func() { idle.Reset(quiet) }, func(e devices.Event) error {
		// What an event has the PC do is no silence of garam's.
		idle.Stop()
		defer idle.Reset(quiet)
		return on(e)
	})
}

// readRemote reads a device's stream from r. alive is called for every
// line. An event it does not know is passed over.
func readRemote(r io.Reader, alive func(), on func(devices.Event) error) error {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 0, 64<<10), remoteLine)
	var event string
	var data strings.Builder
	for scan.Scan() {
		alive()
		line := scan.Text()
		switch {
		case line == "":
			e, known, err := remoteEvent(event, data.String())
			if err != nil {
				return err
			}
			event = ""
			data.Reset()
			if known {
				if err := on(e); err != nil {
					return err
				}
			}
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if data.Len()+len(line) > remoteLine {
				return unread("the stream to this PC", bufio.ErrTooLong)
			}
			data.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	return errorx.Wrap(scan.Err(), "read the stream to this PC", errorx.KindUnavailable)
}

func remoteEvent(event, data string) (e devices.Event, known bool, err error) {
	const what = "an event of the stream to this PC"
	switch event {
	case "list":
		var l platformsdk.RemoteList
		if err := json.Unmarshal([]byte(data), &l); err != nil {
			return devices.Event{}, false, unread(what, err)
		}
		e.Moved, err = placeOf(&l)
	case "keys":
		e.Keys = true
	case "envelope":
		var sealed platformsdk.RemoteEnvelope
		if err := json.Unmarshal([]byte(data), &sealed); err != nil {
			return devices.Event{}, false, unread(what, err)
		}
		e.Envelope, err = envelopeOf(sealed.Head, sealed.Signature, sealed.Ciphertext)
	case "ended":
		var head platformsdk.RemoteEndedEnvelope
		if err := json.Unmarshal([]byte(data), &head); err != nil {
			return devices.Event{}, false, unread(what, err)
		}
		e.Ended, err = envelopeOf(head.Head, head.Signature, "")
	case "ready":
		var ready platformsdk.RemoteReady
		if err := json.Unmarshal([]byte(data), &ready); err != nil {
			return devices.Event{}, false, unread(what, err)
		}
		e.Ready = &devices.Ready{Now: ready.Now, Kept: map[format.Hash]int64{}}
		for _, one := range ready.Kept {
			from, bad := hashOrNone(&one.From)
			if bad != nil {
				return devices.Event{}, false, bad
			}
			e.Ready.Kept[*from] = one.Number
		}
	case "device":
		var presence struct {
			Device    string `json:"device"`
			Connected bool   `json:"connected"`
		}
		if err := json.Unmarshal([]byte(data), &presence); err != nil {
			return devices.Event{}, false, unread(what, err)
		}
		device, bad := hashOrNone(&presence.Device)
		if bad != nil || device == nil {
			return devices.Event{}, false, bad
		}
		e.Present = &devices.Presence{Device: *device, On: presence.Connected}
	case "ask":
		var asked platformsdk.RemoteAsk
		if err := json.Unmarshal([]byte(data), &asked); err != nil {
			return devices.Event{}, false, unread(what, err)
		}
		// A way this app does not know is not one it can answer.
		if asked.Way != platformsdk.RemoteAskWayQr || asked.Ask == "" || asked.Session == "" {
			return devices.Event{}, false, nil
		}
		e.Asked = &devices.Asked{ID: asked.Ask, Session: asked.Session}
		if asked.Name != nil {
			e.Asked.Name = *asked.Name
		}
	default:
		return devices.Event{}, false, nil
	}
	return e, err == nil, err
}

func envelopeOf(head, signature, ciphertext string) (*format.Envelope, error) {
	var e format.Envelope
	if err := errors.Join(e.Head.UnmarshalText([]byte(head)), e.Signature.UnmarshalText([]byte(signature)),
		e.Ciphertext.UnmarshalText([]byte(ciphertext))); err != nil {
		return nil, unread("an envelope", err)
	}
	return &e, nil
}

// Send implements remote.Relay.
func (r Remote) Send(ctx context.Context, e format.Envelope, wake bool) error {
	body := platformsdk.RemoteEnvelopeSend{Envelope: platformsdk.RemoteEnvelope{
		Head: textOf(e.Head), Signature: textOf(e.Signature), Ciphertext: textOf(e.Ciphertext),
	}}
	if wake {
		body.Wake = &wake
	}
	return r.call(ctx, "send to a device", http.StatusCreated, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.SendMyRemoteEnvelopeWithResponse(ctx, body)
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}

// Taken implements remote.Relay.
func (r Remote) Taken(ctx context.Context, device format.Hash, taken []devices.Name) error {
	var body platformsdk.RemoteTaken
	for _, one := range taken {
		body.Envelopes = append(body.Envelopes, platformsdk.RemoteEnvelopeName{
			From: one.From.String(), Class: platformsdk.RemoteEnvelopeNameClass(one.Class), Number: one.Number,
			CiphertextHash: one.CiphertextHash.String(),
		})
	}
	return r.call(ctx, "say what this PC took", http.StatusNoContent, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.TookMyRemoteEnvelopesWithResponse(ctx, device.String(), body)
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}

// BeginApproval implements remote.Relay.
func (r Remote) BeginApproval(ctx context.Context, id format.RandomID, adds format.Kind, way format.Way, asker string) error {
	body := platformsdk.RemoteApprovalBegin{
		Approval: approvalID(id), Way: platformsdk.RemoteApprovalBeginWay(way), Adds: new(platformsdk.RemoteApprovalBeginAdds(adds)),
	}
	if asker != "" {
		body.For = &asker
	}
	return r.call(ctx, "begin the approval of a device", http.StatusCreated, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.BeginMyRemoteApprovalWithResponse(ctx, body)
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}

// OpenApproval implements remote.Relay.
func (r Remote) OpenApproval(ctx context.Context) (devices.Carried, error) {
	const what = "read the approval that is open"
	var got *platformsdk.RemoteApproval
	err := r.call(ctx, what, http.StatusOK, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.GetMyOpenRemoteApprovalWithResponse(ctx)
		if err != nil {
			return nil, nil, err
		}
		got = resp.JSON200
		return resp.HTTPResponse, resp.Body, nil
	})
	if err != nil {
		return devices.Carried{}, err
	}
	if got == nil {
		return devices.Carried{}, unread("the approval", errNoBody)
	}
	c := devices.Carried{Way: format.Way(got.Way)}
	if got.Adds != nil {
		c.Adds = format.Kind(*got.Adds)
	}
	if err := c.ID.UnmarshalText([]byte(got.Approval)); err != nil {
		return devices.Carried{}, unread("the approval's ID", err)
	}
	if c.Commitment, err = hashOrNone(got.Commitment); err != nil {
		return devices.Carried{}, err
	}
	if c.Proof, err = hashOrNone(got.Proof); err != nil {
		return devices.Carried{}, err
	}
	if c.ListedOffer, err = signedOrNone(got.ListedOffer); err != nil {
		return devices.Carried{}, err
	}
	if c.NewOffer, err = signedOrNone(got.NewOffer); err != nil {
		return devices.Carried{}, err
	}
	return c, nil
}

// GiveOffer implements remote.Relay.
func (r Remote) GiveOffer(ctx context.Context, id format.RandomID, part devices.Part, offer format.Signed) error {
	document := documentOf(offer)
	return r.givePart(ctx, id, part, platformsdk.RemoteApprovalPart{Document: &document})
}

// GiveHash implements remote.Relay.
func (r Remote) GiveHash(ctx context.Context, id format.RandomID, part devices.Part, hash format.Hash) error {
	value := hash.String()
	return r.givePart(ctx, id, part, platformsdk.RemoteApprovalPart{Value: &value})
}

func (r Remote) givePart(ctx context.Context, id format.RandomID, part devices.Part, body platformsdk.RemoteApprovalPart) error {
	return r.call(ctx, "give a part of an approval", http.StatusOK, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.PutMyRemoteApprovalPartWithResponse(ctx, approvalID(id), platformsdk.PutMyRemoteApprovalPartParamsPart(part), body)
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}

// EndApproval implements remote.Relay.
func (r Remote) EndApproval(ctx context.Context, id format.RandomID) error {
	return r.call(ctx, "end an approval", http.StatusNoContent, func(ctx context.Context, api *platformsdk.ClientWithResponses) (*http.Response, []byte, error) {
		resp, err := api.EndMyRemoteApprovalWithResponse(ctx, approvalID(id))
		if err != nil {
			return nil, nil, err
		}
		return resp.HTTPResponse, resp.Body, nil
	})
}
