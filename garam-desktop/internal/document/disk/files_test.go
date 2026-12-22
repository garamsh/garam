package disk_test

import (
	"bytes"
	"crypto/sha256"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/cowork"
)

func part(data []byte, n int) []byte {
	return data[n*cowork.PieceSize : min(len(data), (n+1)*cowork.PieceSize)]
}

// send keeps data as a new file, or as the next version of pageID.
func send(t *testing.T, s *disk.Store, name, pageID string, version int, data []byte) document.CoworkFile {
	t.Helper()
	up, err := s.StartUpload(t.Context(), document.CoworkUploadStart{
		Name: name, Size: int64(len(data)), Page: pageID, Version: version,
	})
	require.NoError(t, err)
	// The last part first: parts arrive in any order.
	for n := cowork.PieceCount(int64(len(data))) - 1; n >= 0; n-- {
		require.NoError(t, s.PutPart(t.Context(), up.ID, n, bytes.NewReader(part(data, n))))
	}
	file, err := s.FinishUpload(t.Context(), "owner", up.ID)
	require.NoError(t, err)
	again, err := s.FinishUpload(t.Context(), "owner", up.ID)
	require.NoError(t, err)
	require.Equal(t, file, again, "asked again, the same file")
	return file
}

func read(t *testing.T, s *disk.Store, pageID string) []byte {
	t.Helper()
	content, err := s.PageFile(t.Context(), pageID)
	require.NoError(t, err)
	r, err := content.Open(t.Context())
	require.NoError(t, err)
	defer func() { require.NoError(t, r.Close()) }()
	data, err := io.ReadAll(r)
	require.NoError(t, err)
	return data
}

// text is n bytes of UTF-8 that say where they are.
func text(n int, mark byte) []byte {
	out := bytes.Repeat([]byte{mark}, n)
	for i := 0; i < n; i += 4096 {
		out[i] = '\n'
	}
	return out
}

func onDisk(t *testing.T, root, match string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(root, match))
	require.NoError(t, err)
	return names
}

const pieceFiles = "*.f*.[0-9]*.cw"

func TestFiles_AreKeptInSealedPiecesAndReadByRange(t *testing.T) {
	s, root := open(t)
	data := text(2*cowork.PieceSize+5, 'q')

	file := send(t, s, "secret-plan.md", "", 0, data)

	assert.Equal(t, "secret-plan.md", file.Name)
	assert.Equal(t, "text/markdown", file.Type)
	assert.Equal(t, int64(len(data)), file.Size)
	assert.Len(t, onDisk(t, root, pieceFiles), 3)
	for _, name := range onDisk(t, root, "*") {
		sealed, err := os.ReadFile(name)
		require.NoError(t, err)
		assert.NotContains(t, name, "secret-plan")
		assert.False(t, bytes.Contains(sealed, []byte("secret-plan")), "the name is sealed")
		assert.False(t, bytes.Contains(sealed, []byte(strings.Repeat("q", 64))), "the bytes are sealed")
	}
	assert.Equal(t, data, read(t, reopen(t, root), file.Page))

	content, err := s.PageFile(t.Context(), file.Page)
	require.NoError(t, err)
	r, err := content.Open(t.Context())
	require.NoError(t, err)
	_, err = r.Seek(cowork.PieceSize-2, io.SeekStart)
	require.NoError(t, err)
	got := make([]byte, 4)
	_, err = io.ReadFull(r, got)
	require.NoError(t, err)
	assert.Equal(t, data[cowork.PieceSize-2:cowork.PieceSize+2], got, "a range across two pieces")

	pages, err := s.Pages(t.Context(), false)
	require.NoError(t, err)
	require.Len(t, pages, 1)
	assert.Equal(t, cowork.PageKindFile, pages[0].Kind)
	assert.Equal(t, "secret-plan.md", pages[0].Title)
}

func TestFiles_AnEmptyFileHasNoPiece(t *testing.T) {
	s, root := open(t)
	file := send(t, s, "empty.txt", "", 0, nil)
	assert.Empty(t, onDisk(t, root, pieceFiles))
	assert.Empty(t, read(t, s, file.Page))
}

func TestFiles_VersionsNameTheFileTheyHad(t *testing.T) {
	s, root := open(t)
	old, next := []byte("the first\n"), []byte("the second, longer\n")
	first := send(t, s, "a.txt", "", 0, old)

	second := send(t, s, "b.txt", first.Page, first.Version, next)

	assert.Equal(t, first.Page, second.Page)
	assert.Equal(t, next, read(t, s, first.Page))
	got, err := s.Page(t.Context(), first.Page)
	require.NoError(t, err)
	assert.Equal(t, "b.txt", got.Title, "a title that was the file's name follows it")
	assert.Len(t, onDisk(t, root, pieceFiles), 2, "the old file stays for its version")

	_, err = reopen(t, root).RevertPage(t.Context(), "owner", first.Page, first.Version, false)
	require.NoError(t, err)
	assert.Equal(t, old, read(t, reopen(t, root), first.Page))
}

func TestFiles_ATitleThePersonWroteStays(t *testing.T) {
	s, _ := open(t)
	first := send(t, s, "a.txt", "", 0, []byte("a"))
	title := "Budget"
	renamed, err := s.ChangePage(t.Context(), "owner", first.Page, document.CoworkPageEdit{Title: &title, Version: first.Version})
	require.NoError(t, err)

	send(t, s, "b.txt", first.Page, renamed.Version, []byte("b"))

	got, err := s.Page(t.Context(), first.Page)
	require.NoError(t, err)
	assert.Equal(t, "Budget", got.Title)
}

func TestFiles_Refusals(t *testing.T) {
	s, root := open(t)
	ctx := t.Context()

	_, err := s.StartUpload(ctx, document.CoworkUploadStart{Name: "big", Size: document.MaxUploadBytes + 1})
	assert.Equal(t, document.ErrUploadSize(document.MaxUploadBytes), err)

	disk.SetFree(s, 1000)
	_, err = s.StartUpload(ctx, document.CoworkUploadStart{Name: "full", Size: 5000})
	assert.Equal(t, document.ErrFilesFull(1000), err)
	_, err = s.StartUpload(ctx, document.CoworkUploadStart{Name: "half", Size: 600})
	require.NoError(t, err)
	_, err = s.StartUpload(ctx, document.CoworkUploadStart{Name: "other half", Size: 600})
	assert.Equal(t, document.ErrFilesFull(400), err, "what is on its way is spoken for")

	disk.SetFree(s, 1<<40)
	up, err := s.StartUpload(ctx, document.CoworkUploadStart{Name: "a", Size: 3})
	require.NoError(t, err)
	assert.ErrorIs(t, s.PutPart(ctx, up.ID, 1, strings.NewReader("abc")), cowork.ErrUploadPart, "no such part")
	assert.ErrorIs(t, s.PutPart(ctx, up.ID, 0, strings.NewReader("ab")), cowork.ErrUploadPart, "short")
	assert.ErrorIs(t, s.PutPart(ctx, up.ID, 0, strings.NewReader("abcd")), cowork.ErrUploadPart, "long")
	_, err = s.FinishUpload(ctx, "owner", up.ID)
	assert.ErrorIs(t, err, document.ErrUploadIncomplete)

	require.NoError(t, s.PutPart(ctx, up.ID, 0, strings.NewReader("abc")))
	require.NoError(t, s.CancelUpload(ctx, up.ID))
	assert.Empty(t, onDisk(t, root, pieceFiles))
	_, err = s.GetUpload(ctx, up.ID)
	assert.ErrorIs(t, err, document.ErrUnknownUpload)

	file := send(t, s, "v.txt", "", 0, []byte("v"))
	_, err = s.StartUpload(ctx, document.CoworkUploadStart{Name: "v", Size: 1, Page: file.Page, Version: file.Version + 1})
	assert.ErrorIs(t, err, document.ErrStalePage)
}

func TestFiles_AnUploadNothingIsSentToForADayGoes(t *testing.T) {
	ring := &pagetest.Keyring{}
	root := filepath.Join(t.TempDir(), "cowork")
	at := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	s, err := disk.Open(t.Context(), root, ring, func() time.Time { return at })
	require.NoError(t, err)
	up, err := s.StartUpload(t.Context(), document.CoworkUploadStart{Name: "a", Size: 1})
	require.NoError(t, err)
	require.NoError(t, s.PutPart(t.Context(), up.ID, 0, strings.NewReader("a")))

	at = at.Add(23 * time.Hour)
	require.NoError(t, s.SweepUploads(t.Context()))
	assert.Len(t, onDisk(t, root, pieceFiles), 1)

	at = at.Add(24 * time.Hour)
	require.NoError(t, s.SweepUploads(t.Context()))
	assert.Empty(t, onDisk(t, root, pieceFiles))
	_, err = s.GetUpload(t.Context(), up.ID)
	assert.ErrorIs(t, err, document.ErrUnknownUpload)
}

func TestFiles_APurgedPageTakesItsPieces(t *testing.T) {
	s, root := open(t)
	file := send(t, s, "a.txt", "", 0, []byte("a"))
	content, err := s.PageFile(t.Context(), file.Page)
	require.NoError(t, err)

	require.NoError(t, s.TrashPage(t.Context(), "owner", file.Page))
	require.NoError(t, s.PurgePage(t.Context(), file.Page))

	assert.Empty(t, onDisk(t, root, pieceFiles))
	_, err = content.Open(t.Context())
	assert.ErrorIs(t, err, document.ErrUnknownNode)
}

func TestFiles_ALockedCoworkReadsAndWritesNone(t *testing.T) {
	ring := &pagetest.Keyring{Down: true}
	s, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), ring, time.Now)
	require.NoError(t, err)

	_, err = s.StartUpload(t.Context(), document.CoworkUploadStart{Name: "a", Size: 1})
	assert.ErrorIs(t, err, page.ErrLocked)
	_, err = s.PageFile(t.Context(), "any")
	assert.ErrorIs(t, err, page.ErrLocked)
	_, err = s.FileRoom(t.Context())
	assert.ErrorIs(t, err, page.ErrLocked)
	assert.ErrorIs(t, s.PutPart(t.Context(), "any", 0, strings.NewReader("a")), page.ErrLocked)
}

func TestFiles_TheNodeAPIReadsAndReplacesAFileKeptInPieces(t *testing.T) {
	s, _ := open(t)
	sent := send(t, s, "a.txt", "", 0, []byte("sent in parts"))

	_, data, err := s.File(t.Context(), sent.Page)
	require.NoError(t, err)
	assert.Equal(t, "sent in parts", string(data))

	// Of the same length and type as the one it replaces.
	_, err = s.PutFile(t.Context(), "owner", sent.Page, []byte("put in whole!"))
	require.NoError(t, err)
	assert.Equal(t, "put in whole!", string(read(t, s, sent.Page)))

	big := send(t, s, "big.txt", "", 0, text(document.MaxFileBytes+1, 'b'))
	_, _, err = s.File(t.Context(), big.Page)
	assert.ErrorIs(t, err, document.ErrFileSize)
}

// The folder testdata holds is what v0.1.0-rc.2 wrote: a file node with
// the file kept whole in "<id>.file.cw", under a key of 0x5a.
func TestFiles_AFileAnEarlierReleaseKeptIsRead(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	require.NoError(t, os.CopyFS(root, os.DirFS("testdata/cowork-v0.1.0-rc.2")))
	ring := &pagetest.Keyring{}
	require.NoError(t, ring.Set(t.Context(), page.KeyRef, secret.Value(strings.Repeat("5a", 32))))
	s, err := disk.Open(t.Context(), root, ring, time.Now)
	require.NoError(t, err)
	pages, err := s.Pages(t.Context(), false)
	require.NoError(t, err)
	require.Len(t, pages, 1)

	content, err := s.PageFile(t.Context(), pages[0].ID)
	require.NoError(t, err)

	assert.Equal(t, document.CoworkFile{
		Page: pages[0].ID, Name: "notes.txt", Type: "text/plain", Size: 20, Version: pages[0].Version,
	}, content.File)
	assert.Equal(t, "kept by v0.1.0-rc.2\n", string(read(t, s, pages[0].ID)))

	// Replaced, the version before still reads it.
	send(t, s, "notes.txt", pages[0].ID, pages[0].Version, []byte("new"))
	_, err = s.RevertPage(t.Context(), "owner", pages[0].ID, pages[0].Version, false)
	require.NoError(t, err)
	assert.Equal(t, "kept by v0.1.0-rc.2\n", string(read(t, s, pages[0].ID)))
}

// The largest file, kept and read back a part at a time. It writes a
// gigabyte under TMPDIR, so it runs where GARAM_TEST_LARGE is set.
func TestFiles_TheLargestFileGoesInAndOutWithoutBeingWholeInMemory(t *testing.T) {
	if os.Getenv("GARAM_TEST_LARGE") == "" {
		t.Skip("set GARAM_TEST_LARGE to keep and read 500 MiB")
	}
	const size = document.MaxUploadBytes
	s, _ := open(t)
	var peak uint64
	measure := func() {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		peak = max(peak, m.HeapSys-m.HeapReleased)
	}
	up, err := s.StartUpload(t.Context(), document.CoworkUploadStart{Name: "large.bin", Size: size})
	require.NoError(t, err)
	source, sent := rand.NewChaCha8([32]byte{1}), sha256.New()
	buf := make([]byte, cowork.PieceSize)
	for n := range cowork.PieceCount(size) {
		length, _ := cowork.PieceLen(size, n)
		_, err := io.ReadFull(source, buf[:length])
		require.NoError(t, err)
		sent.Write(buf[:length])
		require.NoError(t, s.PutPart(t.Context(), up.ID, n, bytes.NewReader(buf[:length])))
		measure()
	}
	file, err := s.FinishUpload(t.Context(), "owner", up.ID)
	require.NoError(t, err)

	content, err := s.PageFile(t.Context(), file.Page)
	require.NoError(t, err)
	r, err := content.Open(t.Context())
	require.NoError(t, err)
	got := sha256.New()
	read := int64(0)
	for {
		n, err := r.Read(buf)
		got.Write(buf[:n])
		if read/cowork.PieceSize != (read+int64(n))/cowork.PieceSize {
			measure()
		}
		read += int64(n)
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
	}
	assert.Equal(t, int64(size), read)
	assert.Equal(t, sent.Sum(nil), got.Sum(nil))
	t.Logf("heap held at most %d MiB", peak>>20)
	assert.Less(t, peak, uint64(128<<20))
}

// begin starts an upload of data and sends its one part.
func begin(t *testing.T, s *disk.Store, start document.CoworkUploadStart, data string) string {
	t.Helper()
	start.Size = int64(len(data))
	up, err := s.StartUpload(t.Context(), start)
	require.NoError(t, err)
	require.NoError(t, s.PutPart(t.Context(), up.ID, 0, strings.NewReader(data)))
	return up.ID
}

func TestFiles_ANewTitleOrPlaceLosesNoUpload(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	folder := send(t, s, "folder.txt", "", 0, []byte("f"))
	file := send(t, s, "a.txt", "", 0, []byte("old"))
	up := begin(t, s, document.CoworkUploadStart{Name: "a.txt", Page: file.Page, Version: file.Version}, "new")

	title := "Renamed"
	renamed, err := s.ChangePage(ctx, "owner", file.Page, document.CoworkPageEdit{Version: file.Version, Title: &title})
	require.NoError(t, err)
	_, err = s.MovePage(ctx, "owner", file.Page, folder.Page, "")
	require.NoError(t, err)

	made, err := s.FinishUpload(ctx, "owner", up)
	require.NoError(t, err)
	assert.Greater(t, made.Version, renamed.Version)
	assert.Equal(t, []byte("new"), read(t, s, file.Page))
	got, err := s.Page(ctx, file.Page)
	require.NoError(t, err)
	assert.Equal(t, "Renamed", got.Title)
}

func TestFiles_AnUploadOverAChangedFileIsRefused(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	file := send(t, s, "a.txt", "", 0, []byte("one"))
	up := begin(t, s, document.CoworkUploadStart{Name: "a.txt", Page: file.Page, Version: file.Version}, "two")
	send(t, s, "a.txt", file.Page, file.Version, []byte("three"))

	_, err := s.FinishUpload(ctx, "owner", up)

	assert.ErrorIs(t, err, document.ErrStalePage)
	assert.Equal(t, []byte("three"), read(t, s, file.Page))
}

func TestFiles_NothingGoesIntoOrUnderAPageInTheTrash(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	folder := send(t, s, "folder.txt", "", 0, []byte("f"))
	inner := begin(t, s, document.CoworkUploadStart{Name: "in.txt", Parent: folder.Page}, "in")
	kept, err := s.FinishUpload(ctx, "owner", inner)
	require.NoError(t, err)
	under := begin(t, s, document.CoworkUploadStart{Name: "new.txt", Parent: folder.Page}, "new")
	deeper := begin(t, s, document.CoworkUploadStart{Name: "deep.txt", Parent: kept.Page}, "deep")
	over := begin(t, s, document.CoworkUploadStart{Name: "in.txt", Page: kept.Page, Version: kept.Version}, "over")

	require.NoError(t, s.TrashPage(ctx, "owner", folder.Page))

	for _, up := range []string{under, deeper, over} {
		_, err := s.FinishUpload(ctx, "owner", up)
		assert.ErrorIs(t, err, document.ErrTrashed)
		_, err = s.GetUpload(ctx, up)
		assert.NoError(t, err, "what was sent is kept")
	}
	_, err = s.StartUpload(ctx, document.CoworkUploadStart{Name: "x", Size: 1, Parent: kept.Page})
	assert.ErrorIs(t, err, document.ErrTrashed)
}
