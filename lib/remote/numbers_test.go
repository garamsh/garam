package remote_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

// numberStep is one thing that happens to the kept numbers of one
// sender at the time Now: a word that was opened, a number that Ended
// by its head, or the Oldest number a word of another class named.
type numberStep struct {
	Now    int64            `json:"now"`
	Number int64            `json:"number,omitempty"`
	ID     *remote.RandomID `json:"id,omitempty"`
	Until  int64            `json:"until,omitempty"`
	Ended  bool             `json:"ended,omitempty"`
	Oldest int64            `json:"oldest,omitempty"`
	// Again says that the same receipt is given and nothing is done.
	Again    bool    `json:"again,omitempty"`
	Refused  string  `json:"refused,omitempty"`
	Received int64   `json:"received"`
	Missing  []int64 `json:"missing"`
	// Kept are the numbers whose ID and receipt are kept after the step.
	Kept []int64 `json:"kept"`
}

type numberSteps struct {
	Name  string       `json:"name"`
	Steps []numberStep `json:"steps"`
}

func TestNumbers_Vectors(t *testing.T) {
	newCast(t, 13)
	a, b, c := remote.NewRandomID(), remote.NewRandomID(), remote.NewRandomID()
	until := now + 7*day
	over := until + 5*minute + 1
	type step = numberStep
	is := func(numbers ...int64) []int64 { return append([]int64{}, numbers...) }
	word := func(number int64, id *remote.RandomID, received int64, missing, kept []int64) step {
		return step{Now: now, Number: number, ID: id, Until: until, Oldest: 1, Received: received, Missing: missing, Kept: kept}
	}
	but := func(s step, change func(*step)) step { change(&s); return s }
	refused := func(reason string) func(*step) { return func(s *step) { s.Refused = reason } }
	again := func(s *step) { s.Again = true }
	made := []numberSteps{
		{"in order", []step{word(1, &a, 1, is(), is(1)), word(2, &b, 2, is(), is(1, 2))}},
		{"the same word sealed again, to a new key too", []step{word(1, &a, 1, is(), is(1)), but(word(1, &a, 1, is(), is(1)), again)}},
		{"another word under a used number", []step{word(1, &a, 1, is(), is(1)), but(word(1, &b, 1, is(), is(1)), refused("number_used"))}},
		{"a used ID under another number", []step{
			word(1, &a, 1, is(), is(1)), but(word(2, &a, 2, is(), is(1, 2)), refused("id_used")), but(word(2, &a, 2, is(), is(1, 2)), again),
		}},
		{"words whose ID could not be read", []step{
			word(1, nil, 1, is(), is(1)), word(2, nil, 2, is(), is(1, 2)), but(word(2, nil, 2, is(), is(1, 2)), again),
			but(word(2, &a, 2, is(), is(1, 2)), refused("number_used")),
		}},
		{"a missing number that comes", []step{word(1, &a, 1, is(), is(1)), word(3, &c, 1, is(2), is(1, 3)), word(2, &b, 3, is(), is(1, 2, 3))}},
		{"missing numbers that ended", []step{
			word(1, &a, 1, is(), is(1)), word(4, &c, 1, is(2, 3), is(1, 4)),
			{Now: now, Number: 3, Ended: true, Received: 1, Missing: is(2), Kept: is(1, 4)},
			but(word(3, &b, 1, is(2), is(1, 4)), refused("ended")),
			{Now: now, Number: 2, Ended: true, Received: 4, Missing: is(), Kept: is(1, 4)},
			but(word(2, &b, 4, is(), is(1, 4)), refused("ended")),
		}},
		{"a head that ended of a used number", []step{
			word(2, &a, 0, is(1), is(2)), {Now: now, Number: 2, Ended: true, Received: 0, Missing: is(1), Kept: is(2)}, but(word(2, &a, 0, is(1), is(2)), again),
		}},
		{"what is lower than the oldest has ended", []step{
			word(1, &a, 1, is(), is(1)), {Now: now, Oldest: 5, Received: 4, Missing: is(), Kept: is(1)},
			but(word(3, &b, 4, is(), is(1)), refused("ended")), word(5, &c, 5, is(), is(1, 5)),
		}},
		{"an oldest number that was overtaken", []step{
			{Now: now, Oldest: 5, Received: 4, Missing: is(), Kept: is()}, {Now: now, Oldest: 2, Received: 4, Missing: is(), Kept: is()},
			but(word(1, &a, 4, is(), is()), refused("ended")),
		}},
		{"an oldest number that names a gap", []step{
			word(6, &a, 0, is(1, 2, 3, 4, 5), is(6)), {Now: now, Oldest: 4, Received: 3, Missing: is(4, 5), Kept: is(6)},
		}},
		{"a used number is forgotten once its envelope ended", []step{
			word(1, &a, 1, is(), is(1)),
			{Now: over - 1, Oldest: 1, Received: 1, Missing: is(), Kept: is(1)},
			{Now: over, Oldest: 1, Received: 1, Missing: is(), Kept: is()},
			but(word(1, &a, 1, is(), is()), refused("ended")),
		}},
		{"a used number above a missing one is not forgotten", []step{
			word(2, &a, 0, is(1), is(2)), {Now: over, Oldest: 1, Received: 0, Missing: is(1), Kept: is(2)},
			{Now: over, Number: 1, Ended: true, Received: 2, Missing: is(), Kept: is()},
		}},
		{"a word sealed again with a later end is kept until that", []step{
			word(1, &a, 1, is(), is(1)),
			but(word(1, &a, 1, is(), is(1)), func(s *step) { s.Again, s.Until = true, until+day }),
			but(word(1, &a, 1, is(), is(1)), again),
			{Now: over, Oldest: 1, Received: 1, Missing: is(), Kept: is(1)},
			{Now: over + day, Oldest: 1, Received: 1, Missing: is(), Kept: is()},
		}},
	}
	for _, tc := range vectors(t, "numbers.json", made) {
		t.Run(tc.Name, func(t *testing.T) {
			var marks remote.Marks
			rows := map[int64]remote.Row{}
			for i, step := range tc.Steps {
				// Read from what was stored alone, as after a restart.
				var stored []remote.Row
				for _, row := range rows {
					stored = append(stored, row)
				}
				numbers := remote.ReadNumbers(marks, stored)
				var change remote.Change
				var err error
				switch {
				case step.Ended:
					change = numbers.EndNumber(step.Number, step.Until, step.Now)
				case step.Number == 0:
					change = numbers.OldestNumber(step.Oldest, step.Now)
				default:
					change, err = numbers.TakeNumber(step.Number, step.Until, step.ID, step.Oldest, step.Now)
				}
				reason := step.Refused
				if step.Again {
					reason = "again"
				}
				requireRefused(t, reason, err)
				if reason == "ended" || reason == "number_used" {
					require.Equal(t, remote.Change{Marks: marks}, change, "step %d", i)
				}
				b, err := json.Marshal(change)
				require.NoError(t, err)
				change = remote.Change{}
				require.NoError(t, json.Unmarshal(b, &change))
				numbers.Apply(change)
				marks = change.Marks
				for _, row := range change.Put {
					rows[row.Number] = row
				}
				for _, number := range change.Forget {
					delete(rows, number)
				}
				kept := is()
				for number, row := range rows {
					if !row.Ended {
						kept = append(kept, number)
					}
				}
				require.ElementsMatch(t, step.Kept, kept, "step %d", i)
				require.Equal(t, step.Received, numbers.Through, "step %d", i)
				require.ElementsMatch(t, step.Missing, numbers.Missing(200), "step %d", i)
			}
		})
	}
}

func TestNumbers_WritesWhatChangedAlone(t *testing.T) {
	newCast(t, 24)
	var numbers remote.Numbers
	for number := range int64(100) {
		id := remote.NewRandomID()
		change, err := numbers.TakeNumber(number+1, now+7*day, &id, 1, now)
		require.NoError(t, err)
		require.Len(t, change.Put, 1)
		require.Empty(t, change.Forget)
		numbers.Apply(change)
	}
	id := remote.NewRandomID()
	far, err := numbers.TakeNumber(1_000_000, now+7*day, &id, 1, now)
	require.NoError(t, err)
	numbers.Apply(far)
	require.Equal(t, []int64{101, 102, 103}, numbers.Missing(3))
}

// Between Open and Apply lies the caller's transaction.
func TestOpen_WhatIsStoredWithAWord(t *testing.T) {
	c := newCast(t, 25)
	l := listed(t, c.pc, c.phone)
	numbers := remote.ReadNumbers(remote.Marks{}, nil)
	r := remote.Recipient{Account: account, Self: c.pc.id(), List: l, Key: keyOf(c.pc), Numbers: func(remote.Hash) *remote.Numbers { return numbers }}
	seal := func(class remote.Class, number int64, text string) remote.Envelope {
		h := head(c.phone, c.pc, l, class)
		h.Number = number
		e, err := remote.Seal(h, []byte(text), c.pc.receiving.PublicKey().Bytes(), c.phone.identity)
		require.NoError(t, err)
		return e
	}
	text := func(word string, received, oldest int64, data any) string {
		w, err := remote.NewWord(word, nil, data)
		require.NoError(t, err)
		w.Received, w.Oldest = received, oldest
		b, err := w.Bytes()
		require.NoError(t, err)
		return string(b)
	}
	write := text(remote.SayChatWrite, 4, 1, remote.ChatWriteData{Bot: "b1", Text: "Hi", WrittenAt: now})
	first := seal(remote.ClassKept, 1, write)

	// A transaction that failed: nothing was taken.
	for range 2 {
		taken, err := r.Open(first, now)
		require.NoError(t, err)
		_, err = taken.Word()
		require.NoError(t, err)
		require.Equal(t, remote.Marks{Through: 1, Known: 1, Received: 4}, taken.Change.Marks)
		require.Equal(t, []remote.Row{{Number: 1, ID: taken.ID, Until: taken.Head.Until}}, taken.Change.Put)
		require.Zero(t, numbers.Marks)
	}
	open := func(e remote.Envelope) remote.Taken {
		taken, err := r.Open(e, now)
		require.NoError(t, err)
		numbers.Apply(taken.Change)
		return taken
	}
	open(first)
	taken := open(first)
	word, err := taken.Word()
	requireRefused(t, "again", err)
	require.Zero(t, word)

	// Another word under the number.
	_, err = r.Open(seal(remote.ClassKept, 1, text(remote.SayErased, 9, 1, remote.ErasedData{})), now)
	requireRefused(t, "number_used", err)

	// The same word under another number is refused and uses it.
	taken = open(seal(remote.ClassKept, 2, write))
	_, err = taken.Word()
	requireRefused(t, "id_used", err)
	require.Equal(t, int64(2), numbers.Through)

	// A word that is refused still has its ID for the receipt.
	taken = open(seal(remote.ClassKept, 3, strings.Replace(text(remote.SayErased, 0, 1, remote.ErasedData{}), `"received":0`, `"received":-1`, 1)))
	_, err = taken.Word()
	requireRefused(t, "word", err)
	require.NotNil(t, taken.ID)
	require.Equal(t, int64(3), numbers.Through)
	taken = open(seal(remote.ClassKept, 4, `{"id":3}`))
	require.Nil(t, taken.ID)
	require.Equal(t, int64(4), numbers.Through)

	// A live word carries both numbers of the kept ones too.
	open(seal(remote.ClassLive, 3, text(remote.SayViewGet, 7, 8, remote.ViewGetData{})))
	require.Equal(t, remote.Marks{Through: 7, Known: 7, Live: 3, Received: 7}, numbers.Marks)
	open(seal(remote.ClassLive, 4, text(remote.SayViewGet, 2, 3, remote.ViewGetData{})))
	require.Equal(t, remote.Marks{Through: 7, Known: 7, Live: 4, Received: 7}, numbers.Marks)
	_, err = r.Open(seal(remote.ClassLive, 4, text(remote.SayViewGet, 2, 3, remote.ViewGetData{})), now)
	requireRefused(t, "seen", err)
}
