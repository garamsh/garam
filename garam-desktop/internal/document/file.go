package document

import (
	"context"
	"io"
	"strconv"

	"github.com/garamsh/garam/lib/errorx"
)

// The files of a page as the page's FilePort reads and sends them
// (ADR-0387), in both spaces.

// MaxUploadBytes is the most one file of the person's own space holds.
const MaxUploadBytes = 500 << 20

// CoworkFile is what a page's file is.
type CoworkFile struct {
	Page    string `json:"page"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Size    int64  `json:"size"`
	Version int    `json:"version"`
}

// CoworkFileRoom is the room for files, in bytes.
type CoworkFileRoom struct {
	// Usable is false where no file can be kept at all.
	Usable    bool  `json:"usable"`
	FileLimit int64 `json:"fileLimit"`
	Left      int64 `json:"left"`
	// Returning is what deleted files still take and will give back, and
	// ReturnsAt, in milliseconds since 1970, when the first of it does.
	Returning int64 `json:"returning"`
	ReturnsAt int64 `json:"returnsAt,omitempty"`
}

// CoworkUploadStart is a file about to be sent: a new page under
// Parent, or the next version of the file of Page, written over
// Version.
type CoworkUploadStart struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Parent  string `json:"parent"`
	Page    string `json:"page"`
	Version int    `json:"version"`
}

// CoworkUpload is a file on its way in.
type CoworkUpload struct {
	ID       string `json:"id"`
	Size     int64  `json:"size"`
	PartSize int    `json:"partSize"`
	// Parts are the numbers of the parts kept, from 0.
	Parts []int `json:"parts"`
}

// The refusals of a file. Their codes are the platform's.
var (
	ErrUnknownUpload = errorx.NewWithCode(errorx.KindNotFound, "cowork.upload_unknown",
		"no such upload: it is over, or nothing was sent to it for a day", nil)
	ErrUploadIncomplete = errorx.NewWithCode(errorx.KindFailedPrecondition, "cowork.upload_incomplete",
		"parts of the file have not arrived", nil)
)

// ErrUploadSize refuses a file over limit bytes.
func ErrUploadSize(limit int64) error {
	return errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.file_size",
		"the file is larger than a file may be",
		map[string]string{"limit": strconv.FormatInt(limit, 10), "mib": strconv.FormatInt(limit>>20, 10)})
}

// ErrFilesFull refuses a file with no room: left is the bytes free.
func ErrFilesFull(left int64) error {
	return errorx.NewWithCode(errorx.KindResourceExhausted, "cowork.files_full",
		"there is no room left for the file", map[string]string{"left": strconv.FormatInt(left, 10)})
}

// FileContent is one version of a page's file, read where it is kept.
type FileContent struct {
	File CoworkFile
	// Tag changes with the bytes.
	Tag string
	// Open reads it, and answers an error of the not-found, permission or
	// locked kind once the file is not to be read any more.
	Open func(context.Context) (io.ReadSeekCloser, error)
}
