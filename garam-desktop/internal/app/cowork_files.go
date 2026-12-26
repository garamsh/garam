package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/fileserve"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// FileSpace is the files of one space's Cowork.
type FileSpace interface {
	FileRoom(ctx context.Context) (document.CoworkFileRoom, error)
	PageFile(ctx context.Context, page string) (document.FileContent, error)
	StartUpload(ctx context.Context, start document.CoworkUploadStart) (document.CoworkUpload, error)
	PutPart(ctx context.Context, upload string, n int, r io.Reader) error
	GetUpload(ctx context.Context, upload string) (document.CoworkUpload, error)
	FinishUpload(ctx context.Context, editor, upload string) (document.CoworkFile, error)
	CancelUpload(ctx context.Context, upload string) error
}

// CoworkFileService is what the page's FilePort calls: the files of the
// person's own space, whose ID is empty, or of an organization. Their
// bytes go through the port of fileserve and no bound call.
type CoworkFileService struct {
	own  FileSpace
	orgs func(org string) FileSpace
	port *fileserve.Server
	// changes tells the page of a write to the person's own space.
	changes *CoworkService
	// saveAs asks the person where a file is saved, "" for nowhere.
	saveAs func(name string) (string, error)
}

// NewCoworkFileService returns the service over both spaces' files.
func NewCoworkFileService(
	own FileSpace, orgs func(org string) FileSpace, port *fileserve.Server,
	changes *CoworkService, saveAs func(name string) (string, error),
) *CoworkFileService {
	return &CoworkFileService{own: own, orgs: orgs, port: port, changes: changes, saveAs: saveAs}
}

func (s *CoworkFileService) space(space string) FileSpace {
	if space == "" {
		return s.own
	}
	return s.orgs(space)
}

// About answers the file the page holds, nil where it holds none.
func (s *CoworkFileService) About(ctx context.Context, space, page string) (*document.CoworkFile, error) {
	content, err := s.space(space).PageFile(ctx, page)
	if errors.Is(err, document.ErrNoFile) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &content.File, nil
}

// gone says whether err means the file is not this person's to read any
// more: deleted, locked or no longer shared with them.
func gone(err error) bool {
	if errors.Is(err, page.ErrLocked) {
		return true
	}
	kind := errorx.KindOf(err)
	return kind == errorx.KindNotFound || kind == errorx.KindPermissionDenied
}

func (s *CoworkFileService) served(ctx context.Context, space, id string) (fileserve.File, error) {
	content, err := s.space(space).PageFile(ctx, id)
	if err != nil {
		return fileserve.File{}, err
	}
	return fileserve.File{
		Space: space, Name: content.File.Name, Type: content.File.Type, ETag: content.Tag,
		Open: func(ctx context.Context) (io.ReadSeekCloser, error) {
			r, err := content.Open(ctx)
			if err != nil && gone(err) {
				return nil, fmt.Errorf("%w: %w", fileserve.ErrGone, err)
			}
			return r, err
		},
	}, nil
}

// ReadAddress answers an address the page's file is read from.
func (s *CoworkFileService) ReadAddress(ctx context.Context, space, page string) (string, error) {
	file, err := s.served(ctx, space, page)
	if err != nil {
		return "", err
	}
	return s.port.Read(file), nil
}

// ViewAddress answers an address the page's HTML or SVG file is framed
// from.
func (s *CoworkFileService) ViewAddress(ctx context.Context, space, page string) (string, error) {
	file, err := s.served(ctx, space, page)
	if err != nil {
		return "", err
	}
	return s.port.View(file)
}

// Download saves the page's file where the person says.
func (s *CoworkFileService) Download(ctx context.Context, space, page string) error {
	content, err := s.space(space).PageFile(ctx, page)
	if err != nil {
		return err
	}
	to, err := s.saveAs(content.File.Name)
	if err != nil || to == "" {
		return err
	}
	r, err := content.Open(ctx)
	if err != nil {
		return err
	}
	return errors.Join(saveTo(to, r), r.Close())
}

// saveTo writes r beside path and then moves it there, so that a read
// that fails leaves what was there. A new file gets the permissions the
// person's umask gives, and one written over keeps its own.
func saveTo(path string, r io.Reader) (err error) {
	old, err := os.Stat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errorx.Wrap(err, "save the file", errorx.KindUnavailable)
	}
	// os.CreateTemp makes a file of its owner alone, whatever the umask.
	name := filepath.Join(filepath.Dir(path), ".garam-"+uuid.NewString()+".part")
	part, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return errorx.Wrap(err, "save the file", errorx.KindUnavailable)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(name))
		}
	}()
	if old != nil {
		err = part.Chmod(old.Mode().Perm())
	}
	if err == nil {
		_, err = io.Copy(part, r)
	}
	if err = errors.Join(err, part.Close()); err != nil {
		return errorx.Wrap(err, "save the file", errorx.KindUnavailable)
	}
	if err = os.Rename(name, path); err != nil {
		return errorx.Wrap(err, "save the file", errorx.KindUnavailable)
	}
	return nil
}

// Room answers the room the space has for files.
func (s *CoworkFileService) Room(ctx context.Context, space string) (document.CoworkFileRoom, error) {
	return s.space(space).FileRoom(ctx)
}

// Start begins an upload.
func (s *CoworkFileService) Start(ctx context.Context, space string, start document.CoworkUploadStart) (document.CoworkUpload, error) {
	return s.space(space).StartUpload(ctx, start)
}

// PartAddress answers the address the app's page puts part n of the
// upload to.
func (s *CoworkFileService) PartAddress(ctx context.Context, space, upload string, n int) (string, error) {
	files := s.space(space)
	up, err := files.GetUpload(ctx, upload)
	if err != nil {
		return "", err
	}
	return s.port.Send(space, int64(up.PartSize), func(ctx context.Context, r io.Reader) error {
		return partRefusal(files.PutPart(ctx, upload, n, r))
	}), nil
}

// partRefusal is err as the app's page is told it, where it has a code.
func partRefusal(err error) error {
	code, params, ok := errorx.CodeOf(err)
	var over *http.MaxBytesError
	if !ok || errors.As(err, &over) {
		return err
	}
	number := func(name string) int64 {
		// A param not there, or no number, is one the page is not told.
		n, _ := strconv.ParseInt(params[name], 10, 64)
		return n
	}
	out := &fileserve.Refusal{
		Status: http.StatusBadRequest, Code: code, Limit: number("limit"), Left: number("left"),
		Returning: number("returning"), ReturnsAt: number("returnsAt"), RetryAfter: number("retryAfter"),
	}
	if status := statusOf(err); status != nil && *status != 0 {
		out.Status = *status
	}
	return out
}

// Get answers an upload and the parts kept of it.
func (s *CoworkFileService) Get(ctx context.Context, space, upload string) (document.CoworkUpload, error) {
	return s.space(space).GetUpload(ctx, upload)
}

// Finish makes the page, or its next version, of an upload's parts.
func (s *CoworkFileService) Finish(ctx context.Context, space, upload string) (document.CoworkFile, error) {
	file, err := s.space(space).FinishUpload(ctx, participant.OwnerID, upload)
	if err == nil && space == "" {
		s.changes.changed(file.Page, nil)
	}
	return file, err
}

// Cancel gives an upload up.
func (s *CoworkFileService) Cancel(ctx context.Context, space, upload string) error {
	return s.space(space).CancelUpload(ctx, upload)
}
