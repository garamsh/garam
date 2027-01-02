package message_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// stands is how mira's turn in hand stands.
func (h *hub) stands(t *testing.T, turn string) message.TurnStands {
	t.Helper()
	got, err := h.TurnStands(t.Context(), "mira", turn)
	require.NoError(t, err)
	return got
}

func TestTurnStands_SaysWhoBeganTheTurn(t *testing.T) {
	send := func(d message.Draft) func(*testing.T, *hub) string {
		return func(t *testing.T, h *hub) string {
			d.Kind, d.Sender, d.Recipient, d.Body = message.KindChat, participant.OwnerID, "mira", "do it"
			m, err := h.Send(t.Context(), d)
			require.NoError(t, err)
			return m.ID
		}
	}
	given := func(work message.GivenWork) func(*testing.T, *hub) string {
		return func(t *testing.T, h *hub) string {
			h.startGiven(t, "g1", work)
			return "g1"
		}
	}
	others := aTask
	others.From = []string{"grn:garam:iam:acme:user/jun"}
	unnamed := aTask
	unnamed.Conversation = ""
	cases := []struct {
		name       string
		begin      func(t *testing.T, h *hub) string
		want       message.Beginner
		onlyOwner  bool
		restricted bool
		marks      message.Marks
	}{
		{name: "the owner's own words", begin: send(message.Draft{Own: true}), want: message.Beginner{Kind: message.BeginnerOwner}},
		{name: "what the hub sends in the owner's name", begin: send(message.Draft{})},
		{name: "an automation", begin: send(message.Draft{Automation: "a1"}),
			want: message.Beginner{Kind: message.BeginnerAutomation, ID: "a1"}},
		{name: "a request from outside", begin: send(message.Draft{Automation: "a1", Outside: "hello"}),
			restricted: true, marks: message.MarkOutside},
		{name: "given work others asked for", begin: given(others), want: message.Beginner{Kind: message.BeginnerGiven, ID: "c1"}},
		{name: "given work the owner alone asked for", begin: given(aTask),
			want: message.Beginner{Kind: message.BeginnerGiven, ID: "c1"}, onlyOwner: true},
		{name: "given work with no conversation", begin: given(unnamed),
			want: message.Beginner{Kind: message.BeginnerGiven, ID: "g1"}, onlyOwner: true},
		{name: "an answered call of the owner's chat", begin: given(message.GivenWork{Calls: []string{"c-1"}, Owners: true}),
			want: message.Beginner{Kind: message.BeginnerOwner}, onlyOwner: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHub(t)
			turn := tc.begin(t, h)
			h.deliver(t)

			got := h.stands(t, turn)

			assert.Equal(t, message.TurnStands{
				Chat: "mira", Beginner: tc.want, OnlyOwner: tc.onlyOwner, Restricted: tc.restricted, Marks: tc.marks,
				IsolationKnown: true,
			}, got)
		})
	}
}

func TestTurnStands_IsOfTheTurnInHandAlone(t *testing.T) {
	h := newHub(t)
	m := h.send(t, "hello")
	h.deliver(t)

	_, err := h.TurnStands(t.Context(), "mira", "another")

	require.ErrorIs(t, err, message.ErrNoTask)
	require.NoError(t, h.MarkTurn(t.Context(), "mira", m.ID, message.MarkOutside))
	assert.Equal(t, message.MarkOutside, h.stands(t, m.ID).Marks, "what it took since counts")
}

// TestTurnStands_AWakeIsOfWhoBeganWhatItIsFor holds that a wake is begun
// by the one who began all it names, and by nobody where they differ.
func TestTurnStands_AWakeIsOfWhoBeganWhatItIsFor(t *testing.T) {
	t.Run("a letter of another bot's", func(t *testing.T) {
		h, start := working(t)
		h.mail(t, start, "one")
		h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
		noor := h.wakes(t, "noor")
		require.Len(t, noor, 1)
		h.deliver(t)

		got, err := h.TurnStands(t.Context(), "noor", noor[0].ID)

		require.NoError(t, err)
		assert.Equal(t, message.Beginner{Kind: message.BeginnerBot, ID: "mira"}, got.Beginner)
	})
	t.Run("waits", func(t *testing.T) {
		h, start := working(t)
		_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
		require.NoError(t, err)
		h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
		_, err = h.Send(t.Context(), message.Draft{
			Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "do it", Automation: "a1",
		})
		require.NoError(t, err)
		h.deliver(t)
		fired, ok, err := h.InHandOf(t.Context(), "mira")
		require.NoError(t, err)
		require.True(t, ok)
		_, err = h.AddWait(t.Context(), "mira", fired.ID, after(3*time.Hour))
		require.NoError(t, err)
		_, err = h.AddWait(t.Context(), "mira", fired.ID, after(5*time.Hour))
		require.NoError(t, err)
		h.end(t, "mira", fired.ID, v1alpha1.OutcomeDone)
		woken := func(later time.Duration) message.Beginner {
			h.later = later
			h.deliver(t)
			h.deliver(t)
			turn, ok, err := h.InHandOf(t.Context(), "mira")
			require.NoError(t, err)
			require.True(t, ok)
			defer h.end(t, "mira", turn.ID, v1alpha1.OutcomeDone)
			return h.stands(t, turn.ID).Beginner
		}

		assert.Equal(t, message.Beginner{Kind: message.BeginnerOwner}, woken(2*time.Hour))
		assert.Equal(t, message.Beginner{Kind: message.BeginnerAutomation, ID: "a1"}, woken(4*time.Hour))
	})
	t.Run("of more than one", func(t *testing.T) {
		h, start := working(t)
		_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
		require.NoError(t, err)
		noor, err := h.ask(t, "noor", "start")
		require.NoError(t, err)
		h.deliver(t)
		_, err = h.Send(t.Context(), message.Draft{
			Kind: message.KindMail, Sender: "noor", Recipient: "mira", Body: "one", Task: noor.ID,
		})
		require.NoError(t, err)
		h.later = 2 * time.Hour
		h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
		h.deliver(t)
		h.deliver(t)

		wakes := h.wakes(t, "mira")
		require.Len(t, wakes, 1)
		assert.Equal(t, 1, wakes[0].Woke.Messages)
		assert.Equal(t, 1, wakes[0].Woke.Waits)
		assert.Zero(t, h.stands(t, wakes[0].ID).Beginner)
	})
}
