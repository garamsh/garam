package daemon

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// The refusals of the memory routes (MEM-1 to MEM-8).
var (
	// ErrNoHome is a Bot with no home to read: it has no workspace the daemon serves (MEM-1).
	ErrNoHome = errors.New("the Bot has no home")
	// ErrWorkspaceStopped is a Bot whose workspace does not run, which interface 3 reads while it
	// does (MEM-1).
	ErrWorkspaceStopped = errors.New("the Bot's workspace does not run")
	// ErrMemoryTooLarge is a memory file past MaxMemoryFile (MEM-3).
	ErrMemoryTooLarge = errors.New("the memory file is too large")
	// ErrMemoryForbidden is a peer that is admitted but is not the place owner (MEM-4).
	ErrMemoryForbidden = errors.New("the memory is the place owner's")
	// ErrMemoryChanged is a line that no longer holds the text the client read (MEM-5).
	ErrMemoryChanged = errors.New("the memory line changed")
)

// topicFile is the name of a file of memory/ (ADR 0059 decision 6): one path component, no "..".
var topicFile = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*\.md$`)

// homeRoot is the Bot's home in its workspace (ADR 0059 decision 1).
const homeRoot = "/workspace"

// Memory is a Bot's memory, which the daemon reads and writes in the Bot's home through interface 3.
type Memory interface {
	// File is one memory file (MEM-2).
	File(ctx context.Context, bot, file string) (v1alpha1.MemoryFile, error)
	// Change replaces a line of a memory file, or drops it (MEM-5, MEM-6).
	Change(ctx context.Context, bot string, edit v1alpha1.MemoryEdit) error
}

// NewMemory is the memory of the Bots svc runs, in their workspaces, which providers hold. With no
// provider no Bot has a home.
func NewMemory(svc Service, providers []WorkspaceProvider) Memory {
	m := &memory{svc: svc, providers: map[string]*WorkspaceProvider{}}
	for _, p := range providers {
		if p.Isolated != nil {
			p.Provider = routed{public: p.Provider, isolated: p.Isolated}
		}
		m.providers[p.Name] = &p
	}
	return m
}

type memory struct {
	svc       Service
	providers map[string]*WorkspaceProvider
	// mu orders the daemon's own changes, which read a file and write it whole.
	mu sync.Mutex
}

// pathOf is the file's path in the home, refusing a name that is neither the index nor a topic.
func pathOf(file string) (string, error) {
	switch {
	case file == v1alpha1.MemoryIndex:
		return path.Join(homeRoot, file), nil
	case topicFile.MatchString(file) && !strings.Contains(file, ".."):
		return path.Join(homeRoot, "memory", file), nil
	}
	return "", fmt.Errorf("%w: %q is neither MEMORY.md nor a file of memory/", ErrInvalidRequest, file)
}

// homeOf is the Bot's workspace, refusing a Bot with no home (MEM-1).
func (m *memory) homeOf(ctx context.Context, bot string) (workspace.Provider, workspace.Name, error) {
	info, ok, err := m.svc.AccessBot(bot)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", fmt.Errorf("%w: no object %s/%s", ErrNotFound, v1alpha1.KindBot, bot)
	}
	if len(info.Attachments) == 0 {
		return nil, "", fmt.Errorf("%w: %s declares no workspace", ErrNoHome, bot)
	}
	first := info.Attachments[0]
	if first.Template == nil || first.Template.Lifetime != declaration.LifetimeBot {
		return nil, "", fmt.Errorf("%w: the first workspace of %s is not a template of the Bot lifetime", ErrNoHome, bot)
	}
	class, ok := m.svc.WorkspaceClass(first.Template.Class)
	if !ok {
		return nil, "", fmt.Errorf("%w: the place declares no WorkspaceClass %q", ErrNoHome, first.Template.Class)
	}
	provider, ok := m.providers[class.Provider]
	if !ok {
		return nil, "", fmt.Errorf("%w: the daemon runs no %q provider", ErrNoHome, class.Provider)
	}
	name := workspaceName(m.svc.Place().ID, bot, info.UID, first.Name, provider.Isolated != nil && !info.Egress)
	ws, err := provider.Provider.Get(ctx, name)
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		return nil, "", fmt.Errorf("%w: %s has no workspace yet", ErrNoHome, bot)
	case err != nil:
		return nil, "", fmt.Errorf("%w: %v", ErrNotKept, err)
	case ws.Status.Phase != workspace.PhaseRunning:
		return nil, "", fmt.Errorf("%w: %s", ErrWorkspaceStopped, bot)
	}
	return provider.Provider, name, nil
}

// read is the file's content, whole, or false where the Bot has not written it.
func read(ctx context.Context, p workspace.Provider, name workspace.Name, file string) (string, bool, error) {
	at, err := pathOf(file)
	if err != nil {
		return "", false, err
	}
	data, err := p.ReadFile(ctx, name, at)
	switch {
	case errors.Is(err, workspace.ErrFileNotFound):
		return "", false, nil
	case errors.Is(err, workspace.ErrNotRunning):
		return "", false, ErrWorkspaceStopped
	case err != nil:
		return "", false, fmt.Errorf("%w: %v", ErrNotKept, err)
	case len(data) > v1alpha1.MaxMemoryFile:
		return "", false, fmt.Errorf("%w: %s is past %d bytes", ErrMemoryTooLarge, file, v1alpha1.MaxMemoryFile)
	}
	return string(data), true, nil
}

func (m *memory) File(ctx context.Context, bot, file string) (v1alpha1.MemoryFile, error) {
	if _, err := pathOf(file); err != nil {
		return v1alpha1.MemoryFile{}, err
	}
	p, name, err := m.homeOf(ctx, bot)
	if err != nil {
		return v1alpha1.MemoryFile{}, err
	}
	content, found, err := read(ctx, p, name, file)
	if err != nil {
		return v1alpha1.MemoryFile{}, err
	}
	// The index the Bot has not written is empty; a topic it has not written is not there.
	if !found && file != v1alpha1.MemoryIndex {
		return v1alpha1.MemoryFile{}, fmt.Errorf("%w: %s holds no memory file %q", ErrNotFound, bot, file)
	}
	return v1alpha1.MemoryFile{File: file, Content: content}, nil
}

func (m *memory) Change(ctx context.Context, bot string, edit v1alpha1.MemoryEdit) error {
	at, err := checkEdit(edit)
	if err != nil {
		return err
	}
	p, name, err := m.homeOf(ctx, bot)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	content, found, err := read(ctx, p, name, edit.File)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w: %s holds no memory file %q", ErrNotFound, bot, edit.File)
	}
	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if edit.Line > len(lines) || strings.TrimRight(lines[edit.Line-1], "\r\n") != edit.Was {
		return fmt.Errorf("%w: line %d of %s is not what the client read", ErrMemoryChanged, edit.Line, edit.File)
	}
	if edit.Text == "" {
		lines = append(lines[:edit.Line-1], lines[edit.Line:]...)
	} else {
		lines[edit.Line-1] = edit.Text + "\n"
	}
	if err := p.WriteFile(ctx, name, at, []byte(strings.Join(lines, ""))); err != nil {
		if errors.Is(err, workspace.ErrNotRunning) {
			return ErrWorkspaceStopped
		}
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	return nil
}

// checkEdit is the path of the edit's file, refusing an edit that names no line of one (MEM-5).
func checkEdit(edit v1alpha1.MemoryEdit) (string, error) {
	at, err := pathOf(edit.File)
	switch {
	case err != nil:
		return "", err
	case edit.Line < 1:
		return "", fmt.Errorf("%w: a line counts from 1", ErrInvalidRequest)
	case edit.Was == "" || strings.ContainsAny(edit.Was, "\r\n"):
		return "", fmt.Errorf("%w: was is the one line's text, not empty", ErrInvalidRequest)
	case strings.ContainsAny(edit.Text, "\r\n") || len(edit.Text) > v1alpha1.MaxMemoryLine:
		return "", fmt.Errorf("%w: text is one line of at most %d bytes", ErrInvalidRequest, v1alpha1.MaxMemoryLine)
	}
	return at, nil
}
