package document_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

const imageLine = `{"id":"i1","type":"image","x":5,"y":6,"width":40,"height":30,"fileId":"f1"}`

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	return b.Bytes()
}

func TestCanvasImage_IsKeptWithItsCanvasAndDrawnAsADataImage(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, canvasDraft(canvas(imageLine)))
	require.NoError(t, err)
	data := pngBytes(t)

	require.NoError(t, h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: "f1", Mime: "image/png", Data: data}))
	images, err := h.Images(ctx, d.ID)
	require.NoError(t, err)
	require.Len(t, images, 1)
	assert.Equal(t, data, images[0].Data)
	assert.Equal(t, d.ID, images[0].Document)

	svg, err := document.CanvasSVG(d.Content, "p1", images)
	require.NoError(t, err)
	assert.Contains(t, svg, `<image x="5" y="6" width="40" height="30"`)
	assert.Contains(t, svg, `href="data:image/png;base64,`+base64.StdEncoding.EncodeToString(data)+`"`)

	bare, err := document.CanvasSVG(d.Content, "p1", nil)
	require.NoError(t, err)
	assert.NotContains(t, bare, "<image ", "an image whose bytes are not kept stays a placeholder")

	require.NoError(t, h.Remove(ctx, participant.OwnerID, d.ID))
	var left int
	require.NoError(t, h.db.QueryRow("SELECT count(*) FROM canvas_images").Scan(&left))
	assert.Zero(t, left, "the images go with the canvas")
}

func TestCanvasImage_RefusesWhatItDoesNotKeep(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, canvasDraft(canvas(imageLine)))
	require.NoError(t, err)
	txt, err := h.Create(ctx, participant.OwnerID, document.Draft{Title: "t", Content: "x", Format: document.FormatText})
	require.NoError(t, err)
	data := pngBytes(t)
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)

	cases := map[string]struct {
		who, doc string
		image    document.Image
	}{
		"svg":             {participant.OwnerID, d.ID, document.Image{ID: "f1", Mime: "image/svg+xml", Data: svg}},
		"svg as png":      {participant.OwnerID, d.ID, document.Image{ID: "f1", Mime: "image/png", Data: svg}},
		"jpeg as png":     {participant.OwnerID, d.ID, document.Image{ID: "f1", Mime: "image/jpeg", Data: data}},
		"empty":           {participant.OwnerID, d.ID, document.Image{ID: "f1", Mime: "image/png"}},
		"too large":       {participant.OwnerID, d.ID, document.Image{ID: "f1", Mime: "image/png", Data: append(append([]byte{}, data...), make([]byte, document.MaxImageBytes)...)}},
		"an id of a path": {participant.OwnerID, d.ID, document.Image{ID: "../f1", Mime: "image/png", Data: data}},
		"not a canvas":    {participant.OwnerID, txt.ID, document.Image{ID: "f1", Mime: "image/png", Data: data}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, h.PutImage(ctx, c.who, c.doc, c.image), document.ErrImage)
		})
	}
	// A bot that may only suggest puts none.
	err = h.PutImage(ctx, "mira", d.ID, document.Image{ID: "f1", Mime: "image/png", Data: data})
	require.ErrorIs(t, err, document.ErrSuggestOnly)
	images, err := h.Images(ctx, d.ID)
	require.NoError(t, err)
	assert.Empty(t, images)
}

func TestCanvasImage_StaysWithinWhatACanvasKeeps(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, canvasDraft(canvas()))
	require.NoError(t, err)
	data := pngBytes(t)

	for i := range document.MaxCanvasImages {
		id := "f" + strings.Repeat("a", i+1)
		require.NoError(t, h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: id, Mime: "image/png", Data: data}))
	}
	err = h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: "one-more", Mime: "image/png", Data: data})
	require.ErrorIs(t, err, document.ErrImage)

	// The same id again replaces; an image no element names and over an
	// hour old is forgotten to make room.
	require.NoError(t, h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: "fa", Mime: "image/png", Data: data}))
	h.now = h.now.Add(2 * time.Hour)
	require.NoError(t, h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: "one-more", Mime: "image/png", Data: data}))
	images, err := h.Images(ctx, d.ID)
	require.NoError(t, err)
	assert.Len(t, images, 1)
}

func TestCanvasImage_StaysWithinTheBytesACanvasKeeps(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, canvasDraft(canvas()))
	require.NoError(t, err)
	// A png header and padding up to the most one image may be.
	full := append(pngBytes(t), make([]byte, document.MaxImageBytes-len(pngBytes(t)))...)
	require.Len(t, full, document.MaxImageBytes)

	for i := range document.MaxCanvasImageBytes / document.MaxImageBytes {
		require.NoError(t, h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: fmt.Sprintf("big%d", i), Mime: "image/png", Data: full}))
	}
	err = h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: "over", Mime: "image/png", Data: pngBytes(t)})
	require.ErrorIs(t, err, document.ErrImage, "the canvas holds 16 MiB and no more")

	// One of the same id replaces it, so the total does not grow.
	require.NoError(t, h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: "big0", Mime: "image/png", Data: full}))
	images, err := h.Images(ctx, d.ID)
	require.NoError(t, err)
	assert.Len(t, images, document.MaxCanvasImageBytes/document.MaxImageBytes)
}

func TestCanvasImage_IsNotPutByOneWhoMayOnlySuggest(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	folder, err := h.CreateFolder(ctx, participant.OwnerID, document.NewFolder{Name: "Read only"})
	require.NoError(t, err)
	draft := canvasDraft(canvas(imageLine))
	draft.Folder = folder.ID
	d, err := h.Create(ctx, participant.OwnerID, draft)
	require.NoError(t, err)
	require.NoError(t, h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: "f1", Mime: "image/png", Data: pngBytes(t)}))
	require.NoError(t, h.SetRule(ctx, participant.OwnerID, document.Rule{
		Folder: folder.ID, Participant: participant.OwnerID, Level: document.LevelSuggest,
	}))

	err = h.PutImage(ctx, participant.OwnerID, d.ID, document.Image{ID: "f2", Mime: "image/png", Data: pngBytes(t)})
	require.ErrorIs(t, err, document.ErrSuggestOnly)
	images, err := h.Images(ctx, d.ID)
	require.NoError(t, err)
	require.Len(t, images, 1, "what is kept is still read")
	assert.Equal(t, "f1", images[0].ID)
}

func TestCanvasImage_SaysWhyItIsRefused(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, participant.OwnerID, canvasDraft(canvas(imageLine)))
	require.NoError(t, err)
	txt, err := h.Create(ctx, participant.OwnerID, document.Draft{Title: "t", Content: "x", Format: document.FormatText})
	require.NoError(t, err)
	data := pngBytes(t)
	cases := map[string]struct {
		doc   string
		image document.Image
		code  string
	}{
		"an id of a path": {d.ID, document.Image{ID: "../f1", Mime: "image/png", Data: data}, "document.image_id"},
		"svg":             {d.ID, document.Image{ID: "f1", Mime: "image/svg+xml", Data: data}, "document.image_mime"},
		"empty":           {d.ID, document.Image{ID: "f1", Mime: "image/png"}, "document.image_size"},
		"jpeg as png":     {d.ID, document.Image{ID: "f1", Mime: "image/jpeg", Data: data}, "document.image_mismatch"},
		"not a canvas":    {txt.ID, document.Image{ID: "f1", Mime: "image/png", Data: data}, "document.image_not_canvas"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			code, _, ok := errorx.CodeOf(h.PutImage(ctx, participant.OwnerID, c.doc, c.image))
			require.True(t, ok)
			assert.Equal(t, c.code, code)
		})
	}
}
