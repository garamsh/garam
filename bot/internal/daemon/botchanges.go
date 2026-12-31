package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

const (
	// botChangesFile holds the record in the daemon's state folder, one line of JSON each.
	botChangesFile = "bot-changes.jsonl"
	// botChangesBroken holds the last record that had a line it could not read.
	botChangesBroken = botChangesFile + ".broken"
	// botChangesKept is how many lines are kept of each Bot, so that one changed again and again
	// pushes out no other's.
	botChangesKept = 200
	// botChangeRepeats is how long after a change the same one by the same subject joins its line.
	botChangeRepeats = 10 * time.Minute
	// botDeletedKept is how long the line that says a Bot was deleted is kept.
	botDeletedKept = 90 * 24 * time.Hour
	// botDeletedLines is how many such lines are kept in all, so that Bots made and deleted under new
	// names grow the record no further.
	botDeletedLines = 500
)

// Actor is who asks for a change of an object: the account of the connection's peer, and the connection.
type Actor struct {
	Account *int
	Conn    net.Conn
}

// CallerRuns is a provider that can tell whose run with no sandbox a connection's peer is part of.
type CallerRuns interface {
	// CallerBot is the identity of that Bot, false where it cannot tell.
	CallerBot(conn net.Conn) (string, bool)
}

// asked is an Actor with the identity of the Bot it was told to be, empty where it could not.
type asked struct {
	account  *int
	identity string
}

// connKey is the context key connContext keeps a request's connection under.
type connKey struct{}

// connContext is v1alpha1.ConnContext that keeps the connection too.
func connContext(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(v1alpha1.ConnContext(ctx, conn), connKey{}, conn)
}

// actor is who sent r.
func actor(r *http.Request) Actor {
	var by Actor
	if uid, ok := v1alpha1.Peer(r.Context()); ok {
		by.Account = &uid
	}
	by.Conn, _ = r.Context().Value(connKey{}).(net.Conn)

	return by
}

// whoAsks asks the providers whose run the first of by is part of. s.mu is not held.
func (s *service) whoAsks(by []Actor) asked {
	if len(by) == 0 {
		return asked{}
	}
	who := asked{account: by[0].Account}
	if by[0].Conn == nil {
		return who
	}
	s.mu.Lock()
	providers := slices.Clone(s.openRuns)
	s.mu.Unlock()
	for _, p := range providers {
		if runs, ok := p.(CallerRuns); ok {
			if identity, found := runs.CallerBot(by[0].Conn); found {
				who.identity = identity
				break
			}
		}
	}

	return who
}

// botNamedLocked is the name of the Bot of identity, empty for none. s.mu is held.
func (s *service) botNamedLocked(identity string) string {
	for name, uid := range s.botUIDs {
		if identity != "" && uid == identity {
			return name
		}
	}

	return ""
}

// recordPutLocked records what putting o in the place of old, nil where it was made, changed. A put that
// changes no field is not one. s.mu is held.
func (s *service) recordPutLocked(who asked, old, o *object) {
	change := v1alpha1.BotChange{Bot: o.name, Change: v1alpha1.BotChangeCreated, Owner: o.owner, UID: who.account, ByBot: s.botNamedLocked(who.identity)}
	if old != nil {
		was, okWas := old.value.(*declaration.Bot)
		is, okIs := o.value.(*declaration.Bot)
		if !okWas || !okIs {
			return
		}
		change.Change, change.Fields = v1alpha1.BotChangeChanged, v1alpha1.ChangedFields(was, is,
			v1alpha1.OldForm{Classes: old.classes, Pool: old.pool}, v1alpha1.OldForm{Classes: o.classes, Pool: o.pool})
		if len(change.Fields) == 0 {
			return
		}
	}
	s.recordChangeLocked(change)
}

// recordChangeLocked adds change to the record. The change of the object is made already, so a record that
// cannot be kept is logged and refuses nothing. s.mu is held.
func (s *service) recordChangeLocked(change v1alpha1.BotChange) {
	if err := s.readChangesLocked(); err != nil {
		s.log.Warn("a change of a Bot is not recorded", "bot", change.Bot, "error", err)
		return
	}
	change.At, change.Count = time.Now().UTC(), 1
	s.botChanges = addChange(s.botChanges, change)
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	for _, line := range s.botChanges {
		if err := encoder.Encode(line); err != nil {
			s.log.Warn("a change of a Bot is not recorded", "bot", change.Bot, "error", err)
			return
		}
	}
	if err := writeAtomic(s.opts.StateDir, botChangesFile, data.Bytes()); err != nil {
		s.log.Warn("the record of changes of Bots is not kept", "bot", change.Bot, "error", err)
	}
}

// addChange is lines, oldest first, with change at its end.
func addChange(lines []v1alpha1.BotChange, change v1alpha1.BotChange) []v1alpha1.BotChange {
	lines = unexpired(lines, change.At)
	switch change.Change {
	case v1alpha1.BotChangeDeleted:
		lines = slices.DeleteFunc(lines, func(l v1alpha1.BotChange) bool { return l.Bot == change.Bot })
	case v1alpha1.BotChangeChanged:
		same := func(l v1alpha1.BotChange) bool {
			return l.Bot == change.Bot && l.Change == change.Change && l.Owner == change.Owner && l.ByBot == change.ByBot &&
				(l.UID == nil) == (change.UID == nil) && (l.UID == nil || *l.UID == *change.UID) &&
				slices.Equal(l.Fields, change.Fields) && change.At.Sub(l.At) < botChangeRepeats
		}
		if i := slices.IndexFunc(lines, same); i >= 0 {
			change.Count, change.Since = lines[i].Count+1, lines[i].Since
			if change.Since == nil {
				change.Since = &lines[i].At
			}
			first := *change.Since
			change.Since = &first
			lines = slices.Delete(lines, i, i+1)
		}
	}
	lines = append(lines, change)
	deleted := 0
	for _, l := range lines {
		if l.Change == v1alpha1.BotChangeDeleted {
			deleted++
		}
	}
	lines = slices.DeleteFunc(lines, func(l v1alpha1.BotChange) bool {
		if l.Change != v1alpha1.BotChangeDeleted || deleted <= botDeletedLines {
			return false
		}
		deleted--

		return true
	})
	held := 0
	for _, l := range lines {
		if l.Bot == change.Bot {
			held++
		}
	}

	return slices.DeleteFunc(lines, func(l v1alpha1.BotChange) bool {
		if l.Bot != change.Bot || held <= botChangesKept {
			return false
		}
		held--

		return true
	})
}

// unexpired is lines without those of a delete kept for long enough.
func unexpired(lines []v1alpha1.BotChange, now time.Time) []v1alpha1.BotChange {
	return slices.DeleteFunc(lines, func(l v1alpha1.BotChange) bool {
		return l.Change == v1alpha1.BotChangeDeleted && now.Sub(l.At) >= botDeletedKept
	})
}

// readChangesLocked reads the record once. A line that is no line of it is left out, and the file is then
// kept as it was beside the record, which the next change rewrites. s.mu is held.
func (s *service) readChangesLocked() error {
	if s.botChangesRead {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(s.opts.StateDir, botChangesFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read the record of changes of Bots: %w", err)
	}
	s.botChanges = nil
	left := 0
	for line := range bytes.Lines(data) {
		var change v1alpha1.BotChange
		if json.Unmarshal(line, &change) == nil && change.Bot != "" {
			s.botChanges = append(s.botChanges, change)
		} else {
			left++
		}
	}
	if left > 0 {
		if err := writeAtomic(s.opts.StateDir, botChangesBroken, data); err != nil {
			return fmt.Errorf("keep the damaged record of changes of Bots: %w", err)
		}
		s.log.Warn("lines of the record of changes of Bots are left out", "lines", left, "kept", botChangesBroken)
	}
	s.botChangesRead = true

	return nil
}

func (s *service) BotChanges(name string) ([]v1alpha1.BotChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readChangesLocked(); err != nil {
		return nil, err
	}
	s.botChanges = unexpired(s.botChanges, time.Now())
	found := []v1alpha1.BotChange{}
	for _, line := range slices.Backward(s.botChanges) {
		if line.Bot == name {
			found = append(found, line)
		}
	}

	return found, nil
}
