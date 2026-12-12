package product

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"unicode/utf8"
)

// Organizations is where products belong. organization.Service is it,
// through the app.
type Organizations interface {
	// Current answers the organization the app works in, empty for this
	// PC only.
	Current(ctx context.Context) (string, error)
	// Joined answers the identifiers of the organizations this PC
	// joined.
	Joined(ctx context.Context) ([]string, error)
}

// imageTypes are the cover images kept, each with what its bytes start
// with. SVG is none: it carries script.
var imageTypes = map[string][][]byte{
	"image/png":  {[]byte("\x89PNG\r\n\x1a\n")},
	"image/jpeg": {{0xff, 0xd8, 0xff}},
	"image/gif":  {[]byte("GIF87a"), []byte("GIF89a")},
	"image/webp": {[]byte("RIFF")},
}

// valid answers p trimmed, or why it cannot be kept.
func (p Promotion) valid() (Promotion, error) {
	if !text(p.Title) || !text(p.Summary) || !text(p.Introduction) {
		return Promotion{}, ErrEncoding
	}
	p.Title = strings.TrimSpace(p.Title)
	p.Summary = strings.TrimSpace(p.Summary)
	p.Introduction = strings.TrimSpace(p.Introduction)
	if utf8.RuneCountInString(p.Title) > MaxNameRunes ||
		utf8.RuneCountInString(p.Summary) > MaxSummaryRunes ||
		len(p.Introduction) > MaxIntroductionBytes {
		return Promotion{}, ErrPromotion
	}
	if p.Image != "" {
		if err := checkImage(p.Image); err != nil {
			return Promotion{}, err
		}
	}
	return p, nil
}

// checkImage answers nil where url is a base64 data: URL of an image of
// a kept type whose bytes are that type's, and at most MaxImageBytes.
func checkImage(url string) error {
	rest, ok := strings.CutPrefix(url, "data:")
	if !ok {
		return ErrImage
	}
	head, body, ok := strings.Cut(rest, ",")
	if !ok {
		return ErrImage
	}
	kind, ok := strings.CutSuffix(head, ";base64")
	if !ok {
		return ErrImage
	}
	magics, ok := imageTypes[kind]
	if !ok || base64.StdEncoding.DecodedLen(len(body)) > MaxImageBytes+2 {
		return ErrImage
	}
	data, err := base64.StdEncoding.DecodeString(body)
	if err != nil || len(data) == 0 || len(data) > MaxImageBytes {
		return ErrImage
	}
	for _, magic := range magics {
		if bytes.HasPrefix(data, magic) {
			if kind == "image/webp" && !(len(data) >= 12 && string(data[8:12]) == "WEBP") {
				return ErrImage
			}
			return nil
		}
	}
	return ErrImage
}
