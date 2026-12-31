package remote

import (
	"encoding"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"reflect"
	"strings"
)

// The shapes below are those of words.schema.json. No type here has a
// member for a sign-in, a secret, a key or an environment, and a host
// encodes these types alone. Times are in milliseconds.

// Array is a list a word always has, written as one also when it is nil.
type Array[T any] []T

// MarshalJSON writes [] for nil.
func (a Array[T]) MarshalJSON() ([]byte, error) {
	if a == nil {
		return []byte("[]"), nil
	}
	return jsonv1.Marshal([]T(a))
}

// Reason is why a request is not served.
type Reason string

// The reasons. One that is not known is read as ReasonUnavailable.
const (
	ReasonUnknown      Reason = "unknown"
	ReasonAnswerOnHost Reason = "answer_on_host"
	ReasonChanged      Reason = "changed"
	ReasonIDUsed       Reason = "id_used"
	ReasonTooLate      Reason = "too_late"
	ReasonValue        Reason = "value"
	ReasonApproval     Reason = "approval"
	ReasonLimit        Reason = "limit"
	ReasonUnavailable  Reason = "unavailable"
	ReasonWebOff       Reason = "web_off"
	ReasonReleased     Reason = "released"
	ReasonClock        Reason = "clock"
	ReasonUnknownWord  Reason = "unknown_word"
	ReasonWord         Reason = "word"
)

// The outcomes of a receipt.
const (
	OutcomeReceived  = "received"
	OutcomeTakenBack = "taken_back"
	OutcomeRefused   = "refused"
)

// SpaceKind is whose a space is.
type SpaceKind string

// The kinds. Any other is read as a space that is not known.
const (
	SpacePersonal     SpaceKind = "personal"
	SpaceOrganization SpaceKind = "organization"
)

// Space is the owner's own space or an organization's. A nil one is not
// known, which never means the owner's own.
type Space struct {
	Kind SpaceKind `json:"kind"`
	// Name is an organization's alone. The owner's own has none, since
	// an organization can be named as anything.
	Name string `json:"name,omitempty"`
}

// UnmarshalJSON refuses an organization without a name and a personal
// space with one, and drops the name of a kind that is not known.
func (s *Space) UnmarshalJSON(b []byte) error {
	type plain Space
	var read plain
	if err := json.Unmarshal(b, &read); err != nil {
		return err
	}
	switch read.Kind {
	case SpaceOrganization:
		if read.Name == "" {
			return ErrWord
		}
	case SpacePersonal:
		if read.Name != "" {
			return ErrWord
		}
	default:
		read.Name = ""
	}
	*s = Space(read)
	return nil
}

// ItemRef names one thing of a host.
type ItemRef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// Bot is a bot a device is served.
type Bot struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Look  string `json:"look,omitempty"`
	State string `json:"state"`
	Space *Space `json:"space,omitempty"`
}

// Preview is the last item's text of a chat.
type Preview struct {
	Text string `json:"text"`
	At   int64  `json:"at"`
}

// Chat is one chat of the list.
type Chat struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Bots     []string `json:"bots,omitempty"`
	Change   int64    `json:"change"`
	Unread   int64    `json:"unread"`
	Archived bool     `json:"archived,omitempty"`
	Last     *Preview `json:"last,omitempty"`
}

// Button is one button of an entry.
type Button struct {
	Const string `json:"const"`
	Title string `json:"title,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Fact is one thing the host says of what is asked, and never the bot.
type Fact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Of    string `json:"of,omitempty"`
}

// EntryAnswer is how an entry was answered.
type EntryAnswer struct {
	Action string `json:"action"`
	Pick   string `json:"pick,omitempty"`
	Words  string `json:"words,omitempty"`
	At     int64  `json:"at"`
	Device string `json:"device,omitempty"`
}

// WaitingEntry is one thing that waits for the owner.
type WaitingEntry struct {
	ID        string       `json:"id"`
	Kind      string       `json:"kind"`
	Bot       string       `json:"bot"`
	Chat      string       `json:"chat,omitempty"`
	Space     *Space       `json:"space,omitempty"`
	Sender    *Sender      `json:"sender,omitempty"`
	Title     string       `json:"title,omitempty"`
	Text      string       `json:"text"`
	TextBytes int64        `json:"textBytes,omitempty"`
	Buttons   []Button     `json:"buttons,omitempty"`
	Facts     []Fact       `json:"facts,omitempty"`
	Digest    string       `json:"digest,omitempty"`
	At        int64        `json:"at"`
	State     string       `json:"state"`
	Here      bool         `json:"here"`
	Answer    *EntryAnswer `json:"answer,omitempty"`
}

// Sender is the person who sent a task, a comment or a meeting. Name is
// as the host's own screen shows it, and no address or number of theirs.
type Sender struct {
	Name string `json:"name"`
}

// Work is what a bot does for one message.
type Work struct {
	ID        string `json:"id"`
	Bot       string `json:"bot"`
	Chat      string `json:"chat,omitempty"`
	Name      string `json:"name,omitempty"`
	Done      *int64 `json:"done,omitempty"`
	Total     *int64 `json:"total,omitempty"`
	State     string `json:"state"`
	StartedAt int64  `json:"startedAt,omitempty"`
	EndedAt   int64  `json:"endedAt,omitempty"`
	Steps     int64  `json:"steps,omitempty"`
}

// Quoted is what a message answers.
type Quoted struct {
	From string `json:"from"`
	Text string `json:"text"`
}

// StaysOnHost is the Line of an item in whose place something was said
// that is read on the host alone.
const StaysOnHost = "stays_on_host"

// Item is a message of a chat, or a line in the place of some, which
// has Place, Change and Line alone.
type Item struct {
	Place  int64  `json:"place"`
	Change int64  `json:"change"`
	Line   string `json:"line,omitempty"`

	ID        string        `json:"id,omitempty"`
	From      string        `json:"from,omitempty"`
	Device    string        `json:"device,omitempty"`
	SentID    *RandomID     `json:"sentId,omitempty"`
	At        int64         `json:"at,omitempty"`
	Text      *string       `json:"text,omitempty"`
	TextBytes int64         `json:"textBytes,omitempty"`
	RepliesTo string        `json:"repliesTo,omitempty"`
	Quoted    *Quoted       `json:"quoted,omitempty"`
	Files     int64         `json:"files,omitempty"`
	Work      *Work         `json:"work,omitempty"`
	Card      *WaitingEntry `json:"card,omitempty"`
	// SendWaits says that a send asked under the message waits to be
	// allowed. Card is never that send.
	SendWaits bool   `json:"sendWaits,omitempty"`
	State     string `json:"state,omitempty"`
}

// Step is one step of a work, as the host's own screen shows it.
type Step struct {
	ID          string `json:"id"`
	Parent      string `json:"parent,omitempty"`
	Name        string `json:"name,omitempty"`
	Tool        string `json:"tool,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Title       string `json:"title,omitempty"`
	Command     string `json:"command,omitempty"`
	State       string `json:"state"`
	Output      string `json:"output,omitempty"`
	OutputBytes int64  `json:"outputBytes,omitempty"`
	ExitCode    *int64 `json:"exitCode,omitempty"`
	StartedAt   int64  `json:"startedAt"`
	EndedAt     int64  `json:"endedAt,omitempty"`
}

// The data of each word that has any, named for it.
type (
	// ChatWriteData has a bot or a chat, and not both.
	ChatWriteData struct {
		Bot       string `json:"bot,omitempty"`
		Chat      string `json:"chat,omitempty"`
		Text      string `json:"text"`
		RepliesTo string `json:"repliesTo,omitempty"`
		WrittenAt int64  `json:"writtenAt"`
	}
	// ChatTakeBackData names the word that is taken back by its ID.
	ChatTakeBackData struct {
		Sent RandomID `json:"sent"`
	}
	// CardAnswerData is one press.
	CardAnswerData struct {
		Card   string `json:"card"`
		Digest string `json:"digest"`
		Action string `json:"action"`
		Pick   string `json:"pick,omitempty"`
		Words  string `json:"words,omitempty"`
	}
	// ErasedData names the envelope that was carried out.
	ErasedData struct {
		Number int64 `json:"number"`
	}
	// ViewGetData is of view.get and view.open.
	ViewGetData struct {
		After *int64 `json:"after,omitempty"`
	}
	// ChatGetData has After or Before, or neither for the latest page.
	ChatGetData struct {
		Chat   string `json:"chat"`
		After  *int64 `json:"after,omitempty"`
		Before *int64 `json:"before,omitempty"`
		Limit  int64  `json:"limit,omitempty"`
	}
	// ChatOpenData says that a chat is on the screen.
	ChatOpenData struct {
		Chat  string `json:"chat"`
		After *int64 `json:"after,omitempty"`
	}
	// ChatReadData is a read mark.
	ChatReadData struct {
		Chat  string `json:"chat"`
		Place int64  `json:"place"`
	}
	// MessageGetData asks for a text from a byte on.
	MessageGetData struct {
		Chat    string `json:"chat"`
		Message string `json:"message"`
		From    int64  `json:"from"`
	}
	// StepsGetData asks for the steps of a work.
	StepsGetData struct {
		Work  string `json:"work"`
		After *int64 `json:"after,omitempty"`
	}
	// WorkStopData names a work, in work.stop and work.stopped.
	WorkStopData struct {
		Work string `json:"work"`
	}
	// SendOpenData asks for a send card's value.
	SendOpenData struct {
		Card string `json:"card"`
	}
	// SendAnswerData is a person's answer to a send.
	SendAnswerData struct {
		Card     string   `json:"card"`
		Digest   string   `json:"digest"`
		Button   string   `json:"button"`
		Value    Hash     `json:"value"`
		Approval Approved `json:"approval"`
	}
	// ReceiptData is what became of a kept word.
	ReceiptData struct {
		Outcome string        `json:"outcome"`
		Reason  Reason        `json:"reason,omitempty"`
		Entry   *WaitingEntry `json:"entry,omitempty"`
		Chat    string        `json:"chat,omitempty"`
		Message string        `json:"message,omitempty"`
	}
	// NewsData is what a notice tells of.
	NewsData struct {
		About   string        `json:"about"`
		Device  *Hash         `json:"device,omitempty"`
		Bot     string        `json:"bot,omitempty"`
		Name    string        `json:"name,omitempty"`
		Chat    string        `json:"chat,omitempty"`
		Message string        `json:"message,omitempty"`
		Entry   *WaitingEntry `json:"entry,omitempty"`
		Text    string        `json:"text,omitempty"`
		At      int64         `json:"at"`
	}
	// ListConfirmedData names an entry the host acts by.
	ListConfirmedData struct {
		Entry Hash `json:"entry"`
	}
	// ViewData is one page of the lists.
	ViewData struct {
		Number       int64          `json:"number"`
		Whole        bool           `json:"whole"`
		Page         int64          `json:"page"`
		Pages        int64          `json:"pages"`
		At           int64          `json:"at"`
		Bots         []Bot          `json:"bots,omitempty"`
		Chats        []Chat         `json:"chats,omitempty"`
		Entries      []WaitingEntry `json:"entries,omitempty"`
		EntriesTotal *int64         `json:"entriesTotal,omitempty"`
		Works        []Work         `json:"works,omitempty"`
		WorksTotal   *int64         `json:"worksTotal,omitempty"`
		Have         []ItemRef      `json:"have,omitempty"`
		Gone         []ItemRef      `json:"gone,omitempty"`
	}
	// ChatPageData is some of a chat's items.
	ChatPageData struct {
		Chat   string      `json:"chat"`
		Change int64       `json:"change"`
		Items  Array[Item] `json:"items"`
		Gone   []string    `json:"gone,omitempty"`
		More   bool        `json:"more"`
		Works  []Work      `json:"works,omitempty"`
	}
	// MessagePartData is a text from a byte on.
	MessagePartData struct {
		Chat      string `json:"chat"`
		Message   string `json:"message"`
		From      int64  `json:"from"`
		Text      string `json:"text"`
		TextBytes int64  `json:"textBytes"`
	}
	// StepsData is the steps of a work that changed.
	StepsData struct {
		Work   string      `json:"work"`
		Number int64       `json:"number"`
		Steps  Array[Step] `json:"steps"`
		More   bool        `json:"more"`
	}
	// SendValueData is what would be sent, whole, and the value.
	SendValueData struct {
		Card      string `json:"card"`
		Digest    string `json:"digest"`
		Value     Hash   `json:"value"`
		Recipient string `json:"recipient"`
		// RecipientSpace is the space the recipient is in, nil where the
		// host does not know it. A host does not guess it.
		RecipientSpace *Space        `json:"recipientSpace,omitempty"`
		Text           string        `json:"text"`
		Facts          []Fact        `json:"facts,omitempty"`
		Buttons        Array[string] `json:"buttons"`
	}
	// SendResultData is the card as it now stands.
	SendResultData struct {
		Entry WaitingEntry `json:"entry"`
	}
	// RefusedData is why a live request is not served.
	RefusedData struct {
		Reason Reason `json:"reason"`
	}
	// EraseData is what a device deletes.
	EraseData struct {
		Items       Array[ItemRef] `json:"items"`
		All         bool           `json:"all,omitempty"`
		Keys        bool           `json:"keys,omitempty"`
		Undelivered []RandomID     `json:"undelivered,omitempty"`
	}
	// LetterData is a message for the inbox of a bot of another PC.
	LetterData struct {
		Bot     string `json:"bot"`
		Name    string `json:"name"`
		To      string `json:"to"`
		Text    string `json:"text"`
		Outside bool   `json:"outside"`
	}
	// NamedBot is a bot that others may write to.
	NamedBot struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Line string `json:"line"`
	}
	// NamesData is the whole of those bots.
	NamesData struct {
		Revision int64           `json:"revision"`
		Bots     Array[NamedBot] `json:"bots"`
	}
	// ResendData asks for numbers again, or tells of a new key.
	ResendData struct {
		Numbers     []int64 `json:"numbers,omitempty"`
		OldKey      int64   `json:"oldKey,omitempty"`
		KeyDocument *Signed `json:"keyDocument,omitempty"`
	}
)

// shape checks that raw has the shape of T.
func shape[T any](raw jsontext.Value) error {
	var data T
	return readData(raw, &data)
}

// readData reads raw into data and refuses it where a member the schema
// requires is missing, one is null, repeated or of another type, or two
// do not go together.
func readData(raw jsontext.Value, data any) error {
	if raw == nil || !complete(reflect.TypeOf(data), raw) || json.Unmarshal(raw, data) != nil {
		return ErrWord
	}
	if one, ok := data.(interface{ goesTogether() bool }); ok && !one.goesTogether() {
		return ErrWord
	}
	return nil
}

// complete says whether raw, a value for the type t, has every member
// that t does not leave out, and null nowhere in what t names.
func complete(t reflect.Type, raw jsontext.Value) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if raw.Kind() == 'n' {
		return false
	}
	if t == reflect.TypeFor[jsontext.Value]() || reflect.PointerTo(t).Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) {
		return true
	}
	switch t.Kind() {
	case reflect.Struct:
		var members map[string]jsontext.Value
		if json.Unmarshal(raw, &members) != nil {
			return false
		}
		for field := range t.Fields() {
			name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
			value, given := members[name]
			if !given && options == "" || given && !complete(field.Type, value) {
				return false
			}
		}
	case reflect.Slice:
		var values []jsontext.Value
		if json.Unmarshal(raw, &values) != nil {
			return false
		}
		for _, value := range values {
			if !complete(t.Elem(), value) {
				return false
			}
		}
	}
	return true
}

func (d ChatWriteData) goesTogether() bool { return (d.Bot == "") != (d.Chat == "") }

func (d CardAnswerData) goesTogether() bool {
	if d.Action != "accept" {
		return d.Pick == "" && d.Words == ""
	}
	return (d.Pick == "") != (d.Words == "")
}

func (d ChatGetData) goesTogether() bool { return d.After == nil || d.Before == nil }

func (d SendAnswerData) goesTogether() bool {
	return (d.Approval.AuthenticatorData == nil) == (d.Approval.ClientDataJSON == nil)
}

func (d ReceiptData) goesTogether() bool { return d.Outcome != OutcomeRefused || d.Reason != "" }

func (d ResendData) goesTogether() bool {
	return d.Numbers != nil || d.OldKey != 0 && d.KeyDocument != nil
}

func (d ChatPageData) goesTogether() bool {
	for _, item := range d.Items {
		message := item.ID != "" && item.From != "" && item.At != 0 && item.Text != nil
		if message == (item.Line == StaysOnHost) {
			return false
		}
	}
	return true
}
