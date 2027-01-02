package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
)

// threadServer answers the email thread t1 of acme's bot painter in two
// pages, what was asked to be sent in it, and its presses, which it
// keeps.
type threadServer struct {
	pages   map[string]map[string]any
	sends   map[string]any
	status  int
	refusal map[string]any
	pressed map[string]any
	// unread is the status the list of sends answers with, and lost says
	// that a press gets no answer.
	unread int
	lost   bool
	// responsible is who answers for the bot's email, and unnamed the
	// status that is answered in the place of it.
	responsible string
	unnamed     int
}

func (s *threadServer) client(t *testing.T) *account.Client {
	t.Helper()
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if s.status != 0 {
			return answer(w, s.status, s.refusal)
		}
		switch r.Method + " " + path {
		case "GET " + botEmailPath + "/threads/t1":
			return answer(w, http.StatusOK, s.pages[r.URL.Query().Get("pageToken")])
		case "GET " + botEmailPath + "/sends":
			if r.URL.Query().Get("thread") != "t1" {
				return answer(w, http.StatusBadRequest, nil)
			}
			if s.unread != 0 {
				return answer(w, s.unread, map[string]any{"detail": "sending is off"})
			}
			return answer(w, http.StatusOK, s.sends)
		case "GET " + botEmailPath:
			if s.unnamed != 0 {
				return answer(w, s.unnamed, map[string]any{"detail": "later"})
			}
			if s.responsible == "" {
				return answer(w, http.StatusOK, map[string]any{"on": true})
			}
			return answer(w, http.StatusOK, map[string]any{"on": true, "responsible": map[string]any{"grn": s.responsible, "name": "Seoyeon"}})
		case "POST " + botEmailPath + "/sends/s1/answer":
			if json.NewDecoder(r.Body).Decode(&s.pressed) != nil {
				return answer(w, http.StatusBadRequest, nil)
			}
			if s.lost {
				panic(http.ErrAbortHandler)
			}
			return answer(w, http.StatusOK, map[string]any{"id": "s1", "state": "sending"})
		case "GET " + botEmailPath + "/messages/e1/attachments/f1":
			_, err := w.Write([]byte("what came"))
			return err == nil
		case "GET " + botEmailPath + "/sends/s1/attachments/f1":
			_, err := w.Write([]byte("what goes"))
			return err == nil
		}
		return false
	}
	return signedIn(t, f)
}

func TestEmailThread_IsWholeAndInTheOrderOfTime(t *testing.T) {
	first, last := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC), time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	s := &threadServer{
		pages: map[string]map[string]any{
			"": {
				"thread": map[string]any{"id": "t1", "lastAt": last, "subject": "An order"}, "nextPageToken": "next",
				"emails": []any{map[string]any{
					"id": "e2", "at": last, "direction": "out", "send": "s0", "from": map[string]any{"name": "Painter", "address": "painter@agents.seum.kr"},
					"to": []any{map[string]any{"address": "kim@한국.kr", "ascii": "kim@xn--3e0b707e.kr"}}, "text": "Ours.",
				}},
			},
			"next": {
				"thread": map[string]any{"id": "t1", "lastAt": last, "subject": "An order"},
				"emails": []any{map[string]any{
					"id": "e1", "at": first, "direction": "in", "from": map[string]any{"name": "Kim", "address": "kim@한국.kr", "ascii": "kim@xn--3e0b707e.kr"},
					"cc":      []any{map[string]any{"address": "lee@seum.kr"}},
					"replyTo": map[string]any{"address": "other@seum.kr"}, "subject": "An order", "text": "Theirs.", "senderKnown": true, "truncated": true,
					"attachments": []any{map[string]any{"id": "f1", "name": "a.pdf", "size": 12, "kept": true}, map[string]any{"id": "f2"}},
				}},
			},
		},
		sends: map[string]any{"sends": []any{map[string]any{
			"id": "s1", "state": "waiting", "revision": 3, "createdAt": last, "fromName": "Painter of Acme",
			"from": map[string]any{"id": "a1", "address": "painter@agents.seum.kr"},
			"to":   []any{map[string]any{"address": "kim@한국.kr", "ascii": "kim@xn--3e0b707e.kr", "returned": true}}, "replyTo": "other@seum.kr",
			"subject": "Re: An order", "text": "An answer.", "why": []any{"reply_to_differs", "a later reason"},
			"askedBy": []any{map[string]any{"grn": "grn:root/iam/user/u1", "name": "Seoyeon"}, map[string]any{"grn": "grn:root/iam/user/u2"}},
		}}},
	}
	got, err := s.client(t).EmailThread(t.Context(), "acme", "painter", "t1")
	require.NoError(t, err)
	kim := account.Mailbox{Address: "kim@한국.kr", ASCII: "kim@xn--3e0b707e.kr"}
	assert.Equal(t, account.EmailThread{
		Known: true, Subject: "An order",
		Emails: []account.Email{{
			ID: "e1", At: first, From: account.Mailbox{Name: "Kim", Address: kim.Address, ASCII: kim.ASCII},
			To: []account.Mailbox{}, Cc: []account.Mailbox{{Address: "lee@seum.kr"}}, ReplyTo: &account.Mailbox{Address: "other@seum.kr"},
			Subject: "An order", Text: "Theirs.", SenderKnown: true, Truncated: true,
			Attachments: []account.EmailAttachment{{ID: "f1", Name: "a.pdf", Size: 12, Kept: true}, {ID: "f2"}},
		}, {
			ID: "e2", At: last, Out: true, From: account.Mailbox{Name: "Painter", Address: "painter@agents.seum.kr"},
			To: []account.Mailbox{kim}, Cc: []account.Mailbox{}, Text: "Ours.", Send: "s0", Attachments: []account.EmailAttachment{},
		}},
		Sends: []account.EmailSend{{
			ID: "s1", At: last, State: "waiting", Revision: 3, From: account.Mailbox{Name: "Painter of Acme", Address: "painter@agents.seum.kr"},
			To: []account.EmailSentTo{{Address: kim.Address, ASCII: kim.ASCII, Returned: true}}, ReplyTo: "other@seum.kr", Subject: "Re: An order", Text: "An answer.",
			Attachments: []account.EmailAttachment{}, Why: []string{"reply_to_differs", "a later reason"}, AskedBy: []string{"Seoyeon", ""},
		}},
	}, got)
}

func TestEmailThread_OfAServerThatHasNoEmailIsNothing(t *testing.T) {
	for name, s := range map[string]*threadServer{
		"does not know the request": {status: http.StatusNotFound},
		"runs none":                 {status: http.StatusNotImplemented, refusal: map[string]any{"detail": "no", "reason": "email_unconfigured"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := s.client(t).EmailThread(t.Context(), "acme", "painter", "t1")
			require.NoError(t, err)
			assert.Equal(t, account.EmailThread{Emails: []account.Email{}, Sends: []account.EmailSend{}}, got)
		})
	}
}

// One that was deleted and one that is another's are answered alike.
func TestEmailThread_ThatIsNotThereIsGone(t *testing.T) {
	s := &threadServer{status: http.StatusNotFound, refusal: map[string]any{"detail": "no", "reason": "not_found"}}
	got, err := s.client(t).EmailThread(t.Context(), "acme", "painter", "t1")
	require.NoError(t, err)
	assert.Equal(t, account.EmailThread{Known: true, Gone: true, Emails: []account.Email{}, Sends: []account.EmailSend{}}, got)
}

func TestAnswerEmailSend_SaysWhatWasPressed(t *testing.T) {
	s := &threadServer{}
	c := s.client(t)
	require.NoError(t, c.AnswerEmailSend(t.Context(), "acme", "painter", "s1", account.EmailAnswer{Answer: "send", Revision: 3, ToReplyTo: true}))
	assert.Equal(t, map[string]any{"answer": "send", "revision": float64(3), "toReplyTo": true}, s.pressed)

	s.status, s.refusal = http.StatusConflict, map[string]any{"detail": "no", "reason": "email.send_changed"}
	err := c.AnswerEmailSend(t.Context(), "acme", "painter", "s1", account.EmailAnswer{Answer: "send", Revision: 3})
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "email.send_changed", code)
}

// A press that got no answer may have been taken, and a refusal was not.
func TestAnswerEmailSend_SaysWhereItCannotTell(t *testing.T) {
	for name, tt := range map[string]struct {
		server threadServer
		code   string
	}{
		"no answer":        {threadServer{lost: true}, "email.answer_unknown"},
		"a proxy's answer": {threadServer{status: http.StatusBadGateway}, "email.answer_unknown"},
		"a failure":        {threadServer{status: http.StatusInternalServerError, refusal: map[string]any{"detail": "no"}}, "email.answer_unknown"},
		"turned off":       {threadServer{status: http.StatusServiceUnavailable, refusal: map[string]any{"detail": "no", "reason": "email_unconfigured"}}, ""},
		"stopped":          {threadServer{status: http.StatusServiceUnavailable, refusal: map[string]any{"detail": "no", "reason": "email.sending_stopped"}}, "email.sending_stopped"},
		"not theirs":       {threadServer{status: http.StatusForbidden, refusal: map[string]any{"detail": "no"}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			err := tt.server.client(t).AnswerEmailSend(t.Context(), "acme", "painter", "s1", account.EmailAnswer{Answer: "send", Revision: 3})
			require.Error(t, err)
			code, _, _ := errorx.CodeOf(err)
			assert.Equal(t, tt.code, code)
		})
	}
}

// The emails are read where who answers for them is not.
func TestEmailThread_IsReadWithoutWhoAnswersForIt(t *testing.T) {
	s := &threadServer{unnamed: http.StatusServiceUnavailable, sends: map[string]any{"sends": []any{}}, pages: map[string]map[string]any{
		"": {"thread": map[string]any{"id": "t1", "lastAt": time.Now()}, "emails": []any{map[string]any{"id": "e1", "at": time.Now(), "text": "Hello."}}},
	}}
	got, err := s.client(t).EmailThread(t.Context(), "acme", "painter", "t1")
	require.NoError(t, err)
	require.Len(t, got.Emails, 1)
	assert.Equal(t, "Hello.", got.Emails[0].Text)
	assert.Nil(t, got.Responsible)
	assert.True(t, got.ResponsibleUnread)
}

func TestEmailThread_NamesWhoAnswersForIt(t *testing.T) {
	page := map[string]map[string]any{"": {"thread": map[string]any{"id": "t1", "lastAt": time.Now()}, "emails": []any{}}}
	me := "grn:user:u-1"
	for name, tt := range map[string]struct {
		responsible string
		want        *account.EmailParty
	}{
		"them":    {me, &account.EmailParty{GRN: me, Name: "Seoyeon", You: true}},
		"another": {"grn:root/iam/user/u2", &account.EmailParty{GRN: "grn:root/iam/user/u2", Name: "Seoyeon"}},
		"nobody":  {"", nil},
	} {
		t.Run(name, func(t *testing.T) {
			s := &threadServer{pages: page, responsible: tt.responsible, sends: map[string]any{"sends": []any{}}}
			got, err := s.client(t).EmailThread(t.Context(), "acme", "painter", "t1")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Responsible)
			assert.False(t, got.ResponsibleUnread)
		})
	}
}

func TestEmailThread_ShowsWhatCameWhereTheSendsCannotBeRead(t *testing.T) {
	s := &threadServer{
		pages: map[string]map[string]any{"": {
			"thread": map[string]any{"id": "t1", "lastAt": time.Now(), "subject": "An order"},
			"emails": []any{map[string]any{"id": "e1", "at": time.Now(), "text": "Theirs."}},
		}},
		unread: http.StatusServiceUnavailable,
	}
	got, err := s.client(t).EmailThread(t.Context(), "acme", "painter", "t1")
	require.NoError(t, err)
	assert.True(t, got.SendsUnread)
	assert.Empty(t, got.Sends)
	assert.Len(t, got.Emails, 1)
}

func TestEmailAttachment_IsOfTheEmailOrOfTheSend(t *testing.T) {
	s := &threadServer{}
	c := s.client(t)
	for want, file := range map[string]account.EmailFile{
		"what came": {Email: "e1", Attachment: "f1"},
		"what goes": {Send: "s1", Attachment: "f1"},
	} {
		r, err := c.EmailAttachment(t.Context(), "acme", "painter", file)
		require.NoError(t, err)
		got, err := io.ReadAll(r)
		require.NoError(t, err)
		require.NoError(t, r.Close())
		assert.Equal(t, want, string(got))
	}
	s.status, s.refusal = http.StatusNotFound, map[string]any{"detail": "no", "reason": "email.not_found"}
	_, err := c.EmailAttachment(t.Context(), "acme", "painter", account.EmailFile{Send: "s1", Attachment: "f1"})
	assert.Equal(t, errorx.KindNotFound, errorx.KindOf(err))
}
