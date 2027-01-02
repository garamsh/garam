package hubtool_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// letters is an email whose sends are answered in order, the last answer again and again.
type letters struct {
	hubtool.Email
	thread  hubtool.Emails
	answers []error
	sent    []hubtool.EmailRequest
	// read is how many emails were asked for of each page read.
	read []int
}

func (l *letters) Thread(_ context.Context, _, _ string, most int) (hubtool.Emails, error) {
	l.read = append(l.read, most)
	return l.thread, nil
}

func (l *letters) Send(_ context.Context, r hubtool.EmailRequest) (hubtool.EmailSend, error) {
	l.sent = append(l.sent, r)
	err := l.answers[min(len(l.sent), len(l.answers))-1]
	return hubtool.EmailSend{ID: r.ID, State: "sent"}, err
}

func mailed(t *testing.T, l *letters, tool, arguments string) (string, error) {
	t.Helper()
	said, err := hubtool.Call(t.Context(), hubtool.Place{Email: l}, tool, json.RawMessage(arguments))
	return said.Text, err
}

const sendHi = `{"from":"ad1","to":["a@b.example"],"subject":"Hi","text":"Hello"}`

func TestSendEmail_SaysThatNobodyKnowsOfOneWithNoAnswer(t *testing.T) {
	refused := errors.New("nothing was sent: as many as may")
	for name, test := range map[string]struct {
		answers []error
		tries   int
		took    time.Duration
	}{
		"no answer ever": {[]error{hubtool.ErrUnsure}, 4, 7 * time.Second},
		// The one before may have gone.
		"refusals of those after it": {[]error{hubtool.ErrUnsure, refused}, 4, 7 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l, began := &letters{answers: test.answers}, time.Now()

				_, err := mailed(t, l, hubtool.SendEmail, sendHi)

				require.ErrorContains(t, err, "not known")
				assert.ErrorContains(t, err, "Do not write it again")
				require.Len(t, l.sent, test.tries)
				for _, one := range l.sent {
					assert.Equal(t, l.sent[0], one)
				}
				assert.Equal(t, test.took, time.Since(began))
			})
		})
	}
	_, err := mailed(t, &letters{answers: []error{refused}}, hubtool.SendEmail, sendHi)
	assert.Equal(t, refused, err)
}

func TestSendEmail_AsksAgainWhereALaterTryReachesNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &letters{answers: []error{hubtool.ErrUnsure, errors.New("garam was not reached"), nil}}

		said, err := mailed(t, l, hubtool.SendEmail, sendHi)

		require.NoError(t, err)
		assert.Contains(t, said, "Sent.")
		assert.Len(t, l.sent, 3)
	})
}

func TestReadEmailThread_NamesSomeOfManyAddressesAndCountsTheRest(t *testing.T) {
	many := make([]hubtool.Mailbox, 25)
	for i := range many {
		many[i].Address = "a@b.example"
	}
	l := &letters{thread: hubtool.Emails{
		Thread: hubtool.EmailThread{With: many[:21]}, Emails: []hubtool.OneEmail{{ID: "e1", From: hubtool.Mailbox{Address: "b@b.example"}, To: many[:20], Cc: many}},
	}}

	said, err := mailed(t, l, hubtool.ReadEmailThread, `{"thread":"th"}`)

	require.NoError(t, err)
	assert.Equal(t, 60, strings.Count(said, "a@b.example"))
	assert.Contains(t, said, `"withMore":1`)
	assert.NotContains(t, said, "toMore")
	assert.Contains(t, said, `"ccMore":5`)
}

func TestReadEmailThread_GivesNoMoreThanAnAnswerHolds(t *testing.T) {
	l := &letters{thread: hubtool.Emails{Emails: []hubtool.OneEmail{
		{ID: "e1", Text: strings.Repeat("가", 40_000)}, {ID: "e2", Text: strings.Repeat("가", 40_000)},
		{ID: "e3", Text: strings.Repeat("가", 20_001)}, {ID: "e4", Text: "가"}, {ID: "e5"},
	}}}

	said, err := mailed(t, l, hubtool.ReadEmailThread, `{"thread":"th"}`)

	require.NoError(t, err)
	assert.Equal(t, 100_000, strings.Count(said, "가"))
	assert.Equal(t, 2, strings.Count(said, `"missing":"this answer is full`))
}

func TestAnswerEmail_SaysThatAThreadIsTooLongToFindAnEmailIn(t *testing.T) {
	l := &letters{thread: hubtool.Emails{Emails: []hubtool.OneEmail{{ID: "e1"}}, Next: "n"}}

	_, err := mailed(t, l, hubtool.AnswerEmail, `{"from":"ad1","thread":"th","email":"e9","text":"Hello"}`)

	require.ErrorContains(t, err, "the thread is too long")
	assert.Equal(t, slices.Repeat([]int{50}, 20), l.read)
}

func TestReadEmailThread_GivesALongTextInPart(t *testing.T) {
	l := &letters{thread: hubtool.Emails{Emails: []hubtool.OneEmail{
		{ID: "whole", Text: strings.Repeat("가", 40_000)}, {ID: "long", Text: strings.Repeat("가", 40_001)},
	}}}

	said, err := mailed(t, l, hubtool.ReadEmailThread, `{"thread":"th"}`)

	require.NoError(t, err)
	assert.Equal(t, 80_000, strings.Count(said, "가"))
	assert.Equal(t, 1, strings.Count(said, `"missing":"it is longer than this`))
}

func TestReadEmailThread_QuotesAnAddressThatIsWords(t *testing.T) {
	l := &letters{thread: hubtool.Emails{Emails: []hubtool.OneEmail{
		{ID: "e1", From: hubtool.Mailbox{Address: "a@b.example\u200b"}, To: []hubtool.Mailbox{{Address: strings.Repeat("a", 321)}, {Address: "김@한국.example"}}},
	}}}

	said, err := mailed(t, l, hubtool.ReadEmailThread, `{"thread":"th"}`)

	require.NoError(t, err)
	assert.Contains(t, said, `"from":{"address":"> a@b.example"}`)
	assert.Contains(t, said, `{"address":"> `+strings.Repeat("a", 320)+`"}`)
	assert.Contains(t, said, `{"address":"김@한국.example"}`)
}

func TestAnswerEmail_KeepsItsSubjectOnALineOfTheLengthGaramTakes(t *testing.T) {
	for subject, want := range map[string]string{
		"": "Re:", "re: Order": "re: Order", "Order\r\nBcc: x": "Re: Order Bcc: x",
		strings.Repeat("a", 998): "Re: " + strings.Repeat("a", 994),
	} {
		l := &letters{answers: []error{nil}, thread: hubtool.Emails{Emails: []hubtool.OneEmail{{ID: "e1", Subject: subject}}}}

		_, err := mailed(t, l, hubtool.AnswerEmail, `{"from":"ad1","thread":"th","email":"e1","text":"Hello"}`)

		require.NoError(t, err)
		assert.Equal(t, want, l.sent[0].Subject)
	}
}

func TestEmailTools_NameTheAddressesThatMaySendByTheirID(t *testing.T) {
	tools := hubtool.EmailTools(hubtool.EmailBox{On: true, Addresses: []hubtool.EmailAddress{
		{ID: "ad1", Address: "desk@mail.acme.example", Kind: "own"},
		{ID: "ad2", Address: "help@acme.example", Kind: "forwarded", Confirmed: true},
		{ID: "ad3", Address: "sales@acme.example", Kind: "forwarded"},
		{ID: "ad4", Address: "x1@mail.acme.example", Kind: "forwarding", Confirmed: true},
	}})

	require.Len(t, tools, 5)
	for _, tool := range tools[3:] {
		assert.True(t, hubtool.IsEmail(tool.Name))
		var schema struct {
			Properties struct {
				From struct {
					Enum        []string `json:"enum"`
					Description string   `json:"description"`
				} `json:"from"`
			} `json:"properties"`
			Required []string `json:"required"`
		}
		require.NoError(t, json.Unmarshal(tool.Schema, &schema), tool.Name)
		assert.Equal(t, []string{"ad1", "ad2"}, schema.Properties.From.Enum)
		assert.Contains(t, schema.Properties.From.Description, "ad1 is desk@mail.acme.example; ad2 is help@acme.example")
		assert.Contains(t, schema.Required, "from")
	}
	assert.Len(t, hubtool.EmailTools(hubtool.EmailBox{On: true}), 3, "the reads alone, where no address may send")
	assert.Empty(t, hubtool.EmailTools(hubtool.EmailBox{Addresses: []hubtool.EmailAddress{{ID: "ad1", Kind: "own"}}}))
}

func TestCall_APlaceWithNoEmailSaysSo(t *testing.T) {
	_, err := hubtool.Call(t.Context(), hubtool.Place{}, hubtool.SendEmail, json.RawMessage(sendHi))
	assert.EqualError(t, err, "the hub reaches no email for you")
}
