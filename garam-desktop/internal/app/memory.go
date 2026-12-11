package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// MemoryService shows a bot's memory, which the daemon reads in the
// bot's home, and changes or forgets one line of it (garam ADR 0233).
// The app writes nothing in the bot's volume: each change is a call to
// the daemon, which writes the file the bot reads at its next task's
// start (garam-bot ADR 0065).
type MemoryService struct {
	client *place.Client
}

// NewMemoryService returns the service over client.
func NewMemoryService(client *place.Client) *MemoryService {
	return &MemoryService{client: client}
}

// memoryWait bounds a memory call: the daemon reads or writes one file
// of at most 1 MiB through the workspace's provider.
const memoryWait = 30 * time.Second

// MemoryState says what reading or changing a bot's memory came to.
type MemoryState string

// The states of a MemoryView.
const (
	// MemoryRead carries the memory as the daemon answered it.
	MemoryRead MemoryState = "read"
	// MemoryDaemonOlder is a daemon older than the memory's release.
	MemoryDaemonOlder MemoryState = "daemonOlder"
	// MemoryNoHome is a bot whose home the daemon does not read: it has
	// no workspace the daemon serves, or none made yet.
	MemoryNoHome MemoryState = "noHome"
	// MemoryStopped is a bot whose workspace does not run.
	MemoryStopped MemoryState = "stopped"
	// MemoryTooLarge is a file past 1 MiB.
	MemoryTooLarge MemoryState = "tooLarge"
	// MemoryForbidden is a memory the daemon serves to another account.
	MemoryForbidden MemoryState = "forbidden"
	// MemoryChanged is a change of a line that no longer holds what the
	// owner read: the page reads the file again.
	MemoryChanged MemoryState = "changed"
	// MemoryNotFound is a bot, or a file of it, that does not exist.
	MemoryNotFound MemoryState = "notFound"
	// MemoryDone is a change the daemon made.
	MemoryDone MemoryState = "done"
)

// MemoryLine is one line of a memory file.
type MemoryLine struct {
	// Number counts from 1, as an edit names the line.
	Number int `json:"number"`
	// Text is the line, without its line break.
	Text string `json:"text"`
	// File is the file of memory/ the line points at, where it does.
	File string `json:"file,omitempty"`
}

// MemoryView is a memory file of a bot, or why it cannot be read.
type MemoryView struct {
	State MemoryState `json:"state"`
	// File is v1alpha1.MemoryIndex, or the file of memory/ the view is
	// of; set where State is read.
	File string `json:"file,omitempty"`
	// Lines are the file's lines that hold text, in order, each with
	// the number an edit of it names. Empty where the bot wrote none.
	Lines []MemoryLine `json:"lines"`
	// Files are the files of memory/ the index points at, in the order
	// it does, without repeats. Set for the index.
	Files []string `json:"files"`
	// Detail is the core's error, where State is not read.
	Detail string `json:"detail,omitempty"`
}

// MemoryResult is what a change came to.
type MemoryResult struct {
	State  MemoryState `json:"state"`
	Detail string      `json:"detail,omitempty"`
}

// Memory reads the memory index MEMORY.md of the bot: one line for each
// memory, and the files of memory/ the lines point at.
func (s *MemoryService) Memory(ctx context.Context, bot string) (MemoryView, error) {
	return s.read(ctx, bot, v1alpha1.MemoryIndex)
}

// MemoryFile reads one file of memory/ of the bot, whose name the index
// gave.
func (s *MemoryService) MemoryFile(ctx context.Context, bot, file string) (MemoryView, error) {
	return s.read(ctx, bot, file)
}

// EditMemoryLine replaces line number of file with text, where the line
// still holds was, which the owner read.
func (s *MemoryService) EditMemoryLine(
	ctx context.Context, bot, file string, number int, was, text string,
) (MemoryResult, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return MemoryResult{}, errors.New("an edited line holds text; forget the line to drop it")
	}
	edit := v1alpha1.MemoryEdit{File: file, Line: number, Was: was, Text: text}
	return s.change(ctx, func(ctx context.Context) error { return s.client.EditMemory(ctx, bot, edit) })
}

// ForgetMemoryLine drops line number of file, where it still holds was,
// which the owner read.
func (s *MemoryService) ForgetMemoryLine(
	ctx context.Context, bot, file string, number int, was string,
) (MemoryResult, error) {
	edit := v1alpha1.MemoryEdit{File: file, Line: number, Was: was}
	return s.change(ctx, func(ctx context.Context) error { return s.client.ForgetMemory(ctx, bot, edit) })
}

func (s *MemoryService) read(ctx context.Context, bot, file string) (MemoryView, error) {
	ctx, cancel := context.WithTimeout(ctx, memoryWait)
	defer cancel()
	memory, err := s.client.Memory(ctx, bot, file)
	if err != nil {
		state, ok := memoryRefusal(err)
		if !ok {
			return MemoryView{}, err
		}
		return MemoryView{State: state, Lines: []MemoryLine{}, Files: []string{}, Detail: err.Error()}, nil
	}
	view := MemoryView{State: MemoryRead, File: memory.File, Lines: []MemoryLine{}, Files: []string{}}
	seen := map[string]bool{}
	for i, text := range strings.Split(memory.Content, "\n") {
		text = strings.TrimRight(text, "\r")
		if strings.TrimSpace(text) == "" {
			continue
		}
		line := MemoryLine{Number: i + 1, Text: text}
		if file == v1alpha1.MemoryIndex {
			if m := topicLink.FindStringSubmatch(text); m != nil && !strings.Contains(m[1], "..") {
				line.File = m[1]
				if !seen[m[1]] {
					seen[m[1]] = true
					view.Files = append(view.Files, m[1])
				}
			}
		}
		view.Lines = append(view.Lines, line)
	}
	return view, nil
}

func (s *MemoryService) change(ctx context.Context, call func(context.Context) error) (MemoryResult, error) {
	ctx, cancel := context.WithTimeout(ctx, memoryWait)
	defer cancel()
	err := call(ctx)
	if err == nil {
		return MemoryResult{State: MemoryDone}, nil
	}
	state, ok := memoryRefusal(err)
	if !ok {
		return MemoryResult{}, err
	}
	return MemoryResult{State: state, Detail: err.Error()}, nil
}

// memoryRefusal is the state of a refusal the page acts on.
func memoryRefusal(err error) (MemoryState, bool) {
	switch {
	case errors.Is(err, place.ErrUnsupported):
		return MemoryDaemonOlder, true
	case errors.Is(err, place.ErrNoHome):
		return MemoryNoHome, true
	case errors.Is(err, place.ErrWorkspaceStopped):
		return MemoryStopped, true
	case errors.Is(err, place.ErrMemoryTooLarge):
		return MemoryTooLarge, true
	case errors.Is(err, place.ErrNotAdmitted):
		return MemoryForbidden, true
	case errors.Is(err, place.ErrMemoryChanged):
		return MemoryChanged, true
	case errors.Is(err, place.ErrNotFound):
		return MemoryNotFound, true
	}
	return "", false
}

// topicLink is a file of memory/ an index line points at, as the bot's
// index writes it: [title](memory/file.md).
var topicLink = regexp.MustCompile(`\(memory/([A-Za-z0-9_-][A-Za-z0-9._-]*\.md)\)`)
