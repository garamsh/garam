package app

import (
	"encoding/json"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// UnsentStore keeps what the person has written and not sent, apart for
// each space. disk.Unsent is it.
type UnsentStore interface {
	Drafts(space, page string) ([]json.RawMessage, error)
	KeepDraft(space, id, page string, draft json.RawMessage) error
	DropDraft(space, id string) error
	Reply(space, key string) (string, error)
	KeepReply(space, key, text string) error
	DropReply(space, key string) error
	ForgetOrganizations() error
	Cards(space string) (map[string][]string, error)
	KeepCard(space, message, page string) error
	KeepWriting(space, account string, writing document.Writing) (document.Keeping, error)
	DropWriting(space, account, id string) error
	Writings(space, account, page string) ([]document.Writing, error)
	WritingPages(space, account string) ([]document.WritingPage, error)
	DiscardWriting(space, account, page string) error
	WritingAccess(space, account, page string, writes bool) (bool, error)
}

var errNamelessWriting = errorx.New(errorx.KindInvalidArgument, "writing names itself and its page")

// CoworkUnsentService is what the page's task port calls to keep a task
// being written, a reply not sent and a chat's cards on this PC.
type CoworkUnsentService struct {
	store UnsentStore
}

// NewCoworkUnsentService returns the service over store.
func NewCoworkUnsentService(store UnsentStore) *CoworkUnsentService {
	return &CoworkUnsentService{store: store}
}

// Drafts answers the tasks being written on the page, each as the page
// gave it.
func (s *CoworkUnsentService) Drafts(space, page string) ([]json.RawMessage, error) {
	return s.store.Drafts(space, page)
}

// KeepDraft keeps a task being written, whole: the page reads it back
// as it gave it.
func (s *CoworkUnsentService) KeepDraft(space string, draft json.RawMessage) error {
	var named struct {
		ID   string `json:"id"`
		Page string `json:"page"`
	}
	if err := json.Unmarshal(draft, &named); err != nil || named.ID == "" || named.Page == "" {
		return errorx.New(errorx.KindInvalidArgument, "a draft names itself and its page")
	}
	return s.store.KeepDraft(space, named.ID, named.Page, draft)
}

// DropDraft forgets a task being written.
func (s *CoworkUnsentService) DropDraft(space, id string) error { return s.store.DropDraft(space, id) }

// Reply answers the unsent reply kept under key.
func (s *CoworkUnsentService) Reply(space, key string) (string, error) {
	return s.store.Reply(space, key)
}

// KeepReply keeps an unsent reply under key.
func (s *CoworkUnsentService) KeepReply(space, key, text string) error {
	return s.store.KeepReply(space, key, text)
}

// DropReply forgets the unsent reply under key.
func (s *CoworkUnsentService) DropReply(space, key string) error {
	return s.store.DropReply(space, key)
}

// Cards answers the pages made from each message of an organization's
// chats, by the message's ID.
func (s *CoworkUnsentService) Cards(space string) (map[string][]string, error) {
	return s.store.Cards(space)
}

// KeepCard keeps that the page was made from the message.
func (s *CoworkUnsentService) KeepCard(space, message, page string) error {
	if message == "" || page == "" {
		return errorx.New(errorx.KindInvalidArgument, "a card names its message and its page")
	}
	return s.store.KeepCard(space, message, page)
}

// Forget forgets what the account being left wrote for its
// organizations. The person's own space keeps its own.
func (s *CoworkUnsentService) Forget() error {
	err := s.store.ForgetOrganizations()
	if err != nil {
		// The page goes on leaving the account whatever this answers.
		slog.Error("what an account left unsent was not forgotten", "error", err)
	}
	return err
}
