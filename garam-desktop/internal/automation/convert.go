package automation

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// convertedMark is the file in the automations' folder that marks the
// automations of before converted.
const convertedMark = ".converted"

// Legacy reads the automations kept before they were files: the
// automations table of the hub's database, which automation/sqlite
// reads.
type Legacy interface {
	List(ctx context.Context) ([]Resource, error)
}

// FromLegacy is an automation of before as a resource: a schedule, a
// bot and a text that chatted as the owner, with no limit on what the
// task it gave could call, which allowing every tool keeps.
func FromLegacy(
	id, bot string, schedule Schedule, text string, on bool, since time.Time, lastFiredAt *time.Time,
) Resource {
	return Resource{
		ID: id,
		Spec: Spec{
			Bot: bot, Schedule: &schedule, On: on, When: Condition{Scope: ScopeOrg}, Allow: Allow{All: true},
		},
		Status:      Status{LastFiredAt: lastFiredAt},
		Instruction: text,
		Since:       since,
	}
}

// ConvertLegacy moves each automation of legacy into to, once: an
// automation to already holds stays as it is, so a conversion cut short
// is taken up again, and a mark in dir, the automations' folder, has
// every later call do nothing. The table stays for a release.
func ConvertLegacy(ctx context.Context, legacy Legacy, to Repository, dir string) error {
	mark := filepath.Join(dir, convertedMark)
	if _, err := os.Stat(mark); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return errorx.Wrap(err, "read whether the automations were converted")
	}
	all, err := legacy.List(ctx)
	if err != nil {
		return err
	}
	for i, r := range all {
		_, err := to.Get(ctx, r.ID)
		if err == nil {
			continue
		}
		if !errors.Is(err, ErrUnknown) {
			return err
		}
		// The table kept the order of its rows, which a time of making
		// before any automation made since keeps.
		r.Created = time.Unix(0, int64(i)).UTC()
		if err := to.Add(ctx, r); err != nil {
			return err
		}
	}
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		return errorx.Wrap(err, "mark the automations converted")
	}
	return nil
}
