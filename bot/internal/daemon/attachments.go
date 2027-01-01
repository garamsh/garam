package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// attachmentsName is the directory of the state directory that holds the files of the Bots' messages,
// a directory of each Bot, in it a directory of each message (MSG-10).
const attachmentsName = "attachments"

// attachmentIndex is the file of a message's directory that lists its files in order. The files'
// content is kept under their position alone, so no name given by a client reaches a path of the
// state directory.
const attachmentIndex = "index.json"

// AttachmentsDir is where the state directory stateDir holds the files of the Bots' messages.
func AttachmentsDir(stateDir string) string { return filepath.Join(stateDir, attachmentsName) }

// attachmentEntry is one file of a message as its index lists it.
type attachmentEntry struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
	Size int    `json:"size"`
}

// messageDir is the directory that holds the files of the message id of the Bot name. Both are
// checked: the Bot is held by the place and id is MSG-1's form, which has no separator.
func (s *service) messageDir(name, id string) string {
	return filepath.Join(AttachmentsDir(s.opts.StateDir), name, id)
}

// keepFilesLocked writes the files of a message whole into a directory of their own, which appears
// complete or not at all, so a restart never finds half of them. Each is mode 0600 in a 0700
// directory (DMN-4).
func (s *service) keepFilesLocked(name, id string, files []v1alpha1.MessageFile) error {
	if len(files) == 0 {
		return nil
	}
	final := s.messageDir(name, id)
	tmp := final + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	index := make([]attachmentEntry, len(files))
	for i, f := range files {
		index[i] = attachmentEntry{Name: f.Name, Type: f.Type, Size: len(f.Data)}
		if err := os.WriteFile(filepath.Join(tmp, strconv.Itoa(i)), f.Data, 0o600); err != nil {
			return errors.Join(err, os.RemoveAll(tmp))
		}
	}
	raw, err := json.Marshal(index)
	if err == nil {
		err = os.WriteFile(filepath.Join(tmp, attachmentIndex), raw, 0o600)
	}
	if err == nil {
		err = os.Rename(tmp, final)
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(tmp))
	}
	return nil
}

// dropFilesLocked removes the files of the message id of the Bot name, and the Bot's directory once it
// holds none.
func (s *service) dropFilesLocked(name, id string) error {
	if err := os.RemoveAll(s.messageDir(name, id)); err != nil {
		return err
	}
	// Remove fails while another message's files are in it, which is the answer wanted.
	_ = os.Remove(filepath.Dir(s.messageDir(name, id)))
	return nil
}

func (s *service) MessageFiles(name, id string) ([]v1alpha1.MessageFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.messageDir(name, id)
	raw, err := os.ReadFile(filepath.Join(dir, attachmentIndex))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	// A task once done is never given again, so its files are kept no longer.
	if _, record, err := s.recordLocked(name, id); err != nil || record.Outcome != "" {
		if err := s.dropFilesLocked(name, id); err != nil {
			s.log.Error("a done message's files are not dropped", "bot", name, "message", id, "error", err)
		}
		return nil, nil
	}
	var index []attachmentEntry
	if err := json.Unmarshal(raw, &index); err != nil {
		return nil, fmt.Errorf("%w: the index of the message's files: %v", ErrNotKept, err)
	}
	files := make([]v1alpha1.MessageFile, len(index))
	for i, e := range index {
		data, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(i)))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNotKept, err)
		}
		files[i] = v1alpha1.MessageFile{Name: e.Name, Type: e.Type, Data: data}
	}
	return files, nil
}

// sweepAttachmentsLocked drops the files of a message the place no longer holds, whether its Bot is
// deleted, its message taken or its record never made, and a directory a write left half made. It
// runs before any host child does. s.mu is held.
func (s *service) sweepAttachmentsLocked() error {
	bots, err := os.ReadDir(AttachmentsDir(s.opts.StateDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the attachments: %w", err)
	}
	for _, b := range bots {
		if s.withheld[b.Name()] {
			continue
		}
		botDir := filepath.Join(AttachmentsDir(s.opts.StateDir), b.Name())
		messages, err := os.ReadDir(botDir)
		if err != nil {
			return fmt.Errorf("read the attachments of %s: %w", b.Name(), err)
		}
		for _, m := range messages {
			if _, _, err := s.recordLocked(b.Name(), m.Name()); err != nil {
				if err := os.RemoveAll(filepath.Join(botDir, m.Name())); err != nil {
					return err
				}
			}
		}
		_ = os.Remove(botDir)
	}
	return nil
}

// Attachments puts a message's files in its Bot's workspace, through interface 3.
type Attachments interface {
	// Deliver writes each file whole at hosting.FilePath(message, its name) in the home of the Bot's
	// first attachment's running workspace (FILES-2), replacing one of the same name, and answers where
	// each is. A Bot with no home is ErrNoHome, and one whose workspace does not run is
	// ErrWorkspaceStopped.
	Deliver(ctx context.Context, bot, message string, files []v1alpha1.MessageFile) ([]hosting.MessageFile, error)
}

// NewAttachments is the attachments of the Bots svc runs, in their workspaces, which providers hold. A
// provider's WriteFile follows no symbolic link at any component of the path (interface 3's FILE-3), so
// code in the workspace cannot send a file out of the message's directory by planting one.
func NewAttachments(svc Service, providers []WorkspaceProvider) Attachments {
	return newMemory(svc, providers)
}

func (m *memory) Deliver(ctx context.Context, bot, message string, files []v1alpha1.MessageFile) ([]hosting.MessageFile, error) {
	provider, name, err := m.homeOf(ctx, bot)
	if err != nil {
		return nil, err
	}
	put := make([]hosting.MessageFile, len(files))
	for i, f := range files {
		// A name is one component (MSG-10) and the message's identifier has no separator, so the path
		// is clean and stays under the message's directory.
		path := hosting.FilePath(message, f.Name)
		if err := provider.WriteFile(ctx, name, path, f.Data); err != nil {
			return nil, fmt.Errorf("write file %d: %w", i+1, err)
		}
		put[i] = hosting.MessageFile{Name: f.Name, Type: f.Type, Size: int64(len(f.Data)), Path: path}
	}
	return put, nil
}
