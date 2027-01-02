package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/task"
)

// signedAs is a session of the account grn under nickname, where grn is
// not empty.
type signedAs struct {
	mu            sync.Mutex
	grn, nickname string
	err           error
	asked         int
	// Where set, garam answers once it is closed.
	answers chan struct{}
	// Why the last read was given up, if it was.
	ended error
}

func (s *signedAs) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

func (s *signedAs) reads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

func (s *signedAs) Person() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.grn, nil
}

func (s *signedAs) Who(ctx context.Context) (account.Person, error) {
	s.mu.Lock()
	s.asked++
	answers, person, err := s.answers, account.Person{ID: s.grn, Name: s.nickname}, s.err
	s.mu.Unlock()
	if answers != nil {
		select {
		case <-answers:
		case <-ctx.Done():
			s.set(func() { s.ended = ctx.Err() })
			return account.Person{}, ctx.Err()
		}
	}
	return person, err
}

func TestOwnName_TheCardTheWindowTheInboxTheTaskAndTheRoomSayOneName(t *testing.T) {
	for _, one := range []struct {
		why    string
		signed *signedAs
		// The name said, where the participants say "owner".
		want string
	}{
		{why: "signed in", signed: &signedAs{grn: "grn:iam:user/u1", nickname: "Jimin"}, want: "Jimin"},
		{why: "not signed in", signed: &signedAs{}, want: participant.OwnerID},
	} {
		t.Run(one.why, func(t *testing.T) {
			own := ownRecords(t)
			names := app.NewOwnName(ownerAndBots{}, one.signed, time.Now)
			own.People = names
			s := app.NewWorkTaskService(own, orgWork{}, movedTo{is: true}, app.WithOwnName(names))
			made, err := s.Create(t.Context(), "", worktask.Draft{ID: "made", Title: "send", Origin: "chat/m1"})
			require.NoError(t, err)
			gift, err := own.Store.Give(t.Context(), giftOfBot(participant.OwnerID, &task.Question{
				Text: "which?", Buttons: []task.Button{{Label: "a", Kind: task.ButtonDefault}},
			}))
			require.NoError(t, err)
			_, err = s.Answer(t.Context(), "", gift.ID, gift.Questions[0].ID, worktask.AnswerDraft{Words: "a"})
			require.NoError(t, err)

			card, err := s.FromChat(t.Context())
			require.NoError(t, err)
			require.Len(t, card, 1)
			assert.Equal(t, one.want, card[0].Assignee.Name)
			shown, err := s.Task(t.Context(), "", made.ID)
			require.NoError(t, err)
			assert.Equal(t, one.want, shown.Task.Assignee.Name)
			// The window lists the participants, and takes this name for
			// the owner's among them where it is not empty.
			window := s.OwnName(t.Context())
			if window == "" {
				window = participant.OwnerID
			}
			assert.Equal(t, one.want, window)
			rows, _, err := inbox.Tasks{Store: own.Store, People: names}.Rows(t.Context(), time.Time{})
			require.NoError(t, err)
			require.NotEmpty(t, rows)
			assert.Equal(t, one.want, calledOwner(rows))
			all, err := names.List(t.Context())
			require.NoError(t, err)
			require.Len(t, all, 2)
			assert.Equal(t, []string{one.want, "rev"}, []string{all[0].Name, all[1].Name})
		})
	}
}

// calledOwner is the name the rows call the owner by, who answered in
// them.
func calledOwner(rows []inbox.Row) string {
	for _, r := range rows {
		if r.Outcome != nil && r.Outcome.By != nil && r.Outcome.By.ID == participant.OwnerID {
			return r.Outcome.By.Name
		}
	}
	return ""
}

func TestOwnName_IsNotAskedOfGaramForEveryName(t *testing.T) {
	var clock sync.Mutex
	at := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	later := func() {
		clock.Lock()
		defer clock.Unlock()
		at = at.Add(time.Hour)
	}
	signed := &signedAs{grn: "grn:iam:user/u1", nickname: "Jimin"}
	names := app.NewOwnName(ownerAndBots{}, signed, func() time.Time {
		clock.Lock()
		defer clock.Unlock()
		return at
	})

	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	assert.Equal(t, 1, signed.reads())

	// One that cannot be read again is still the person's.
	later()
	signed.set(func() { signed.err = errors.New("unreachable") })
	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	require.Eventually(t, func() bool { return signed.reads() == 2 }, time.Second, time.Millisecond)
	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	assert.Equal(t, 2, signed.reads())

	// A changed one is read behind and said by a later read.
	later()
	signed.set(func() { signed.err, signed.nickname = nil, "Roa" })
	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	assert.Eventually(t, func() bool { return names.Nickname(t.Context()) == "Roa" }, time.Second, time.Millisecond)

	// Another account is never called by the last one's.
	signed.set(func() { signed.grn, signed.err = "grn:iam:user/u2", errors.New("unreachable") })
	assert.Empty(t, names.Nickname(t.Context()))
}

func TestOwnName_DoesNotHoldAListWhileGaramIsSilent(t *testing.T) {
	signed := &signedAs{grn: "grn:iam:user/u1", nickname: "Jimin", answers: make(chan struct{})}
	names := app.NewOwnName(ownerAndBots{}, signed, time.Now)
	left, leave := context.WithCancel(t.Context())
	leave()
	assert.Empty(t, names.Nickname(left))

	begun := time.Now()
	for range 20 {
		found, err := names.Resolve(t.Context(), participant.OwnerID)
		require.NoError(t, err)
		assert.Equal(t, participant.OwnerID, found.Name)
	}
	assert.Less(t, time.Since(begun), 2*time.Second)
	assert.Equal(t, 1, signed.reads())

	// The caller who left did not end the read.
	close(signed.answers)
	assert.Eventually(t, func() bool { return names.Nickname(t.Context()) == "Jimin" }, time.Second, time.Millisecond)
	signed.set(func() { assert.NoError(t, signed.ended) })
}

func TestOwnName_DropsTheNameReadWhileAnotherSignedIn(t *testing.T) {
	signed := &signedAs{grn: "grn:iam:user/u1", nickname: "Jimin", answers: make(chan struct{})}
	names := app.NewOwnName(ownerAndBots{}, signed, time.Now)
	left, leave := context.WithCancel(t.Context())
	leave()
	names.Nickname(left)
	require.Eventually(t, func() bool { return signed.reads() == 1 }, time.Second, time.Millisecond)

	answers := signed.answers
	signed.set(func() { signed.grn, signed.nickname, signed.answers = "grn:iam:user/u2", "Roa", nil })
	assert.Equal(t, "Roa", names.Nickname(t.Context()))
	close(answers)
	assert.Never(t, func() bool { return names.Nickname(t.Context()) != "Roa" }, 50*time.Millisecond, time.Millisecond)
}
