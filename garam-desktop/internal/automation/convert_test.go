package automation_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/automation/filestore"
	automationsqlite "github.com/garamsh/garam/garam-desktop/internal/automation/sqlite"
)

// The automations the hub's database kept move into files once, each
// with its schedule, bot, text, whether it is on, its due times and its
// last firing, allowing every tool as they did.
func TestConvertLegacy(t *testing.T) {
	h := newHub(t)
	ctx := context.Background()
	fired := at(11, 9, 0)
	if _, err := h.db.ExecContext(ctx,
		"INSERT INTO automations (id, bot, schedule, text, enabled, since, last_fired_at) VALUES "+
			"('B', 'mira', '{\"every\":\"daily\",\"interval\":0,\"at\":\"09:00\",\"days\":null}', 'report', 1, ?, ?), "+
			"('A', 'mira', '{\"every\":\"minutes\",\"interval\":15,\"at\":\"\",\"days\":null}', 'check', 0, ?, NULL)",
		fired.UnixNano(), fired.UnixNano(), start.UnixNano()); err != nil {
		t.Fatal(err)
	}
	files, err := filestore.Open(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	convert := func() {
		t.Helper()
		if err := automation.ConvertLegacy(ctx, automationsqlite.New(h.db), files, h.dir); err != nil {
			t.Fatal(err)
		}
	}
	convert()
	convert()
	// A conversion cut short before its mark is taken up again.
	if err := os.Remove(filepath.Join(h.dir, ".converted")); err != nil {
		t.Fatal(err)
	}
	convert()

	entries, err := os.ReadDir(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	var md []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") {
			md = append(md, e.Name())
		}
	}
	if !reflect.DeepEqual(md, []string{"A.md", "B.md"}) {
		t.Fatalf("the folder holds %v, want one file for each automation", md)
	}

	all, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID != "B" || all[1].ID != "A" {
		t.Fatalf("listed %+v, want the table's order", all)
	}
	b, a := all[0], all[1]
	if b.Spec.Bot != "mira" || !reflect.DeepEqual(*b.Spec.Schedule, automation.Schedule{Every: automation.EveryDay, At: "09:00"}) ||
		b.Instruction != "report" || !b.Spec.On || !b.Spec.Allow.All ||
		b.Status.LastFiredAt == nil || !b.Status.LastFiredAt.Equal(fired) {
		t.Fatalf("converted %+v", b)
	}
	if a.Spec.On || a.Status.LastFiredAt != nil || a.Instruction != "check" || !a.Spec.Allow.All ||
		a.Spec.Schedule.Interval != 15 {
		t.Fatalf("converted %+v", a)
	}
	// Since moved with it: the daily one fired at 9:00 today is due
	// tomorrow, and not again now.
	if b.Status.NextAt == nil || !b.Status.NextAt.Equal(time.Date(2026, time.December, 12, 9, 0, 0, 0, zone)) {
		t.Fatalf("the converted one fires next at %v", b.Status.NextAt)
	}
	if sent := h.fireAt(at(11, 12, 0)); sent != 0 {
		t.Fatalf("a converted due time already fired was sent %d times", sent)
	}
}
