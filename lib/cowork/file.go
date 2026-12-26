package cowork

import (
	"bytes"
	"encoding/binary"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// MediaType is what a file is, as the keeper of its bytes checked it
// (ADR-0387 decision 4).
type MediaType string

// The types [FileType] tells apart.
const (
	MediaPNG      MediaType = "image/png"
	MediaJPEG     MediaType = "image/jpeg"
	MediaGIF      MediaType = "image/gif"
	MediaWebP     MediaType = "image/webp"
	MediaPDF      MediaType = "application/pdf"
	MediaMP4      MediaType = "video/mp4"
	MediaWebM     MediaType = "video/webm"
	MediaMP3      MediaType = "audio/mpeg"
	MediaOgg      MediaType = "audio/ogg"
	MediaWAV      MediaType = "audio/wav"
	MediaHTML     MediaType = "text/html"
	MediaSVG      MediaType = "image/svg+xml"
	MediaMarkdown MediaType = "text/markdown"
	MediaCSV      MediaType = "text/csv"
	MediaText     MediaType = "text/plain"
	MediaBinary   MediaType = "application/octet-stream"
)

// RunsCode reports whether a browser opening a file of the type runs
// what it holds, so it is shown only in isolation.
func (t MediaType) RunsCode() bool { return t == MediaHTML || t == MediaSVG }

// FileType is the type of a file named name whose first piece is first:
// all of the file, or its first [PieceSize] bytes. A type with a
// signature is told by the bytes alone. UTF-8 text has none, so the
// name picks among the text formats. Anything else, a program among
// it, is [MediaBinary].
func FileType(name string, first []byte) MediaType {
	if t, ok := signed(first); ok {
		return t
	}
	if !isText(first) {
		return MediaBinary
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm":
		return MediaHTML
	case ".svg":
		return MediaSVG
	case ".md", ".markdown":
		return MediaMarkdown
	case ".csv":
		return MediaCSV
	default:
		return MediaText
	}
}

// signed is the type whose signature b starts with.
func signed(b []byte) (MediaType, bool) {
	has := func(at int, s string) bool {
		return len(b) >= at+len(s) && string(b[at:at+len(s)]) == s
	}
	switch {
	case has(0, "\x89PNG\r\n\x1a\n"):
		return MediaPNG, true
	case has(0, "\xff\xd8\xff"):
		return MediaJPEG, true
	case has(0, "GIF87a"), has(0, "GIF89a"):
		return MediaGIF, true
	case has(0, "RIFF") && has(8, "WEBP"):
		return MediaWebP, true
	case has(0, "RIFF") && has(8, "WAVE"):
		return MediaWAV, true
	case has(0, "%PDF-"):
		return MediaPDF, true
	case has(4, "ftyp") && isMP4Brand(b):
		return MediaMP4, true
	// An EBML file is WebM only where its DocType says so; Matroska
	// shares the signature.
	case has(0, "\x1a\x45\xdf\xa3") && isWebM(b[:min(len(b), 64)]):
		return MediaWebM, true
	case has(0, "OggS\x00"):
		return MediaOgg, true
	case isMP3(b):
		return MediaMP3, true
	}
	return "", false
}

// mp4Brands are the major brands of an MP4. HEIC and AVIF pictures use
// the same box with brands of their own.
var mp4Brands = []string{
	"isom", "iso2", "iso4", "iso5", "iso6", "mp41", "mp42",
	"avc1", "M4V ", "M4A ", "M4B ", "dash",
}

func isMP4Brand(b []byte) bool {
	return len(b) >= 12 && slices.Contains(mp4Brands, string(b[8:12]))
}

// isMP3 reports an ID3v2 tag or the header of an MPEG layer III frame.
func isMP3(b []byte) bool {
	if len(b) >= 10 && string(b[:3]) == "ID3" {
		return b[3] >= 2 && b[3] <= 4 && binary.BigEndian.Uint32(b[6:10])&0x80808080 == 0
	}
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return false
	}
	version, layer := b[1]>>3&3, b[1]>>1&3
	bitrate, rate := b[2]>>4, b[2]>>2&3
	return version != 1 && layer == 1 && bitrate != 15 && rate != 3
}

// isText reports UTF-8 with no control byte a text file does not hold.
// A first piece that is full may end inside a character.
func isText(b []byte) bool {
	if len(b) >= PieceSize {
		for i := len(b) - 1; i >= len(b)-utf8.UTFMax; i-- {
			if utf8.RuneStart(b[i]) {
				if !utf8.FullRune(b[i:]) {
					b = b[:i]
				}
				break
			}
		}
	}
	if !utf8.Valid(b) {
		return false
	}
	return !slices.ContainsFunc(b, func(c byte) bool {
		// Tab, line feed, form feed, carriage return and the escape
		// of a coloured log are text.
		return c == 0x7f || c < 0x20 && c != '\t' && c != '\n' && c != '\f' && c != '\r' && c != 0x1b
	})
}

// isWebM finds the DocType "webm" in an EBML header. GStreamer writes
// it with the NUL that ends a C string, which EBML lets a string carry.
func isWebM(head []byte) bool {
	return bytes.Contains(head, []byte("\x42\x82\x84webm")) ||
		bytes.Contains(head, []byte("\x42\x82\x85webm\x00"))
}
