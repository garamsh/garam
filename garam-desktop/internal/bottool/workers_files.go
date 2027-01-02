package bottool

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
	"github.com/garamsh/garam/lib/errorx"
)

// maxCopies is how many repositories one worker starts with.
const maxCopies = 8

// workspace is the folder of a home that a repository is named below.
const workspace = "/workspace/"

// copyOrder is one repository a lead names for a worker.
type copyOrder struct {
	Folder string `json:"folder"`
	Branch string `json:"branch"`
}

// copyClones names the clone of each repository after its folder, no two
// alike, with names the daemon takes for a folder of a home.
func copyClones(orders []copyOrder) ([]worker.Clone, error) {
	if len(orders) > maxCopies {
		return nil, fmt.Errorf("%w: at most %d copies", errArguments, maxCopies)
	}
	var out []worker.Clone
	taken := map[string]bool{}
	for _, o := range orders {
		if o.Folder == "" || o.Branch == "" {
			return nil, fmt.Errorf("%w: a copy names a folder and a branch", errArguments)
		}
		folder := strings.TrimPrefix(o.Folder, workspace)
		name := folderName(path.Base(folder))
		// These are the folders a home has for its own, which the daemon
		// names no clone after.
		switch {
		case name == "":
			name = "copy"
		case slices.Contains([]string{"repo", "tasks", "memory", "from-workers"}, name):
			name = "copy-" + name
		}
		first := name
		for n := 2; taken[name]; n++ {
			name = fmt.Sprintf("%s-%d", first, n)
		}
		taken[name] = true
		out = append(out, worker.Clone{Folder: folder, Branch: o.Branch, Name: name})
	}
	return out, nil
}

// folderName is what of text may name a folder or a part of a branch:
// ASCII letters, digits, _, and - and . after the first, at most 60.
func folderName(text string) string {
	var out strings.Builder
	for _, r := range text {
		plain := r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if plain || out.Len() > 0 && r == '-' {
			out.WriteRune(r)
		} else if out.Len() > 0 && r == '.' && !strings.HasSuffix(out.String(), ".") {
			out.WriteRune(r)
		}
		if out.Len() == 60 {
			break
		}
	}
	name := strings.TrimRight(out.String(), ".")
	// git takes no ref that ends so.
	return strings.TrimSuffix(name, ".lock")
}

// arrival names what is taken of w: its name and a part of its ID, which
// tells workers of one name apart.
func arrival(w worker.Worker) string {
	id := strings.TrimPrefix(w.ID, "w-")
	id = id[:min(len(id), 8)]
	if name := folderName(w.Name); name != "" {
		return name + "-" + id
	}
	return "worker-" + id
}

type workerTaken struct {
	Branch string `json:"branch,omitempty"`
	Commit string `json:"commit,omitempty"`
	Base   string `json:"base,omitempty"`
	Folder string `json:"folder,omitempty"`
	In     string `json:"in,omitempty"`
	Note   string `json:"note,omitempty"`
}

// takeFromWorker brings a copy's branch, or files of it, from the worker
// d to its lead. The turn bears the worker's marks before anything of the
// worker's is brought.
func (s *service) takeFromWorker(
	ctx context.Context, c Call, t markedTurn, d worker.Detail, copied string, files []string,
) (any, error) {
	if err := mayUse(t, &d.Worker, actTake); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(d.Clones, func(k worker.Clone) bool { return k.Name == copied })
	if i < 0 {
		return nil, errorx.New(errorx.KindNotFound, fmt.Sprintf("that worker was given no copy named %q", copied))
	}
	// A turn in hand or to come writes the folder, and may take outside
	// words in after the marks were read.
	if slices.ContainsFunc(d.Turns, func(turn worker.Turn) bool {
		return turn.State == worker.TurnQueued || turn.State == worker.TurnGiven
	}) {
		return nil, worker.ErrWorking
	}
	if err := s.takeWords(ctx, c, t, d.Worker); err != nil {
		return nil, err
	}
	pick := worker.Pick{Clone: copied, Files: files, As: arrival(d.Worker)}
	if len(files) > 0 {
		// Files arrive in a folder of their own each time, since none
		// replaces another.
		pick.As += "-" + randomPart()
	}
	got, err := s.workers.Workers.Take(ctx, d.ID, pick)
	arrived := workerTaken{Branch: "worker/" + pick.As, Commit: got.Commit, Base: got.Base, In: workspace + d.Clones[i].Folder}
	where := fmt.Sprintf("the branch %s in %s", arrived.Branch, arrived.In)
	if len(files) > 0 {
		arrived = workerTaken{Folder: workspace + "from-workers/" + pick.As}
		where = "files in " + arrived.Folder
	}
	// The call's time is over: what was asked for may have arrived.
	late := err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded)
	if err != nil && !late {
		return nil, err
	}
	// A turn told the worker meanwhile may have marked it further: the
	// turn is to bear that before it is told what arrived.
	if err := s.takeAgain(context.WithoutCancel(ctx), c, t, d); err != nil {
		slog.WarnContext(ctx, "a turn was not marked with what its worker read", "bot", c.Bot, "error", err)
		return nil, errorx.New(errorx.KindFailedPrecondition, fmt.Sprintf("this turn could not be marked with what "+
			"the worker read meanwhile, so read none of what may have arrived, %s, in this turn.", where))
	}
	if late {
		return nil, errorx.New(errorx.KindFailedPrecondition, fmt.Sprintf("the time for this call ran out. What was "+
			"asked for may have arrived, %s: look there before you take it again.", where))
	}
	if len(files) == 0 && got.Commit == got.Base {
		arrived.Note = fmt.Sprintf("The worker committed nothing new on that branch. It may have committed "+
			"elsewhere: with tell_worker, have it move the work into %s%s and commit it there.", workspace, copied)
	}
	return arrived, nil
}

// takeAgain gives the turn the marks the worker d came to bear since it
// was read.
func (s *service) takeAgain(ctx context.Context, c Call, t markedTurn, d worker.Detail) error {
	again, err := s.workers.Workers.Read(ctx, d.ID)
	if err != nil || again.Marks == d.Marks {
		return err
	}
	return s.takeWords(ctx, c, t, again.Worker)
}

// randomPart is eight random hex digits.
func randomPart() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
