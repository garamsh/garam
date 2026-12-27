package remote

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"reflect"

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
	Data jsontext.Value `json:"data,omitempty"`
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

// answers says whether a word names one that it answers.
type answers int

const (
	never answers = iota
	may
	must
)

// words is the table. data checks the shape of a word's data, nil for a
// word that has none.
var words = map[string]struct {
	class   Class
	way     way
	data    func(jsontext.Value) error
	answers answers
}{
	SayChatWrite:     {ClassKept, toHost, shape[ChatWriteData], never},
	SayChatTakeBack:  {ClassKept, toHost, shape[ChatTakeBackData], never},
	SayCardAnswer:    {ClassKept, toHost, shape[CardAnswerData], never},
	SayErased:        {ClassKept, toHost, shape[ErasedData], never},
	SayViewGet:       {ClassLive, toHost, shape[ViewGetData], never},
	SayViewOpen:      {ClassLive, toHost, shape[ViewGetData], never},
	SayChatGet:       {ClassLive, toHost, shape[ChatGetData], never},
	SayChatOpen:      {ClassLive, toHost, shape[ChatOpenData], never},
	SayChatRead:      {ClassLive, toHost, shape[ChatReadData], never},
	SayMessageGet:    {ClassLive, toHost, shape[MessageGetData], never},
	SayStepsGet:      {ClassLive, toHost, shape[StepsGetData], never},
	SayWorkStop:      {ClassLive, toHost, shape[WorkStopData], never},
	SaySendOpen:      {ClassLive, toHost, shape[SendOpenData], never},
	SaySendAnswer:    {ClassLive, toHost, shape[SendAnswerData], never},
	SayOpened:        {ClassLatest, byBrowser, nil, never},
	SayReceipt:       {ClassKept, fromHost, shape[ReceiptData], must},
	SayNews:          {ClassKept, toViewer, shape[NewsData], never},
	SayListConfirmed: {ClassKept, fromHost, shape[ListConfirmedData], never},
	SayTakenBack:     {ClassKept, fromHost, nil, never},
	SayView:          {ClassLive, toViewer, shape[ViewData], may},
	SayChatPage:      {ClassLive, toViewer, shape[ChatPageData], may},
	SayMessagePart:   {ClassLive, toViewer, shape[MessagePartData], must},
	SaySteps:         {ClassLive, toViewer, shape[StepsData], may},
	SayWorkStopped:   {ClassLive, toViewer, shape[WorkStopData], must},
	SaySendValue:     {ClassLive, toViewer, shape[SendValueData], must},
	SaySendResult:    {ClassLive, toViewer, shape[SendResultData], must},
	SayRefused:       {ClassLive, toViewer, shape[RefusedData], must},
	SayErase:         {ClassLatest, toViewer, shape[EraseData], never},
	SayLetter:        {ClassKept, between, shape[LetterData], never},
	SayNames:         {ClassKept, between, shape[NamesData], never},
	SayResend:        {ClassLive, either, shape[ResendData], never},
	SayAck:           {ClassLive, either, nil, never},
}

// NewWord writes a word. data is one of the Data types, nil for a word
// that has none.
func NewWord(name string, answers *RandomID, data any) (Word, error) {
	w := Word{Name: name, ID: NewRandomID(), Answers: answers, Oldest: 1}
	if data == nil {
		return w, nil
	}
	raw, err := jsonv1.Marshal(data)
	if err != nil {
		return Word{}, errorx.Wrap(err, "write the word "+name, errorx.KindInvalidArgument)
	}
	w.Data = raw
	return w, nil
}

// Bytes is the word as it is sealed.
func (w Word) Bytes() ([]byte, error) {
	b, err := jsonv1.Marshal(w)
	if err != nil {
		return nil, errorx.Wrap(err, "write the word "+w.Name, errorx.KindInvalidArgument)
	}
	if len(b) > MaxWord {
		return nil, ErrSize
	}
	return b, nil
}

// Read reads the word's data into data, a pointer to the Data type of
// its name. Open checked before that it has the shape of the schema.
// The limits the schema sets on a text or a number are for the caller to
// hold.
func (w Word) Read(data any) error {
	if err := readData(w.Data, data); err != nil {
		return err
	}
	return nil
}

// readWord reads a word as Section 10.1 says: a member that is not
// known is passed over, and one that is repeated at any depth, or
// written in other capitals, does not count as the one it looks like.
// The decoder refuses what nests deeper than the section's 10,000
// levels. id is answered beside an error too, where it could be read.
func readWord(b []byte) (w Word, id *RandomID, err error) {
	var members map[string]jsontext.Value
	if json.Unmarshal(b, &members) != nil {
		return Word{}, nil, ErrWord
	}
	if json.Unmarshal(members["id"], &id) != nil {
		id = nil
	}
	if !complete(reflect.TypeFor[Word](), b) || json.Unmarshal(b, &w) != nil {
		return Word{}, id, ErrWord
	}
	if w.Oldest < 1 || w.Oldest > maxInteger || w.Received < 0 || w.Received > maxInteger {
		return Word{}, id, ErrWord
	}
	if _, known := words[w.Name]; !known {
		return w, id, ErrUnknownWord
	}
	return w, id, nil
}

// allowed says whether from may say w to to in an envelope of class, and
// whether w has the shape its name asks for.
func (w Word) allowed(class Class, from, to Device) error {
	rule := words[w.Name]
	if rule.class != class || !rule.way(from, to) {
		return ErrWord
	}
	if w.Answers == nil && rule.answers == must || w.Answers != nil && rule.answers == never {
		return ErrWord
	}
	if rule.data == nil {
		if w.Data != nil {
			return ErrWord
		}
		return nil
	}
	return rule.data(w.Data)
}
