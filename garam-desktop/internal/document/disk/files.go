package disk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// A file of the personal Cowork is kept in sealed pieces (ADR-0387). It
// arrives a part at a time, each sealed as it comes without holding the
// store, and the page names the file only once every part is kept: a
// run that stops partway leaves the old file as it was, and its pieces
// go at the next start.

// uploadLives is how long an upload nothing is sent to is kept.
const uploadLives = 24 * time.Hour

// pieceOverhead is what sealing adds to a piece on the disk.
const pieceOverhead = 28

// upload is one file on its way in.
type upload struct {
	// busy is held for reading by each part being written, and for
	// writing by what ends the upload.
	busy sync.RWMutex

	id, pageID, fileID string
	key                cowork.FileKey
	start              document.CoworkUploadStart

	// The store's upMu guards the rest.
	parts   map[int]bool
	touched time.Time
	// made is the file, once finished.
	made *document.CoworkFile
	over bool
}

func (u *upload) answer() document.CoworkUpload {
	parts := make([]int, 0, len(u.parts))
	for n := range u.parts {
		parts = append(parts, n)
	}
	slices.Sort(parts)
	return document.CoworkUpload{ID: u.id, Size: u.start.Size, PartSize: cowork.PieceSize, Parts: parts}
}

// unwritten is what the parts still to come will take.
func (u *upload) unwritten() int64 {
	if u.made != nil {
		return 0
	}
	left := u.start.Size
	for n := range u.parts {
		if length, ok := cowork.PieceLen(u.start.Size, n); ok {
			left -= int64(length)
		}
	}
	return left
}

// SweepUploads forgets the uploads nothing was sent to for a day, with
// the pieces of those not finished.
func (s *Store) SweepUploads(ctx context.Context) error {
	s.upMu.Lock()
	var stale []*upload
	for _, u := range s.uploads {
		if s.now().Sub(u.touched) >= uploadLives {
			stale = append(stale, u)
		}
	}
	s.upMu.Unlock()
	var errs []error
	for _, u := range stale {
		errs = append(errs, s.end(ctx, u))
	}
	return errors.Join(errs...)
}

// end forgets u and, where it made no file, removes its pieces.
func (s *Store) end(_ context.Context, u *upload) error {
	u.busy.Lock()
	defer u.busy.Unlock()
	s.upMu.Lock()
	made, over := u.made, u.over
	u.over = true
	delete(s.uploads, u.id)
	s.upMu.Unlock()
	if made != nil || over {
		return nil
	}
	return s.vault.RemovePieces(u.pageID, u.fileID)
}

// uploadByID answers the upload and counts it used.
func (s *Store) uploadByID(ctx context.Context, id string) (*upload, error) {
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	if err := s.SweepUploads(ctx); err != nil {
		return nil, err
	}
	s.upMu.Lock()
	defer s.upMu.Unlock()
	u, ok := s.uploads[id]
	if !ok {
		return nil, document.ErrUnknownUpload
	}
	u.touched = s.now()
	return u, nil
}

// FileRoom is the room on this PC for files.
func (s *Store) FileRoom(context.Context) (document.CoworkFileRoom, error) {
	if err := s.vault.Locked(); err != nil {
		return document.CoworkFileRoom{}, err
	}
	s.upMu.Lock()
	defer s.upMu.Unlock()
	left, err := s.roomLeft()
	return document.CoworkFileRoom{Usable: true, FileLimit: document.MaxUploadBytes, Left: left}, err
}

// roomLeft is the free space less what open uploads will still take.
// The caller holds upMu.
func (s *Store) roomLeft() (int64, error) {
	free, err := s.free(s.root)
	if err != nil {
		return 0, err
	}
	left := int64(min(free, 1<<62))
	for _, u := range s.uploads {
		left -= u.unwritten()
	}
	return max(left, 0), nil
}

// StartUpload opens an upload of the file start says, once the disk has
// room for it.
func (s *Store) StartUpload(ctx context.Context, start document.CoworkUploadStart) (document.CoworkUpload, error) {
	if err := s.vault.Locked(); err != nil {
		return document.CoworkUpload{}, err
	}
	if start.Name == "" {
		return document.CoworkUpload{}, document.ErrNodeName
	}
	if err := cowork.CheckTitle(start.Name); err != nil {
		return document.CoworkUpload{}, err
	}
	if start.Size < 0 {
		return document.CoworkUpload{}, cowork.ErrUploadPart
	}
	if start.Size > document.MaxUploadBytes {
		return document.CoworkUpload{}, document.ErrUploadSize(document.MaxUploadBytes)
	}
	pageID, err := s.target(start)
	if err != nil {
		return document.CoworkUpload{}, err
	}
	if err := s.SweepUploads(ctx); err != nil {
		return document.CoworkUpload{}, err
	}
	s.upMu.Lock()
	defer s.upMu.Unlock()
	left, err := s.roomLeft()
	if err != nil {
		return document.CoworkUpload{}, err
	}
	if start.Size+int64(cowork.PieceCount(start.Size))*pieceOverhead > left {
		return document.CoworkUpload{}, document.ErrFilesFull(left)
	}
	u := &upload{
		id: uuid.NewString(), pageID: pageID, fileID: uuid.NewString(), key: cowork.NewFileKey(),
		start: start, parts: map[int]bool{}, touched: s.now(),
	}
	s.uploads[u.id] = u
	return u.answer(), nil
}

// target is the page an upload is for: the one it replaces the file of,
// or a new ID.
func (s *Store) target(start document.CoworkUploadStart) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if start.Page != "" {
		p, err := s.replaced(start)
		return p.ID, err
	}
	if start.Parent != "" {
		if _, err := s.pageByID(start.Parent); err != nil {
			return "", err
		}
	}
	return uuid.NewString(), nil
}

// replaced is the page whose file start replaces, as it was read. The
// caller holds the store.
func (s *Store) replaced(start document.CoworkUploadStart) (page.Page, error) {
	p, err := s.pageByID(start.Page)
	if err != nil {
		return page.Page{}, err
	}
	if p.Kind != cowork.PageKindFile {
		return page.Page{}, document.ErrNotFile
	}
	if p.Version != start.Version {
		return page.Page{}, document.ErrStalePage
	}
	return p, nil
}

// GetUpload answers an upload and the parts it has.
func (s *Store) GetUpload(ctx context.Context, id string) (document.CoworkUpload, error) {
	u, err := s.uploadByID(ctx, id)
	if err != nil {
		return document.CoworkUpload{}, err
	}
	s.upMu.Lock()
	defer s.upMu.Unlock()
	return u.answer(), nil
}

// PutPart seals part n, read from r, and keeps it.
func (s *Store) PutPart(ctx context.Context, id string, n int, r io.Reader) error {
	u, err := s.uploadByID(ctx, id)
	if err != nil {
		return err
	}
	want, ok := cowork.PieceLen(u.start.Size, n)
	if !ok {
		return cowork.ErrUploadPart
	}
	// One byte more than the part tells one that runs on.
	buf := make([]byte, want+1)
	got, err := io.ReadFull(r, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return errorx.Wrap(err, "read a part of the file")
	}
	if got != want {
		return cowork.ErrUploadPart
	}
	u.busy.RLock()
	defer u.busy.RUnlock()
	s.upMu.Lock()
	over := u.over || u.made != nil
	s.upMu.Unlock()
	if over {
		return document.ErrUnknownUpload
	}
	if err := s.vault.PutPiece(u.pageID, u.fileID, u.key, u.start.Size, n, buf[:want]); err != nil {
		return err
	}
	s.upMu.Lock()
	defer s.upMu.Unlock()
	u.parts[n], u.touched = true, s.now()
	return nil
}

// CancelUpload forgets an upload and removes its pieces.
func (s *Store) CancelUpload(ctx context.Context, id string) error {
	u, err := s.uploadByID(ctx, id)
	if err != nil {
		return err
	}
	return s.end(ctx, u)
}

// FinishUpload makes the page or the version of an upload whose parts
// are all kept, and answers it again where asked again.
func (s *Store) FinishUpload(ctx context.Context, editor, id string) (document.CoworkFile, error) {
	u, err := s.uploadByID(ctx, id)
	if err != nil {
		return document.CoworkFile{}, err
	}
	u.busy.Lock()
	defer u.busy.Unlock()
	s.upMu.Lock()
	made, over, kept := u.made, u.over, len(u.parts)
	s.upMu.Unlock()
	switch {
	case made != nil:
		return *made, nil
	case over:
		return document.CoworkFile{}, document.ErrUnknownUpload
	case kept != cowork.PieceCount(u.start.Size):
		return document.CoworkFile{}, document.ErrUploadIncomplete
	}
	var first []byte
	if u.start.Size > 0 {
		if first, err = s.vault.Piece(u.pageID, u.fileID, u.key, u.start.Size, 0); err != nil {
			return document.CoworkFile{}, err
		}
	}
	file, err := s.keepFile(editor, u, cowork.FileType(u.start.Name, first))
	if err != nil {
		return document.CoworkFile{}, err
	}
	s.upMu.Lock()
	defer s.upMu.Unlock()
	u.made, u.touched = &file, s.now()
	return file, nil
}

// keepFile writes the page that names u's pieces.
func (s *Store) keepFile(editor string, u *upload, media cowork.MediaType) (document.CoworkFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkFile{}, err
	}
	name := u.start.Name
	var p page.Page
	cause := document.VersionFile
	if u.start.Page != "" {
		var err error
		if p, err = s.replaced(u.start); err != nil {
			return document.CoworkFile{}, err
		}
		// A page named after its file goes on being; another title stays.
		if p.File != nil && p.Title == fileNameOf(p) {
			p.Title = name
		}
	} else {
		if u.start.Parent != "" {
			if _, err := s.pageByID(u.start.Parent); err != nil {
				return document.CoworkFile{}, err
			}
		}
		p = page.Page{
			ID: u.pageID, Parent: u.start.Parent, Kind: cowork.PageKindFile, Title: name,
			Properties: map[cowork.PropertyID]json.RawMessage{}, Author: editor, CreatedAt: s.now().UTC(),
		}
		after := ""
		if row := s.siblings(p.Parent); len(row) > 0 {
			after = row[len(row)-1].ID
		}
		if err := s.place(&p, after); err != nil {
			return document.CoworkFile{}, err
		}
		cause = document.VersionCreate
	}
	p.File = &page.FileInfo{
		MediaType: string(media), Bytes: int(u.start.Size),
		ID: u.fileID, Key: bytes.Clone(u.key[:]), Name: name,
	}
	kept, err := s.keepPage(editor, cause, p)
	if err != nil {
		return document.CoworkFile{}, err
	}
	return document.CoworkFile{Page: p.ID, Name: name, Type: string(media), Size: u.start.Size, Version: kept.Version}, nil
}

// fileNameOf is the name of the file a page holds: the one kept with
// it, or the title of one an earlier release kept without a name.
func fileNameOf(p page.Page) string {
	if p.File != nil && p.File.Name != "" {
		return p.File.Name
	}
	return p.Title
}

// FileContent is one version of a page's file, read where it is kept.
type FileContent struct {
	File document.CoworkFile
	// Tag changes with the bytes.
	Tag string
	// Open reads it, and answers ErrUnknownNode once the page is gone.
	Open func(context.Context) (io.ReadSeekCloser, error)
}

// PageFile answers the file of the page id as it stands: ErrNoFile
// where it holds none.
func (s *Store) PageFile(_ context.Context, id string) (FileContent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return FileContent{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return FileContent{}, err
	}
	if p.File == nil {
		return FileContent{}, document.ErrNoFile
	}
	info := *p.File
	out := FileContent{
		File: document.CoworkFile{Page: id, Name: fileNameOf(p), Type: info.MediaType, Size: int64(info.Bytes), Version: p.Version},
		Tag:  info.ID,
	}
	if info.ID == "" {
		data, err := s.vault.File(id)
		if errors.Is(err, fs.ErrNotExist) {
			return FileContent{}, document.ErrNoFile
		}
		if err != nil {
			return FileContent{}, err
		}
		// An earlier release told the type by the name, so it is told
		// again from the bytes.
		out.File.Type = string(cowork.FileType(out.File.Name, data[:min(len(data), cowork.PieceSize)]))
		out.File.Size = int64(len(data))
		out.Tag = id + "-" + strconv.Itoa(p.Version)
	}
	out.Open = func(context.Context) (io.ReadSeekCloser, error) { return s.openFile(id, info) }
	return out, nil
}

// openFile reads the file info names of the page id.
func (s *Store) openFile(id string, info page.FileInfo) (io.ReadSeekCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	if _, err := s.pageByID(id); err != nil {
		return nil, err
	}
	if info.ID == "" {
		data, err := s.vault.File(id)
		if err != nil {
			return nil, err
		}
		return memoryFile{bytes.NewReader(data)}, nil
	}
	key, err := fileKey(info)
	if err != nil {
		return nil, err
	}
	return &pieces{vault: s.vault, pageID: id, fileID: info.ID, key: key, size: int64(info.Bytes), held: -1}, nil
}

func fileKey(info page.FileInfo) (cowork.FileKey, error) {
	var key cowork.FileKey
	if len(info.Key) != len(key) {
		return key, cowork.ErrPieceDamaged
	}
	copy(key[:], info.Key)
	return key, nil
}

// wholeFile is a file the node API reads in one piece, at most
// document.MaxFileBytes of it. The caller holds the store.
func (s *Store) wholeFile(p page.Page) ([]byte, error) {
	if p.File == nil || p.File.ID == "" {
		return s.vault.File(p.ID)
	}
	if p.File.Bytes > document.MaxFileBytes {
		return nil, document.ErrFileSize
	}
	key, err := fileKey(*p.File)
	if err != nil {
		return nil, err
	}
	r := &pieces{vault: s.vault, pageID: p.ID, fileID: p.File.ID, key: key, size: int64(p.File.Bytes), held: -1}
	return io.ReadAll(r)
}

type memoryFile struct{ *bytes.Reader }

func (memoryFile) Close() error { return nil }

// pieces reads a file kept in pieces, holding one opened piece at a
// time.
type pieces struct {
	vault          *page.Vault
	pageID, fileID string
	key            cowork.FileKey
	size, at       int64
	// held is the number of the piece in plain, -1 for none.
	held  int
	plain []byte
}

func (p *pieces) Read(b []byte) (int, error) {
	if p.at >= p.size {
		return 0, io.EOF
	}
	n := int(p.at / cowork.PieceSize)
	if n != p.held {
		plain, err := p.vault.Piece(p.pageID, p.fileID, p.key, p.size, n)
		if err != nil {
			return 0, errorx.Wrap(err, "read a piece of the file")
		}
		p.held, p.plain = n, plain
	}
	got := copy(b, p.plain[p.at-int64(n)*cowork.PieceSize:])
	p.at += int64(got)
	return got, nil
}

func (p *pieces) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += p.at
	case io.SeekEnd:
		offset += p.size
	}
	if offset < 0 {
		return 0, errorx.New(errorx.KindInvalidArgument, "a place before the start of the file")
	}
	p.at = offset
	return offset, nil
}

func (p *pieces) Close() error {
	p.plain, p.held = nil, -1
	return nil
}

// sweepPieces removes the pieces no page or version names: those of an
// upload a run stopped before finishing. A page whose file or a version
// of it does not open keeps all of its pieces.
func (s *Store) sweepPieces(ctx context.Context) error {
	kept, err := s.vault.Pieces()
	if err != nil {
		return err
	}
	var errs []error
	for pageID, files := range kept {
		used, ok, err := s.named(pageID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !ok {
			continue
		}
		for fileID := range files {
			if !used[fileID] {
				errs = append(errs, s.vault.RemovePieces(pageID, fileID))
			}
		}
	}
	return errors.Join(errs...)
}

// named are the files the page and its versions name, and false where
// that cannot be told.
func (s *Store) named(pageID string) (map[string]bool, bool, error) {
	used := map[string]bool{}
	p, open := s.pages[pageID]
	if !open {
		there, err := s.vault.Exists(pageID)
		return used, err == nil && !there, err
	}
	if p.File != nil {
		used[p.File.ID] = true
	}
	numbers, err := s.vault.Versions(pageID)
	if err != nil {
		return nil, false, err
	}
	for _, n := range numbers {
		v, err := s.vault.Version(pageID, n)
		if err != nil {
			return nil, false, err
		}
		if v.File != nil {
			used[v.File.ID] = true
		}
	}
	return used, true, nil
}
