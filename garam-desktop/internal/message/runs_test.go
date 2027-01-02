package message_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// told is a message.Runs that answers refusing, and keeps what it was
// asked.
type told struct {
	refusing error
	begun    map[string]message.RunStart
	outside  []string
}

func (r *told) Begin(_ context.Context, bot, turn string, start message.RunStart) error {
	if bot != "mira" {
		return errors.New("a run of another bot")
	}
	if r.begun == nil {
		r.begun = map[string]message.RunStart{}
	}
	r.begun[turn] = start
	return r.refusing
}

func (r *told) Outside(_ context.Context, bot, turn string) error {
	r.outside = append(r.outside, bot+" "+turn)
	return r.refusing
}

// hubOfRuns is a hub whose bots' runs r is told.
func hubOfRuns(t *testing.T, r message.Runs) *hub {
	t.Helper()
	h := newHub(t)
	h.close()
	h.runs = r
	h.start(t)
	return h
}

func (h *hub) gave(id string) bool {
	_, ok := h.turns.Load(id)
	return ok
}

func TestDeliver_KeepsATurnWithItsReasonUntilGaramLetsItBegin(t *testing.T) {
	for name, c := range map[string]struct {
		refusing error
		reason   string
	}{
		"garam is not reached":              {message.ErrRunWaits, message.ReasonOrganizationUnreached},
		"the person is signed out of garam": {message.ErrRunSignedOut, message.ReasonOrganizationSignedOut},
	} {
		t.Run(name, func(t *testing.T) {
			r := &told{refusing: c.refusing}
			h := hubOfRuns(t, r)
			m := h.send(t, "one")

			h.deliver(t)
			h.deliver(t)

			assert.False(t, h.gave(m.ID))
			assert.Equal(t, [2]string{"pending", c.reason}, h.whyOf(t, m.ID))

			r.refusing = nil
			h.deliver(t)

			assert.True(t, h.gave(m.ID))
			assert.Equal(t, [2]string{"given", ""}, h.whyOf(t, m.ID))
		})
	}
}

func TestDeliver_EndsATurnThatGaramDoesNotLetBegin(t *testing.T) {
	for name, c := range map[string]struct {
		refusing error
		reason   string
	}{
		"refused": {message.ErrRunRefused, message.ReasonOrganizationRefused},
		"stopped": {message.ErrRunStopped, message.ReasonOrganizationStopped},
	} {
		t.Run(name, func(t *testing.T) {
			r := &told{refusing: c.refusing}
			h := hubOfRuns(t, r)
			m := h.send(t, "one")

			h.deliver(t)
			r.refusing = nil
			h.deliver(t)

			assert.False(t, h.gave(m.ID), "a turn that ended is not begun after")
			assert.Equal(t, [2]string{"failed", c.reason}, h.whyOf(t, m.ID))
		})
	}
}

func TestDeliver_KeepsATurnPendingWhereItsRunCannotBeKept(t *testing.T) {
	r := &told{refusing: errors.New("the disk is full")}
	h := hubOfRuns(t, r)
	m := h.send(t, "one")

	_, err := h.Deliver(t.Context())

	require.ErrorIs(t, err, r.refusing)
	assert.False(t, h.gave(m.ID))
	assert.Equal(t, [2]string{"pending", ""}, h.whyOf(t, m.ID))
}

func TestDeliver_SaysATurnIsOfThePersonOnlyWhereTheyWroteItInTheChat(t *testing.T) {
	r := &told{}
	h := hubOfRuns(t, r)
	finish := func(id string) {
		h.deliver(t)
		require.NoError(t, h.api.FinishMessage("mira", id, v1alpha1.OutcomeDone, "done"))
		h.deliver(t)
	}
	own := h.send(t, "one")
	finish(own.ID)
	inTheirName, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "the hub wrote this",
	})
	require.NoError(t, err)
	finish(inTheirName.ID)
	fired := h.fire(t)
	finish(fired.ID)
	called, err := h.sendFiring(t, message.Draft{Body: "Sum it up", Automation: "A", Outside: "body"})
	require.NoError(t, err)
	finish(called.ID)
	require.NoError(t, h.kept.AddWake(t.Context(), message.Message{
		ID: "wake", Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "w",
		SentAt: time.Now(), State: message.StateSent, Chain: "wake", Wake: true,
	}, nil, []string{"another"}))
	finish("wake")

	assert.Equal(t, map[string]message.RunStart{
		own.ID:         {ByPerson: true},
		inTheirName.ID: {},
		fired.ID:       {},
		called.ID:      {Outside: true},
		"wake":         {},
	}, r.begun)
}

func TestMarkTurn_TellsGaramOfOutsideWordsBeforeTheyAreInTheTurn(t *testing.T) {
	r := &told{}
	h := hubOfRuns(t, r)
	m := h.send(t, "one")
	h.deliver(t)
	marked := func() message.Marks {
		marks, err := h.TurnMarked(t.Context(), "mira", m.ID)
		require.NoError(t, err)
		return marks
	}

	r.refusing = message.ErrRunWaits
	require.ErrorIs(t, h.MarkTurn(t.Context(), "mira", m.ID, message.MarkOutside), message.ErrRunWaits)
	assert.Zero(t, marked(), "a turn whose garam was not told is not marked")

	r.refusing = nil
	require.NoError(t, h.MarkTurn(t.Context(), "mira", m.ID, message.MarkAway))
	require.NoError(t, h.MarkTurn(t.Context(), "mira", m.ID, message.MarkOutside))

	assert.Equal(t, message.MarkAway|message.MarkOutside, marked())
	assert.Equal(t, []string{"mira " + m.ID, "mira " + m.ID}, r.outside, "a mark of another kind is not told")
}

func TestDeliver_ATurnGaramIsStillAskedOfHoldsUpNoOther(t *testing.T) {
	r := &told{refusing: message.ErrRunAsked}
	h := hubOfRuns(t, r)
	m := h.send(t, "one")

	h.deliver(t)

	assert.False(t, h.gave(m.ID))
	assert.Equal(t, [2]string{"pending", ""}, h.whyOf(t, m.ID), "it waits for nothing the owner can do")
	r.refusing = nil
	h.deliver(t)
	assert.True(t, h.gave(m.ID))
}

func TestBegins_APersonWroteWhatTheyTypedOnACardAndNotItsPress(t *testing.T) {
	r := &told{}
	h := hubOfRuns(t, r)
	asked := h.send(t, "one")
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira", asked.ID, v1alpha1.OutcomeDone, "done"))
	h.deliver(t)
	byPerson := map[bool]bool{}
	for _, pressed := range []bool{true, false} {
		next, err := h.Following(asked, "Monday", "card", "note", pressed)
		require.NoError(t, err)
		require.NoError(t, h.kept.Add(t.Context(), next, "mira"))
		h.deliver(t)
		start, begun := r.begun[next.ID]
		require.True(t, begun)
		byPerson[pressed] = start.ByPerson
		require.NoError(t, h.api.FinishMessage("mira", next.ID, v1alpha1.OutcomeDone, "done"))
		h.deliver(t)
	}

	assert.Equal(t, map[bool]bool{true: false, false: true}, byPerson)
}

func TestInbox_SaysTheTurnALetterWasWrittenIn(t *testing.T) {
	h := hubOfRuns(t, &told{})
	m := h.send(t, "one")
	h.deliver(t)
	sent, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindMail, Sender: "mira", Recipient: participant.OwnerID, Body: "a letter", Task: m.ID,
	})
	require.NoError(t, err)

	all, err := h.Inbox(t.Context(), participant.OwnerID)

	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, [2]string{sent.ID, m.ID}, [2]string{all[0].ID, all[0].Turn})
}

func TestDeliver_TellsTheBotWhatTheTurnBeganWithout(t *testing.T) {
	said := strings.Repeat("Some tools may be missing. ", 8)
	h := hubOfRuns(t, &told{})
	m := h.send(t, "one")
	h.told = map[string]string{"mira " + m.ID: said}

	h.deliver(t)

	given, _ := h.inputs.Load(m.ID)
	assert.Equal(t, said+"\n\nFrom: owner (the owner)\n\none", given, "before the sender's own words")

	require.NoError(t, h.api.FinishMessage("mira", m.ID, v1alpha1.OutcomeDone, ""))
	longest := h.send(t, strings.Repeat("a", v1alpha1.MaxBody-len(said)))
	h.told = map[string]string{"mira " + longest.ID: said}
	h.deliver(t)
	h.deliver(t)
	given, ok := h.inputs.Load(longest.ID)
	require.True(t, ok)
	assert.NotContains(t, given, said, "no room for it")
}
