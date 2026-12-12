package document

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits on the images of a canvas (ADR-0238): they live in the hub's
// database beside the document, outside its MaxContentBytes.
const (
	MaxImageBytes       = 2 << 20
	MaxCanvasImages     = 32
	MaxCanvasImageBytes = 16 << 20
	// unusedImageAge is how long an image no element names is kept, so
	// that one put before its element is written is not lost.
	unusedImageAge = time.Hour
)

// ImageMimes are the types of image a canvas keeps. SVG is none: it
// carries script.
var ImageMimes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

var imageID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ErrImage is an image the hub does not keep; the error that wraps it
// says why.
var ErrImage = errorx.NewWithCode(errorx.KindInvalidArgument, "document.image",
	fmt.Sprintf("an image of a canvas is a png, jpeg, gif or webp of at most %d MiB", MaxImageBytes>>20), map[string]string{"mib": strconv.Itoa(MaxImageBytes >> 20)})

// Image is the bytes of one image of a canvas, named by the fileId of the
// elements that show it.
type Image struct {
	Document  string    `json:"document"`
	ID        string    `json:"id"`
	Mime      string    `json:"mime"`
	Data      []byte    `json:"data"`
	CreatedAt time.Time `json:"createdAt"`
}

// checkImage says why i is not an image a canvas keeps.
func checkImage(i Image) error {
	if !imageID.MatchString(i.ID) {
		return errorx.WrapWithCode(ErrImage, "document.image_id", "the id is 1 to 64 letters, digits, - or _", nil)
	}
	if !slices.Contains(ImageMimes, i.Mime) {
		return errorx.WrapWithCode(ErrImage, "document.image_mime", fmt.Sprintf("%q is not one of %v", i.Mime, ImageMimes), nil)
	}
	if len(i.Data) == 0 || len(i.Data) > MaxImageBytes {
		return errorx.WrapWithCode(ErrImage, "document.image_size", fmt.Sprintf("it is %d bytes", len(i.Data)), map[string]string{"mib": strconv.Itoa(MaxImageBytes >> 20)})
	}
	if sniffed := http.DetectContentType(i.Data); sniffed != i.Mime {
		return errorx.WrapWithCode(ErrImage, "document.image_mismatch", fmt.Sprintf("the bytes are %s, not %s", sniffed, i.Mime), nil)
	}
	return nil
}

// PutImage keeps an image of the canvas document id as editor, who
// edits it, over one of the same id. The images no element names and
// that are over an hour old are forgotten with it.
func (s *service) PutImage(ctx context.Context, editor, id string, i Image) error {
	i.Document = id
	if err := checkImage(i); err != nil {
		return err
	}
	if err := s.mayEdit(ctx, editor, id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if d.Format != FormatCanvas {
		return errorx.WrapWithCode(ErrImage, "document.image_not_canvas", "the document is not a canvas", nil)
	}
	named := map[string]bool{}
	if pages, err := ParseCanvas(d.Content); err == nil {
		for _, p := range pages {
			for _, e := range p.Elements {
				named[e.FileID] = true
			}
		}
	}
	now := s.now()
	i.CreatedAt = now
	return s.repository.PutImage(ctx, i, ImageLimits{
		Count: MaxCanvasImages, Bytes: MaxCanvasImageBytes,
		Keep: func(other Image) bool { return named[other.ID] || now.Sub(other.CreatedAt) < unusedImageAge },
	})
}

// Images answers the images of the canvas document id.
func (s *service) Images(ctx context.Context, id string) ([]Image, error) {
	return s.repository.Images(ctx, id)
}

// ImageLimits is what a canvas's images are kept within and which of
// them stay when one is put.
type ImageLimits struct {
	Count, Bytes int
	Keep         func(Image) bool
}
