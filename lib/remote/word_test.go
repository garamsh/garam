package remote_test

import (
	"encoding"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

type wordCase struct {
	Name string `json:"name"`
	// Word is the word's bytes.
	Word    string `json:"word"`
	Refused string `json:"refused,omitempty"`
}

func ptr[T any](v T) *T { return &v }

// said is every word with the data it has, each member given.
func said(t *testing.T) []struct {
	name string
	data any
} {
	c := newCast(t, 15)
	hash, id := c.browser.id(), remote.NewRandomID()
	entry := remote.WaitingEntry{
		ID: "k1", Kind: "send", Bot: "b1", Chat: "c1", Space: &remote.Space{Kind: remote.SpaceOrganization, Name: "Acme"}, Sender: &remote.Sender{Name: "Grace"}, Title: "Reply", Text: "May I send this?", TextBytes: 90,
		Buttons: []remote.Button{{Const: "allow_once", Title: "Send", Note: "once"}},
		Facts:   []remote.Fact{{Name: "to", Value: "Ada", Of: "allow_once"}}, Digest: "0f1e", At: now, State: "answered",
		Here: true, Answer: &remote.EntryAnswer{Action: "accept", Pick: "allow_once", At: now, Device: "Phone"},
	}
	work := remote.Work{ID: "m1", Bot: "b1", Chat: "c1", Name: "Reading", Done: ptr(int64(0)), Total: ptr(int64(3)), State: "running", StartedAt: now, EndedAt: now + 1, Steps: 2}
	item := remote.Item{
		Place: 0, Change: 4, ID: "m1", From: "owner", Device: "Phone", SentID: &id, At: now, Text: ptr(""), TextBytes: 70_000,
		RepliesTo: "m0", Quoted: &remote.Quoted{From: "b1", Text: "Hi"}, Files: 1, Work: &work, Card: &entry, State: "begun",
	}
	key := c.phone.device.KeyDocument
	return []struct {
		name string
		data any
	}{
		{remote.SayChatWrite, remote.ChatWriteData{Chat: "c1", Text: "안녕", RepliesTo: "m1", WrittenAt: now}},
		{remote.SayChatWrite, remote.ChatWriteData{Bot: "b1", Text: "Hello", WrittenAt: now}},
		{remote.SayChatTakeBack, remote.ChatTakeBackData{Sent: id}},
		{remote.SayCardAnswer, remote.CardAnswerData{Card: "k1", Digest: "0f1e", Action: "accept", Pick: "0"}},
		{remote.SayCardAnswer, remote.CardAnswerData{Card: "k1", Digest: "0f1e", Action: "accept", Words: "Neither"}},
		{remote.SayErased, remote.ErasedData{Number: 7}},
		{remote.SayViewGet, remote.ViewGetData{After: ptr(int64(0))}},
		{remote.SayViewOpen, remote.ViewGetData{}},
		{remote.SayChatGet, remote.ChatGetData{Chat: "c1", After: ptr(int64(0)), Limit: 50}},
		{remote.SayChatGet, remote.ChatGetData{Chat: "c1", Before: ptr(int64(9))}},
		{remote.SayChatOpen, remote.ChatOpenData{Chat: "c1", After: ptr(int64(4))}},
		{remote.SayChatRead, remote.ChatReadData{Chat: "c1", Place: 9}},
		{remote.SayMessageGet, remote.MessageGetData{Chat: "c1", Message: "m1"}},
		{remote.SayStepsGet, remote.StepsGetData{Work: "m1", After: ptr(int64(1))}},
		{remote.SayWorkStop, remote.WorkStopData{Work: "m1"}},
		{remote.SaySendOpen, remote.SendOpenData{Card: "k1"}},
		{remote.SaySendAnswer, remote.SendAnswerData{Card: "k1", Digest: "0f1e", Button: remote.ButtonAllowOnce, Value: hash, Approval: remote.Approved{Signature: key.Signature}}},
		{remote.SaySendAnswer, remote.SendAnswerData{
			Card: "k1", Digest: "0f1e", Button: remote.ButtonRejectOnce, Value: hash,
			Approval: remote.Approved{AuthenticatorData: []byte("a"), ClientDataJSON: []byte("{}"), Signature: key.Signature},
		}},
		{remote.SayOpened, nil},
		{remote.SayReceipt, remote.ReceiptData{Outcome: remote.OutcomeReceived, Chat: "c1", Message: "m1"}},
		{remote.SayReceipt, remote.ReceiptData{Outcome: remote.OutcomeRefused, Reason: remote.ReasonChanged, Entry: &entry}},
		{remote.SayNews, remote.NewsData{About: "browser", Device: &hash, Bot: "b1", Name: "Ada", Chat: "c1", Message: "m1", Entry: &entry, Text: "Sent", At: now}},
		{remote.SayListConfirmed, remote.ListConfirmedData{Entry: hash}},
		{remote.SayTakenBack, nil},
		{remote.SayView, remote.ViewData{
			Number: 3, Whole: true, Page: 1, Pages: 1, At: now, Bots: []remote.Bot{{ID: "b1", Name: "Ada", Look: "blue", State: "online", Space: &remote.Space{Kind: remote.SpacePersonal}}},
			Chats:   []remote.Chat{{ID: "c1", Title: "Plans", Bots: []string{"b1"}, Change: 4, Archived: true, Last: &remote.Preview{Text: "Hi", At: now}}},
			Entries: []remote.WaitingEntry{entry}, EntriesTotal: ptr(int64(0)), Works: []remote.Work{work}, WorksTotal: ptr(int64(1)),
			Have: []remote.ItemRef{{Kind: "chat", ID: "c1"}}, Gone: []remote.ItemRef{{Kind: "card", ID: "k0"}},
		}},
		{remote.SayChatPage, remote.ChatPageData{Chat: "c1", Change: 4, Items: []remote.Item{item, {Place: 1, Change: 2, Line: remote.StaysOnHost}}, Gone: []string{"m0"}, More: true, Works: []remote.Work{work}}},
		{remote.SayChatPage, remote.ChatPageData{Chat: "c1"}},
		{remote.SayMessagePart, remote.MessagePartData{Chat: "c1", Message: "m1", From: 60_000, Text: "end", TextBytes: 60_003}},
		{remote.SaySteps, remote.StepsData{Work: "m1", Number: 2, Steps: []remote.Step{{
			ID: "s2", Parent: "s1", Name: "Reader", Tool: "shell", Kind: "execute", Title: "List", Command: "ls", State: "done",
			Output: "a", OutputBytes: 9, ExitCode: ptr(int64(0)), StartedAt: now, EndedAt: now + 1,
		}}}},
		{remote.SaySteps, remote.StepsData{Work: "m1"}},
		{remote.SayWorkStopped, remote.WorkStopData{Work: "m1"}},
		{remote.SaySendValue, remote.SendValueData{Card: "k1", Digest: "0f1e", Value: hash, Recipient: "Ada", RecipientSpace: &remote.Space{Kind: remote.SpaceOrganization, Name: "Acme"}, Text: "Hello", Facts: entry.Facts, Buttons: []string{remote.ButtonAllowOnce, remote.ButtonRejectOnce}}},
		{remote.SaySendValue, remote.SendValueData{Card: "k1", Digest: "0f1e", Value: hash}},
		{remote.SaySendResult, remote.SendResultData{Entry: entry}},
		{remote.SayRefused, remote.RefusedData{Reason: remote.ReasonAnswerOnHost}},
		{remote.SayErase, remote.EraseData{Items: []remote.ItemRef{{Kind: "chat", ID: "c1"}}, Undelivered: []remote.RandomID{id}}},
		{remote.SayErase, remote.EraseData{All: true, Keys: true}},
		{remote.SayLetter, remote.LetterData{Bot: "b1", Name: "Ada", To: "b2", Text: "Hello", Outside: true}},
		{remote.SayNames, remote.NamesData{Revision: 2, Bots: []remote.NamedBot{{ID: "b2", Name: "Bob", Line: "Keeps the notes"}}}},
		{remote.SayNames, remote.NamesData{Revision: 3}},
		{remote.SayResend, remote.ResendData{Numbers: []int64{2, 5}}},
		{remote.SayResend, remote.ResendData{OldKey: 1, KeyDocument: &key}},
		{remote.SayAck, nil},
	}
}

// written is a word for each of said, as it is sealed.
func written(t *testing.T) []wordCase {
	t.Helper()
	answering := []string{
		remote.SayReceipt, remote.SayView, remote.SayChatPage, remote.SayMessagePart, remote.SaySteps,
		remote.SayWorkStopped, remote.SaySendValue, remote.SaySendResult, remote.SayRefused,
	}
	var made []wordCase
	for _, one := range said(t) {
		var answers *remote.RandomID
		if slices.Contains(answering, one.name) {
			answers = ptr(remote.NewRandomID())
		}
		word, err := remote.NewWord(one.name, answers, one.data)
		require.NoError(t, err)
		word.Received, word.Oldest = 3, 2
		b, err := word.Bytes()
		require.NoError(t, err)
		made = append(made, wordCase{Name: one.name, Word: string(b)})
	}
	return made
}

func TestWord_Vectors(t *testing.T) {
	types := map[string]reflect.Type{}
	for _, one := range said(t) {
		if one.data != nil {
			types[one.name] = reflect.TypeOf(one.data)
		}
	}
	made := written(t)
	drawn := remote.NewRandomID()
	id := `"id":"` + string(must(t, drawn[:])) + `"`
	taken := func(name, word string) { made = append(made, wordCase{Name: name, Word: word}) }
	refused := func(name, word, code string) { made = append(made, wordCase{name, word, code}) }
	taken("in another form, with members nobody knows", "{ \"word\":\"ack\", "+id+", \"received\":0, \"oldest\":1, \"new\":[1.5,null] }")
	taken("with data members nobody knows", `{"word":"erased",`+id+`,"received":0,"oldest":1,"data":{"number":1,"new":{}}}`)
	refused("a name nobody knows", `{"word":"terminal.open",`+id+`,"received":0,"oldest":1,"data":{}}`, "unknown_word")
	refused("without a name", `{`+id+`,"received":0,"oldest":1}`, "word")
	refused("without an ID", `{"word":"ack","received":0,"oldest":1}`, "word")
	refused("with null for an ID", `{"word":"ack","id":null,"received":0,"oldest":1}`, "word")
	refused("with a short ID", `{"word":"ack","id":"AAAA","received":0,"oldest":1}`, "word")
	refused("without received", `{"word":"ack",`+id+`,"oldest":1}`, "word")
	refused("without oldest", `{"word":"ack",`+id+`,"received":0}`, "word")
	refused("with a negative received", `{"word":"ack",`+id+`,"received":-1,"oldest":1}`, "word")
	refused("with a fraction", `{"word":"ack",`+id+`,"received":0.5,"oldest":1}`, "word")
	refused("an array", `[]`, "word")
	refused("with a received above the highest integer", `{"word":"ack",`+id+`,"received":9007199254740992,"oldest":1}`, "word")
	refused("with an oldest above the highest integer", `{"word":"ack",`+id+`,"received":0,"oldest":9007199254740992}`, "word")
	refused("with a repeated member", `{"word":"ack",`+id+`,"received":0,"oldest":1,"oldest":2}`, "word")
	refused("with a repeated member nobody knows", `{"word":"ack",`+id+`,"received":0,"oldest":1,"new":1,"new":2}`, "word")
	refused("with a repeated member inside one nobody knows", `{"word":"ack",`+id+`,"received":0,"oldest":1,"new":{"a":1,"a":1}}`, "word")
	refused("with a member in capitals in place of its own", `{"word":"ack",`+id+`,"received":0,"Oldest":1}`, "word")
	taken("with a member in capitals beside its own, that nobody knows", `{"word":"ack",`+id+`,"received":0,"oldest":1,"Oldest":0}`)
	refused("with half a character", `{"word":"ack",`+id+`,"received":0,"oldest":1,"new":"\ud83d"}`, "word")
	data := func(name, word, answers, data string) {
		refused(name, `{"word":"`+word+`",`+id+answers+`,"received":0,"oldest":1`+data+`}`, "word")
	}
	answer := `,"answers":"` + string(must(t, drawn[:])) + `"`
	data("a letter without outside", "letter", "", `,"data":{"bot":"b1","name":"Ada","to":"b2","text":"Hello"}`)
	data("a letter whose outside is null", "letter", "", `,"data":{"bot":"b1","name":"Ada","to":"b2","text":"Hello","outside":null}`)
	data("a letter whose outside is in capitals", "letter", "", `,"data":{"bot":"b1","name":"Ada","to":"b2","text":"Hello","Outside":true}`)
	data("a letter whose outside is a text", "letter", "", `,"data":{"bot":"b1","name":"Ada","to":"b2","text":"Hello","outside":"true"}`)
	data("a word without its data", "erased", "", "")
	data("a word whose data is null", "erased", "", `,"data":null`)
	data("a word whose data is a list", "erased", "", `,"data":[]`)
	data("data where the word has none", "ack", "", `,"data":{}`)
	data("a receipt that answers nothing", "receipt", "", `,"data":{"outcome":"received"}`)
	data("a question that answers", "view.get", answer, `,"data":{}`)
	data("a member of a list without what it needs", "erase", "", `,"data":{"items":[{"kind":"chat"}]}`)
	data("a list that is null", "erase", "", `,"data":{"items":null}`)
	data("an optional member that is null", "view.get", "", `,"data":{"after":null}`)
	data("a refusal without a reason", "receipt", answer, `,"data":{"outcome":"refused"}`)
	data("words to a bot and a chat", "chat.write", "", `,"data":{"bot":"b1","chat":"c1","text":"Hi","writtenAt":1}`)
	data("words to nobody", "chat.write", "", `,"data":{"text":"Hi","writtenAt":1}`)
	data("a pick and words", "card.answer", "", `,"data":{"card":"k1","digest":"d","action":"accept","pick":"0","words":"No"}`)
	data("an answer that accepts nothing", "card.answer", "", `,"data":{"card":"k1","digest":"d","action":"accept"}`)
	data("a pick that declines", "card.answer", "", `,"data":{"card":"k1","digest":"d","action":"decline","pick":"0"}`)
	data("a page in both directions", "chat.get", "", `,"data":{"chat":"c1","after":1,"before":2}`)
	data("a question for nothing", "resend", "", `,"data":{}`)
	data("an old key without the new document", "resend", "", `,"data":{"oldKey":1}`)
	data("a message without its text", "chat.page", "", `,"data":{"chat":"c1","change":1,"items":[{"place":1,"change":1,"id":"m1","from":"owner","at":1}],"more":false}`)
	value := `,"data":{"card":"k1","digest":"d","value":"` + strings.Repeat("A", 43) + `","recipient":"Ada","text":"Hi","buttons":[]`
	space := func(is string) string { return value + `,"recipientSpace":` + is + `}` }
	taken("a send to a space that is not known", `{"word":"send.value",`+id+answer+`,"received":0,"oldest":1`+value+`}}`)
	taken("a send to the owner's own space", `{"word":"send.value",`+id+answer+`,"received":0,"oldest":1`+space(`{"kind":"personal"}`)+`}`)
	taken("a send to an organization named as the owner's own space may be", `{"word":"send.value",`+id+answer+`,"received":0,"oldest":1`+space(`{"kind":"organization","name":"Personal"}`)+`}`)
	taken("a space of a kind nobody knows, whose name is not shown", `{"word":"send.value",`+id+answer+`,"received":0,"oldest":1`+space(`{"kind":"team","name":"Personal"}`)+`}`)
	data("a space without its kind", "send.value", answer, space(`{"name":"Acme"}`))
	data("an organization without its name", "send.value", answer, space(`{"kind":"organization"}`))
	data("an organization with an empty name", "send.value", answer, space(`{"kind":"organization","name":""}`))
	data("the owner's own space with a name", "send.value", answer, space(`{"kind":"personal","name":"Acme"}`))
	data("a space that is a text", "send.value", answer, space(`"Acme"`))
	data("half of a passkey's approval", "send.answer", "", `,"data":{"card":"k1","digest":"d","button":"allow_once","value":"`+strings.Repeat("A", 43)+`","approval":{"clientDataJSON":"e30","signature":"AAAA"}}`)
	nested := func(levels int) string {
		// The word is the first of them.
		return `{"word":"ack",` + id + `,"received":0,"oldest":1,"new":` + strings.Repeat("[", levels-1) + strings.Repeat("]", levels-1) + `}`
	}
	taken("as deep as a word may be, in a member nobody knows", nested(10_000))
	refused("one level too deep", nested(10_001), "word")
	refused("after a byte order mark", "\ufeff"+`{"word":"ack",`+id+`,"received":0,"oldest":1}`, "word")
	refused("cut", `{"word":"ack",`+id, "word")

	c := newCast(t, 16)
	l := listed(t, c.pc, c.laptop, c.phone, c.browser)
	for _, tc := range vectors(t, "words.json", made) {
		t.Run(tc.Name, func(t *testing.T) {
			// The one pair that may say this word in this class.
			var got remote.Word
			for _, pair := range [][2]actor{{c.browser, c.pc}, {c.pc, c.browser}, {c.pc, c.laptop}} {
				for _, class := range []remote.Class{remote.ClassKept, remote.ClassLive, remote.ClassLatest} {
					word, err := sayTo(t, l, pair[0], pair[1], class, tc.Word)
					if err == nil {
						got = word
					} else if tc.Refused != "" {
						requireRefused(t, tc.Refused, err)
					}
				}
			}
			if tc.Refused != "" {
				require.Empty(t, got.Name)
				return
			}
			require.NotEmpty(t, got.Name)
			again, err := got.Bytes()
			require.NoError(t, err)
			if strings.Contains(tc.Name, "nobody knows") {
				return
			}
			require.JSONEq(t, tc.Word, string(again))
			if got.Data == nil {
				require.ErrorIs(t, got.Read(&remote.ErasedData{}), remote.ErrWord)
				return
			}
			// The Go type keeps every member.
			data := reflect.New(types[got.Name])
			require.NoError(t, got.Read(data.Interface()))
			written, err := json.Marshal(data.Interface())
			require.NoError(t, err)
			require.JSONEq(t, string(got.Data), string(written))
		})
	}
	for text, want := range map[string]remote.Space{
		`{"kind":"personal"}`:                   {Kind: remote.SpacePersonal},
		`{"kind":"organization","name":"Acme"}`: {Kind: remote.SpaceOrganization, Name: "Acme"},
		`{"kind":"team","name":"Personal"}`:     {Kind: "team"},
	} {
		var got remote.Space
		require.NoError(t, json.Unmarshal([]byte(text), &got))
		require.Equal(t, want, got)
	}
	require.ErrorIs(t, remote.Word{Data: []byte("null")}.Read(&remote.ErasedData{}), remote.ErrWord)
	require.ErrorIs(t, remote.Word{Data: []byte(`{"number":"1"}`)}.Read(&remote.ErasedData{}), remote.ErrWord)
	_, err := remote.Word{Name: remote.SayLetter, Data: []byte(`"` + strings.Repeat("a", remote.MaxWord) + `"`)}.Bytes()
	requireRefused(t, "size", err)
}

// schema is as much of JSON Schema as words.schema.json says the shape
// of a word with.
type schema struct {
	Ref        string                     `json:"$ref"`
	Type       string                     `json:"type"`
	Required   []string                   `json:"required"`
	Properties map[string]json.RawMessage `json:"properties"`
	Items      *schema                    `json:"items"`
	OneOf      []schema                   `json:"oneOf"`
	Const      any                        `json:"const"`
	Defs       map[string]schema          `json:"$defs"`
}

// The Go types have the members of the published schema, no more and no
// fewer, each of its type, and leave out only what may be missing.
func TestData_HasTheShapeOfTheSchema(t *testing.T) {
	raw, err := os.ReadFile("../../specs/remote-devices/words.schema.json")
	require.NoError(t, err)
	var whole schema
	require.NoError(t, json.Unmarshal(raw, &whole))
	types := map[string]reflect.Type{}
	for _, one := range said(t) {
		types[one.name] = reflect.TypeOf(one.data)
	}
	require.Len(t, whole.OneOf, len(types))
	data := 0
	for name, typ := range types {
		def, has := whole.Defs["data."+name]
		require.Equal(t, typ != nil, has, name)
		if has {
			data++
			sameShape(t, whole.Defs, name, def, typ)
		}
	}
	for name := range whole.Defs {
		if strings.HasPrefix(name, "data.") {
			data--
		}
	}
	require.Zero(t, data, "a word of the schema that has no Go type")
}

func sameShape(t *testing.T, defs map[string]schema, at string, s schema, typ reflect.Type) {
	t.Helper()
	for s.Ref != "" {
		s = defs[strings.TrimPrefix(s.Ref, "#/$defs/")]
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if len(s.OneOf) > 0 && s.Properties == nil {
		// One Go type for every form: it has all their members, and
		// always writes those that each form has.
		all := schema{Type: "object", Properties: map[string]json.RawMessage{}}
		count := map[string]int{}
		for _, one := range s.OneOf {
			if one.Ref != "" {
				one = defs[strings.TrimPrefix(one.Ref, "#/$defs/")]
			}
			for name, member := range one.Properties {
				all.Properties[name] = member
			}
			for _, name := range one.Required {
				if count[name]++; count[name] == len(s.OneOf) {
					all.Required = append(all.Required, name)
				}
			}
		}
		s = all
	}
	if _, isConst := s.Const.(string); isConst {
		s.Type = "string"
	}
	_, isText := reflect.New(typ).Interface().(encoding.TextUnmarshaler)
	switch {
	case s.Type == "string":
		require.True(t, isText || typ.Kind() == reflect.String, at)
	case s.Type == "integer":
		require.Equal(t, reflect.Int64, typ.Kind(), at)
	case s.Type == "boolean":
		require.Equal(t, reflect.Bool, typ.Kind(), at)
	case s.Type == "array":
		require.Equal(t, reflect.Slice, typ.Kind(), at)
		sameShape(t, defs, at+"[]", *s.Items, typ.Elem())
	case s.Type == "object":
		require.Equal(t, reflect.Struct, typ.Kind(), at)
		var names, always []string
		for field := range typ.Fields() {
			name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
			names = append(names, name)
			if options == "" {
				always = append(always, name)
				_, writes := reflect.New(field.Type).Interface().(json.Marshaler)
				_, isText := reflect.New(field.Type).Interface().(encoding.TextMarshaler)
				require.True(t, field.Type.Kind() != reflect.Slice || writes || isText, "%s.%s is written as null when it is nil", at, name)
			}
			require.Contains(t, s.Properties, name, at)
			var member schema
			require.NoError(t, json.Unmarshal(s.Properties[name], &member))
			sameShape(t, defs, at+"."+name, member, field.Type)
		}
		require.Len(t, s.Properties, len(names), "%s has %v", at, names)
		require.ElementsMatch(t, s.Required, always, at)
	default:
		t.Fatalf("%s has the type %q, which this test does not know", at, s.Type)
	}
}
