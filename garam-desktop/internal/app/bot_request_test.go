package app

import (
	"context"
	"errors"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

type fakeRequests struct {
	all     []account.BotRequest
	decided string
	err     error
}

func (f *fakeRequests) MyBotRequests(context.Context) ([]account.BotRequest, error) {
	return f.all, f.err
}

func (f *fakeRequests) AcceptBotRequest(_ context.Context, id string) (account.BotRequest, error) {
	f.decided = "accept " + id
	return account.BotRequest{ID: id, State: "accepted"}, f.err
}

func (f *fakeRequests) RefuseBotRequest(_ context.Context, id string) (account.BotRequest, error) {
	f.decided = "refuse " + id
	return account.BotRequest{ID: id, State: "refused"}, f.err
}

func TestBotRequestService_ListAnswersOnlyTheRequestsWaitingForAnAnswer(t *testing.T) {
	f := &fakeRequests{all: []account.BotRequest{
		{ID: "a", State: "asked"}, {ID: "b", State: "refused"}, {ID: "c", State: "lapsed"},
	}}
	got, err := NewBotRequestService(f).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("List = %+v, want the asked request alone", got)
	}
}

func TestBotRequestService_AcceptAndRefuseDecideTheRequestAskedFor(t *testing.T) {
	f := &fakeRequests{}
	s := NewBotRequestService(f)
	if _, err := s.Accept(t.Context(), "a"); err != nil || f.decided != "accept a" {
		t.Fatalf("Accept: decided %q, err %v", f.decided, err)
	}
	if _, err := s.Refuse(t.Context(), "b"); err != nil || f.decided != "refuse b" {
		t.Fatalf("Refuse: decided %q, err %v", f.decided, err)
	}
}

func TestBotRequestService_AnErrorOfThePlatformReachesThePage(t *testing.T) {
	f := &fakeRequests{err: errors.New("down")}
	if _, err := NewBotRequestService(f).List(t.Context()); err == nil {
		t.Fatal("List answered no error")
	}
}
