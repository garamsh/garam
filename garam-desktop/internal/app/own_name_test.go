package app_test

import (
	"context"
	"errors"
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
	grn, nickname string
	err           error
	asked         int
}

func (s *signedAs) Person() (string, error) { return s.grn, nil }

func (s *signedAs) Who(context.Context) (account.Person, error) {
	s.asked++
	return account.Person{ID: s.grn, Name: s.nickname}, s.err
}

func TestOwnName_TheCardTheWindowTheInboxAndTheTaskSayOneName(t *testing.T) {
	for _, one := range []struct {
		why    string
		signed signedAs
		// The name said, where the participants say "owner".
		want string
	}{
		{why: "signed in", signed: signedAs{grn: "grn:iam:user/u1", nickname: "Jimin"}, want: "Jimin"},
		{why: "not signed in", want: participant.OwnerID},
	} {
		t.Run(one.why, func(t *testing.T) {
			own := ownRecords(t)
			names := app.NewOwnName(ownerAndBots{}, &one.signed, time.Now)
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
	at := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	signed := &signedAs{grn: "grn:iam:user/u1", nickname: "Jimin"}
	names := app.NewOwnName(ownerAndBots{}, signed, func() time.Time { return at })

	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	assert.Equal(t, 1, signed.asked)

	// One that cannot be read again is still the person's.
	at = at.Add(time.Hour)
	signed.err = errors.New("unreachable")
	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	assert.Equal(t, "Jimin", names.Nickname(t.Context()))
	assert.Equal(t, 2, signed.asked)

	// Another account is never called by the last one's.
	signed.grn = "grn:iam:user/u2"
	assert.Empty(t, names.Nickname(t.Context()))
}
