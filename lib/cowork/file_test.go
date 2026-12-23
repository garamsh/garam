package cowork_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/lib/cowork"
)

func TestFileType_TellsASignedFileByItsBytesWhateverItIsCalled(t *testing.T) {
	for want, head := range map[cowork.MediaType]string{
		cowork.MediaPNG:  "\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR",
		cowork.MediaJPEG: "\xff\xd8\xff\xe0\x00\x10JFIF",
		cowork.MediaGIF:  "GIF89a\x01\x00",
		cowork.MediaWebP: "RIFF\x24\x00\x00\x00WEBPVP8 ",
		cowork.MediaPDF:  "%PDF-1.7\n",
		cowork.MediaMP4:  "\x00\x00\x00\x18ftypisom\x00\x00\x02\x00",
		cowork.MediaWebM: "\x1a\x45\xdf\xa3\x9f\x42\x86\x81\x01\x42\x82\x84webm",
		cowork.MediaMP3:  "ID3\x04\x00\x00\x00\x00\x00\x23",
		cowork.MediaOgg:  "OggS\x00\x02\x00\x00",
		cowork.MediaWAV:  "RIFF\x24\x00\x00\x00WAVEfmt ",
	} {
		assert.Equal(t, want, cowork.FileType("page.html", []byte(head)), "%q", head)
	}
	assert.Equal(t, cowork.MediaMP3, cowork.FileType("a", []byte("\xff\xfb\x90\x64")), "an MP3 without a tag")
}

func TestFileType_TellsAWebMAsGStreamerWritesIt(t *testing.T) {
	head := "\x1a\x45\xdf\xa3\x01\x00\x00\x00\x00\x00\x00\x10\x42\x82\x85webm\x00"

	assert.Equal(t, cowork.MediaWebM, cowork.FileType("clip", []byte(head)))
}

func TestFileType_PicksATextFormatByName(t *testing.T) {
	for name, want := range map[string]cowork.MediaType{
		"a.html":     cowork.MediaHTML,
		"a.HTM":      cowork.MediaHTML,
		"a.svg":      cowork.MediaSVG,
		"a.md":       cowork.MediaMarkdown,
		"a.markdown": cowork.MediaMarkdown,
		"a.csv":      cowork.MediaCSV,
		"a.go":       cowork.MediaText,
		"README":     cowork.MediaText,
		// A picture's name makes no picture of text.
		"photo.png": cowork.MediaText,
	} {
		assert.Equal(t, want, cowork.FileType(name, []byte("<p>안녕\t</p>\r\n")), name)
	}
	assert.Equal(t, cowork.MediaCSV, cowork.FileType("empty.csv", nil))
}

func TestFileType_TakesNeitherAProgramNorOtherBytesForText(t *testing.T) {
	for name, head := range map[string]string{
		"ELF":           "\x7fELF\x02\x01\x01\x00\x00\x00",
		"PE":            "MZ\x90\x00\x03\x00\x00\x00",
		"Mach-O":        "\xcf\xfa\xed\xfe\x07\x00\x00\x01",
		"Mach-O fat":    "\xca\xfe\xba\xbe\x00\x00\x00\x02",
		"zip":           "PK\x03\x04\x14\x00\x00\x00",
		"HEIC":          "\x00\x00\x00\x18ftypheic\x00\x00\x00\x00",
		"Matroska":      "\x1a\x45\xdf\xa3\x9f\x42\x82\x88matroska",
		"not UTF-8":     "caf\xe9",
		"cut character": "a\xec\x95",
	} {
		assert.Equal(t, cowork.MediaBinary, cowork.FileType("run.html", []byte(head)), name)
	}
}

func TestFileType_AllowsAFullFirstPieceToEndInsideACharacter(t *testing.T) {
	// "안" is three bytes, so the piece's last two are its start.
	first := strings.Repeat("a", cowork.PieceSize-2) + "\xec\x95"

	assert.Equal(t, cowork.MediaHTML, cowork.FileType("a.html", []byte(first)))
	assert.Equal(t, cowork.MediaBinary, cowork.FileType("a.html", []byte(first[1:])),
		"the same end in a whole file is not text")
}

func TestRunsCode_IsOnlyWhatABrowserRuns(t *testing.T) {
	assert.True(t, cowork.MediaHTML.RunsCode())
	assert.True(t, cowork.MediaSVG.RunsCode())
	for _, t2 := range []cowork.MediaType{cowork.MediaPDF, cowork.MediaPNG, cowork.MediaText, cowork.MediaBinary} {
		assert.False(t, t2.RunsCode(), t2)
	}
}
