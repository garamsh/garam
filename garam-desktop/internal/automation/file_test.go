package automation_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
)

// A resource with every field of its file set reads back as it was
// written.
func TestFileRoundTrip(t *testing.T) {
	r := automation.Resource{
		Spec: automation.Spec{
			Bot: "mira",
			Schedule: &automation.Schedule{
				Every: automation.EveryWeek, At: "09:30", Days: []time.Weekday{time.Monday, time.Friday},
			},
			On: true,
			When: automation.Condition{
				Scope: automation.ScopeAnyone, Senders: []string{"noor"}, Contains: []string{"invoice", "due"},
			},
			Allow: automation.Allow{Tools: []string{"list_inbox"}, Outputs: []string{"mail"}, All: true},
		},
		Instruction: "Read the mail.\n\nAnswer what is due ---\n---\nwith a summary.",
	}
	data, err := automation.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	back, err := automation.Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, r) {
		t.Fatalf("read back %+v from\n%s\nwant %+v", back, data, r)
	}
	head := strings.SplitN(string(data), "\n", 7)
	want := []string{"---", `bot: "mira"`, `schedule: {"every":"weekly","interval":0,"at":"09:30","days":[1,5]}`,
		"on: true", `when: {"scope":"anyone","senders":["noor"],"contains":["invoice","due"]}`,
		`allow: {"tools":["list_inbox"],"outputs":["mail"],"all":true}`}
	if !reflect.DeepEqual(head[:6], want) {
		t.Fatalf("the head is %q, want %q", head[:6], want)
	}
}

// A file the owner wrote by hand, with spaces as YAML has them and no
// schedule, reads as its spec.
func TestFileWrittenByHand(t *testing.T) {
	r, err := automation.Unmarshal([]byte("---\r\nbot:   \"mira\"\r\non: false\r\n---\r\nSay hello.\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Spec.Bot != "mira" || r.Spec.Schedule != nil || r.Spec.On || r.Instruction != "Say hello." {
		t.Fatalf("read %+v", r)
	}
}

func TestFileThatHoldsNoAutomation(t *testing.T) {
	for name, file := range map[string]string{
		"no head":        "Say hello.\n",
		"an open head":   "---\nbot: \"mira\"\nSay hello.\n",
		"no bot":         "---\non: true\n---\nSay hello.\n",
		"an unknown key": "---\nbot: \"mira\"\nbots: [\"noor\"]\n---\nSay hello.\n",
		"not key: value": "---\nbot \"mira\"\n---\nSay hello.\n",
		"not JSON":       "---\nbot: mira\n---\nSay hello.\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := automation.Unmarshal([]byte(file)); !errors.Is(err, automation.ErrFile) {
				t.Fatalf("Unmarshal answered %v, want %v", err, automation.ErrFile)
			}
		})
	}
}
