package remote_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

// arrivalStep is one thing that happens to the kept numbers of one
// sender: a word that was opened, a head whose body ended, or the
// oldest number a word named.
type arrivalStep struct {
	Number int64            `json:"number,omitempty"`
	ID     *remote.RandomID `json:"id,omitempty"`
	Ended  int64            `json:"ended,omitempty"`
	Oldest int64            `json:"oldest,omitempty"`
	// Again says that the same receipt is given and nothing is done.
	Again    bool    `json:"again,omitempty"`
	Refused  string  `json:"refused,omitempty"`
	Received int64   `json:"received"`
	Missing  []int64 `json:"missing"`
}

type arrivalCase struct {
	Name  string        `json:"name"`
	Steps []arrivalStep `json:"steps"`
}

func TestArrivals_Vectors(t *testing.T) {
	newCast(t, 13)
	a, b, c := remote.NewRandomID(), remote.NewRandomID(), remote.NewRandomID()
	none := []int64{}
	file := vectors(t, "numbers.json", []arrivalCase{
		{"in order", []arrivalStep{{Number: 1, ID: &a, Received: 1, Missing: none}, {Number: 2, ID: &b, Received: 2, Missing: none}}},
		{"the same word sealed again, to a new key too", []arrivalStep{
			{Number: 1, ID: &a, Received: 1, Missing: none}, {Number: 1, ID: &a, Again: true, Received: 1, Missing: none},
		}},
		{"another word under a used number", []arrivalStep{
			{Number: 1, ID: &a, Received: 1, Missing: none}, {Number: 1, ID: &b, Refused: "number_used", Received: 1, Missing: none},
		}},
		{"a used ID under another number", []arrivalStep{
			{Number: 1, ID: &a, Received: 1, Missing: none}, {Number: 2, ID: &a, Refused: "id_used", Received: 2, Missing: none},
			{Number: 2, ID: &a, Again: true, Received: 2, Missing: none},
		}},
		{"a missing number that comes", []arrivalStep{
			{Number: 1, ID: &a, Received: 1, Missing: none}, {Number: 3, ID: &c, Received: 1, Missing: []int64{2}}, {Number: 2, ID: &b, Received: 3, Missing: none},
		}},
		{"a missing number that ended", []arrivalStep{
			{Number: 1, ID: &a, Received: 1, Missing: none}, {Number: 4, ID: &c, Received: 1, Missing: []int64{2, 3}},
			{Ended: 3, Received: 1, Missing: []int64{2}}, {Ended: 2, Received: 4, Missing: none},
			{Number: 2, ID: &b, Refused: "ended", Received: 4, Missing: none},
		}},
		{"an ended number above a missing one, whose word comes late", []arrivalStep{
			{Ended: 2, Received: 0, Missing: []int64{1}}, {Number: 2, ID: &b, Refused: "ended", Received: 0, Missing: []int64{1}},
		}},
		{"an end that was told of a used number", []arrivalStep{
			{Number: 2, ID: &a, Received: 0, Missing: []int64{1}}, {Ended: 2, Received: 0, Missing: []int64{1}},
			{Number: 2, ID: &a, Again: true, Received: 0, Missing: []int64{1}},
		}},
		{"what is lower than the oldest has ended", []arrivalStep{
			{Number: 1, ID: &a, Received: 1, Missing: none}, {Oldest: 5, Received: 4, Missing: none},
			{Number: 3, ID: &b, Refused: "ended", Received: 4, Missing: none}, {Number: 5, ID: &c, Received: 5, Missing: none},
		}},
		{"an oldest number that was overtaken", []arrivalStep{
			{Oldest: 5, Received: 4, Missing: none}, {Oldest: 2, Received: 4, Missing: none}, {Number: 1, ID: &a, Refused: "ended", Received: 4, Missing: none},
		}},
		{"an oldest number that names a gap", []arrivalStep{
			{Number: 6, ID: &a, Received: 0, Missing: []int64{1, 2, 3, 4, 5}}, {Oldest: 4, Received: 3, Missing: []int64{4, 5}},
		}},
	})
	for _, tc := range file {
		t.Run(tc.Name, func(t *testing.T) {
			var arrivals remote.Arrivals
			for i, step := range tc.Steps {
				// Kept across a restart between any two steps.
				kept, err := json.Marshal(arrivals)
				require.NoError(t, err)
				arrivals = remote.Arrivals{}
				require.NoError(t, json.Unmarshal(kept, &arrivals))
				switch {
				case step.ID != nil:
					again, err := arrivals.Take(step.Number, *step.ID)
					requireRefused(t, step.Refused, err)
					require.Equal(t, step.Again, again, "step %d", i)
				case step.Ended != 0:
					arrivals.End(step.Ended)
				default:
					arrivals.Oldest(step.Oldest)
				}
				require.Equal(t, step.Received, arrivals.Through, "step %d", i)
				require.ElementsMatch(t, step.Missing, arrivals.Missing(200), "step %d", i)
			}
		})
	}
	var many remote.Arrivals
	_, err := many.Take(1_000_000, a)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2, 3}, many.Missing(3))
}
