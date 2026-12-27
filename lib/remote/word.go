package remote

import (
	"bytes"
	"encoding/json"

	"github.com/garamsh/garam/lib/errorx"
)

// Word is what an opened envelope says.
type Word struct {
	// Name is the word's name, one of the Say constants.
	Name string   `json:"word"`
	ID   RandomID `json:"id"`
	// Answers is the ID of the word this one answers.
	Answers *RandomID `json:"answers,omitempty"`
	// Received and Oldest are of kept numbers: up to which all of the
	// other device's came, and the lowest this one still keeps.
	Received int64 `json:"received"`
	Oldest   int64 `json:"oldest"`
	// Data is one of the Data types, by the name.
	Data json.RawMessage `json:"data,omitempty"`
}

// The words, a closed table.
const (
	SayChatWrite     = "chat.write"
	SayChatTakeBack  = "chat.take_back"
	SayCardAnswer    = "card.answer"
	SayErased        = "erased"
	SayViewGet       = "view.get"
	SayViewOpen      = "view.open"
	SayChatGet       = "chat.get"
	SayChatOpen      = "chat.open"
	SayChatRead      = "chat.read"
	SayMessageGet    = "message.get"
	SayStepsGet      = "steps.get"
	SayWorkStop      = "work.stop"
	SaySendOpen      = "send.open"
	SaySendAnswer    = "send.answer"
	SayOpened        = "opened"
	SayReceipt       = "receipt"
	SayNews          = "news"
	SayListConfirmed = "list.confirmed"
	SayTakenBack     = "taken_back"
	SayView          = "view"
	SayChatPage      = "chat.page"
	SayMessagePart   = "message.part"
	SaySteps         = "steps"
	SayWorkStopped   = "work.stopped"
	SaySendValue     = "send.value"
	SaySendResult    = "send.result"
	SayRefused       = "refused"
	SayErase         = "erase"
	SayLetter        = "letter"
	SayNames         = "names"
	SayResend        = "resend"
	SayAck           = "ack"
)

// way says between which devices a word goes.
type way func(from, to Device) bool

func toHost(from, to Device) bool   { return from.Role.Views() && to.Role.Hosts() }
func toViewer(from, to Device) bool { return toHost(to, from) }
func either(from, to Device) bool   { return toHost(from, to) || toViewer(from, to) || between(from, to) }
func between(from, to Device) bool {
	return from.Kind == KindPC && to.Kind == KindPC && from.Role.Hosts() && to.Role.Hosts()
}
func byBrowser(from, to Device) bool { return from.Kind == KindBrowser && toHost(from, to) }
func fromHost(from, to Device) bool  { return toViewer(from, to) || between(from, to) }

var words = map[string]struct {
	class Class
	way   way
}{
	SayChatWrite:     {ClassKept, toHost},
	SayChatTakeBack:  {ClassKept, toHost},
	SayCardAnswer:    {ClassKept, toHost},
	SayErased:        {ClassKept, toHost},
	SayViewGet:       {ClassLive, toHost},
	SayViewOpen:      {ClassLive, toHost},
	SayChatGet:       {ClassLive, toHost},
	SayChatOpen:      {ClassLive, toHost},
	SayChatRead:      {ClassLive, toHost},
	SayMessageGet:    {ClassLive, toHost},
	SayStepsGet:      {ClassLive, toHost},
	SayWorkStop:      {ClassLive, toHost},
	SaySendOpen:      {ClassLive, toHost},
	SaySendAnswer:    {ClassLive, toHost},
	SayOpened:        {ClassLatest, byBrowser},
	SayReceipt:       {ClassKept, fromHost},
	SayNews:          {ClassKept, toViewer},
	SayListConfirmed: {ClassKept, fromHost},
	SayTakenBack:     {ClassKept, fromHost},
	SayView:          {ClassLive, toViewer},
	SayChatPage:      {ClassLive, toViewer},
	SayMessagePart:   {ClassLive, toViewer},
	SaySteps:         {ClassLive, toViewer},
	SayWorkStopped:   {ClassLive, toViewer},
	SaySendValue:     {ClassLive, toViewer},
	SaySendResult:    {ClassLive, toViewer},
	SayRefused:       {ClassLive, toViewer},
	SayErase:         {ClassLatest, toViewer},
	SayLetter:        {ClassKept, between},
	SayNames:         {ClassKept, between},
	SayResend:        {ClassLive, either},
	SayAck:           {ClassLive, either},
}

// NewWord writes a word. data is one of the Data types, nil for a word
// that has none.
func NewWord(name string, answers *RandomID, data any) (Word, error) {
	w := Word{Name: name, ID: NewRandomID(), Answers: answers, Oldest: 1}
	if data == nil {
		return w, nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Word{}, errorx.Wrap(err, "write the word "+name, errorx.KindInvalidArgument)
	}
	w.Data = raw
	return w, nil
}

// Bytes is the word as it is sealed.
func (w Word) Bytes() ([]byte, error) {
	b, err := json.Marshal(w)
	if err != nil {
		return nil, errorx.Wrap(err, "write the word "+w.Name, errorx.KindInvalidArgument)
	}
	if len(b) > MaxWord {
		return nil, ErrSize
	}
	return b, nil
}

// Read reads the word's data into data, a pointer to one of the Data
// types. A member that is not known is passed over. The limits the schema
// sets beside the types are for the caller to hold.
func (w Word) Read(data any) error {
	if !bytes.HasPrefix(w.Data, []byte("{")) || json.Unmarshal(w.Data, data) != nil {
		return ErrWord
	}
	return nil
}

func readWord(b []byte) (Word, error) {
	var w Word
	// A missing member would read as a zero that means something.
	var given struct {
		ID       *RandomID `json:"id"`
		Received *int64    `json:"received"`
	}
	if json.Unmarshal(b, &w) != nil || json.Unmarshal(b, &given) != nil {
		return Word{}, ErrWord
	}
	if w.Name == "" || given.ID == nil || given.Received == nil || w.Oldest < 1 || w.Received < 0 {
		return Word{}, ErrWord
	}
	if _, known := words[w.Name]; !known {
		return w, ErrUnknownWord
	}
	return w, nil
}

// allowed says whether from may say w to to in an envelope of class.
func (w Word) allowed(class Class, from, to Device) error {
	rule := words[w.Name]
	if rule.class != class || !rule.way(from, to) {
		return ErrWord
	}
	return nil
}
