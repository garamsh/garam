package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// opened is a botaccess.Service that notes each open it decides.
type opened struct {
	botaccess.Service
	requests []botaccess.Request
	denies   bool
}

func (o *opened) Open(_ context.Context, r botaccess.Request) (botaccess.Opened, error) {
	if o.denies {
		return botaccess.Opened{}, botaccess.ErrDenied
	}
	o.requests = append(o.requests, r)
	return botaccess.Opened{}, nil
}

// known is a participant.Service that answers the participants it holds.
type known struct{ participant.Service }

func (known) Resolve(_ context.Context, id string) (participant.Participant, error) {
	switch id {
	case "reg", "ada":
		return participant.Participant{ID: id, Kind: participant.KindBot}, nil
	case participant.OwnerID:
		return participant.Participant{ID: id, Kind: participant.KindPerson}, nil
	}
	return participant.Participant{}, participant.ErrUnknown
}

// authored is a document.Service whose documents were made by the
// author it names for each.
type authored struct {
	document.Service
	authors map[string]string
}

func (authored) Watch(func(document.Event)) func() { return func() {} }

func (a authored) Get(_ context.Context, id string) (document.Document, error) {
	author, ok := a.authors[id]
	if !ok {
		return document.Document{}, document.ErrUnknown
	}
	return document.Document{Summary: document.Summary{ID: id, Author: author}}, nil
}

func opensOf(access *opened) DocumentOpens {
	return DocumentOpens{
		Opens:     Opens{Access: access, Participants: known{}},
		Documents: authored{authors: map[string]string{"d-reg": "reg", "d-own": participant.OwnerID, "d-ada": "ada"}},
	}
}

func TestDocumentService_TheOwnersOpenOfADocumentABotMadeIsWrittenToThatBotsRecord(t *testing.T) {
	access := &opened{}
	opens := opensOf(access)
	service := NewAccessedDocumentService(opens.Documents, func(string, any) {}, opens)

	_, err := service.Document(t.Context(), "d-reg")
	require.NoError(t, err)
	_, err = service.Document(t.Context(), "d-own")
	require.NoError(t, err)

	assert.Equal(t, []botaccess.Request{
		{Actor: participant.OwnerID, Bot: "reg", Target: botaccess.TargetDocument},
	}, access.requests, "a document the owner made is no bot's")
}

func TestDocumentService_ARefusedOpenReadsNothing(t *testing.T) {
	access := &opened{denies: true}
	opens := opensOf(access)
	service := NewAccessedDocumentService(opens.Documents, func(string, any) {}, opens)

	_, err := service.Document(t.Context(), "d-reg")

	assert.ErrorIs(t, err, botaccess.ErrDenied)
}

func TestRecordedTools_APersonalBotsReadOfAnotherBotsDocumentIsWrittenToItsRecord(t *testing.T) {
	access := &opened{}
	opens := opensOf(access)
	recorded := recordedTools{
		Service: tools{answer: bottool.Answer{Text: "{}"}}, material: &lateMaterial{}, opens: &opens,
	}

	recorded.Call(t.Context(), call(bottool.ReadDocument, `{"id":"d-reg"}`))
	recorded.Call(t.Context(), call(bottool.ReadDocument, `{"id":"d-ada"}`))
	recorded.Call(t.Context(), call(bottool.ChangeDocument, `{"id":"d-reg"}`))

	assert.Equal(t, []botaccess.Request{
		{Actor: "ada", Bot: "reg", Target: botaccess.TargetDocument},
	}, access.requests, "a bot's own document and a write are no open of another's")
}

func TestRecordedTools_ARegisteredBotTheTableDeniesStillGetsItsRead(t *testing.T) {
	access := &opened{denies: true}
	opens := opensOf(access)
	recorded := recordedTools{
		Service: tools{answer: bottool.Answer{Text: "{}"}}, material: &lateMaterial{}, opens: &opens,
	}

	a := recorded.Call(t.Context(), call(bottool.ReadDocument, `{"id":"d-reg"}`))

	assert.False(t, a.Failed)
}

func TestMessageService_TheOwnersReadOfABotsMailboxAndChatIsWrittenToItsRecord(t *testing.T) {
	access := &opened{}
	service := NewAccessedMessageService(inboxes{}, Opens{Access: access, Participants: known{}})

	_, err := service.Exchanged(t.Context(), "reg")
	require.NoError(t, err)
	_, err = service.Conversations(t.Context(), "reg")
	require.NoError(t, err)
	_, err = service.Exchanged(t.Context(), participant.OwnerID)
	require.NoError(t, err)

	assert.Equal(t, []botaccess.Request{
		{Actor: participant.OwnerID, Bot: "reg", Target: botaccess.TargetMailbox},
		{Actor: participant.OwnerID, Bot: "reg", Target: botaccess.TargetChat},
	}, access.requests, "the owner's own mailbox is no bot's record")
}

// inboxes is a message.Service with nothing in any mailbox.
type inboxes struct{ message.Service }

func (inboxes) Exchanged(context.Context, string) ([]message.Mail, error) { return nil, nil }

func (inboxes) Conversations(context.Context, string) ([]message.Conversation, error) {
	return nil, nil
}
