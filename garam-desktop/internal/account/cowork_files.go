package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An organization's files are the platform's to keep (ADR-0387): the
// app carries their parts and ranges with the person's session.

// OrgFiles is the files of one organization's Cowork.
type OrgFiles struct {
	client *Client
	org    string
}

// OrgFiles answers the files of the organization org.
func (c *Client) OrgFiles(org string) *OrgFiles { return &OrgFiles{client: c, org: org} }

// fileRefusal is refusal, with the platform's code and numbers where
// the screens word them.
func fileRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var said refused
	if !errors.As(err, &said) {
		return err
	}
	// A server full of parts asks for one later with no reason of its own.
	if said.code == "" {
		if resp.Header.Get("Retry-After") == "" {
			return err
		}
		said.code = "cowork.pieces_held"
	}
	var e platformsdk.Error
	params := map[string]string{}
	// A body that is no problem gave no code to get here with.
	if json.Unmarshal(body, &e) == nil {
		for name, n := range map[string]*int64{"limit": e.Limit, "left": e.Left, "returning": e.Returning} {
			if n != nil {
				params[name] = strconv.FormatInt(*n, 10)
			}
		}
		// The words of a file over its limit say it in MiB.
		if e.Limit != nil {
			params["mib"] = strconv.FormatInt(*e.Limit>>20, 10)
		}
		if e.ReturnsAt != nil {
			params["returnsAt"] = strconv.FormatInt(e.ReturnsAt.UnixMilli(), 10)
		}
		if seconds, err := strconv.ParseInt(resp.Header.Get("Retry-After"), 10, 64); err == nil && seconds > 0 {
			params["retryAfter"] = strconv.FormatInt(seconds*1000, 10)
		}
	}
	return errorx.WrapWithCode(said, said.code, said.detail, params)
}

func unreached(err error) error {
	return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
}

// FileRoom reads the room the organization has for files.
func (f *OrgFiles) FileRoom(ctx context.Context) (document.CoworkFileRoom, error) {
	api, err := f.client.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkFileRoom{}, err
	}
	resp, err := api.GetCoworkUsageWithResponse(ctx, f.org)
	if err != nil {
		return document.CoworkFileRoom{}, unreached(err)
	}
	if resp.JSON200 == nil {
		return document.CoworkFileRoom{}, fileRefusal(resp.HTTPResponse, resp.Body)
	}
	files := resp.JSON200.Files
	if files == nil {
		return document.CoworkFileRoom{}, nil
	}
	room := document.CoworkFileRoom{
		Usable: files.Available, FileLimit: files.FileLimit, Returning: files.Returning,
		Left: max(0, files.Limit-files.Used-files.Reserved-files.Returning),
	}
	if files.ReturnsAt != nil {
		room.ReturnsAt = files.ReturnsAt.UnixMilli()
	}
	return room, nil
}

func orgFile(p platformsdk.CoworkPage) (document.CoworkFile, error) {
	if string(p.Kind) != string(cowork.PageKindFile) || p.File == nil {
		return document.CoworkFile{}, document.ErrNoFile
	}
	name := p.Title
	if p.File.Name != nil && *p.File.Name != "" {
		name = *p.File.Name
	}
	return document.CoworkFile{
		Page: p.Id, Name: name, Type: p.File.MediaType, Size: int64(p.File.Bytes), Version: p.Version,
	}, nil
}

func (f *OrgFiles) page(ctx context.Context, id string) (document.CoworkFile, error) {
	api, err := f.client.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkFile{}, err
	}
	resp, err := api.GetCoworkPageWithResponse(ctx, f.org, id)
	if err != nil {
		return document.CoworkFile{}, unreached(err)
	}
	if resp.JSON200 == nil {
		return document.CoworkFile{}, fileRefusal(resp.HTTPResponse, resp.Body)
	}
	return orgFile(*resp.JSON200)
}

// PageFile answers the file of the page id as it stands: ErrNoFile
// where it holds none.
func (f *OrgFiles) PageFile(ctx context.Context, id string) (document.FileContent, error) {
	file, err := f.page(ctx, id)
	if err != nil {
		return document.FileContent{}, err
	}
	return document.FileContent{
		File: file,
		Tag:  fmt.Sprintf("%s-%d", file.Page, file.Version),
		Open: func(ctx context.Context) (io.ReadSeekCloser, error) {
			// Asked at each opening, so that access lost ends it.
			if _, err := f.page(ctx, id); err != nil {
				return nil, err
			}
			return &ranged{ctx: ctx, files: f, file: file}, nil
		},
	}, nil
}

// ranged reads one version of a file a range at a time, holding one of
// them.
type ranged struct {
	// ctx is the request the file was opened for, which io.Reader has
	// no place for.
	ctx   context.Context
	files *OrgFiles
	file  document.CoworkFile
	at    int64
	// held is the bytes from from.
	from int64
	held []byte
}

// Seek implements [io.Seeker].
func (r *ranged) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += r.at
	case io.SeekEnd:
		offset += r.file.Size
	}
	if offset < 0 {
		return 0, errorx.New(errorx.KindInvalidArgument, "a position before the file")
	}
	r.at = offset
	return r.at, nil
}

// Read implements [io.Reader].
func (r *ranged) Read(p []byte) (int, error) {
	if r.at >= r.file.Size {
		return 0, io.EOF
	}
	if r.at < r.from || r.at >= r.from+int64(len(r.held)) {
		from := r.at - r.at%cowork.PieceSize
		held, err := r.fetch(from, min(from+cowork.PieceSize, r.file.Size)-from)
		if err != nil {
			return 0, err
		}
		r.from, r.held = from, held
	}
	n := copy(p, r.held[r.at-r.from:])
	r.at += int64(n)
	return n, nil
}

func (r *ranged) fetch(from, length int64) ([]byte, error) {
	api, err := r.files.client.session.SignedIn(r.ctx)
	if err != nil {
		return nil, err
	}
	span := fmt.Sprintf("bytes=%d-%d", from, from+length-1)
	resp, err := api.GetCoworkFile(r.ctx, r.files.org, r.file.Page,
		&platformsdk.GetCoworkFileParams{Version: &r.file.Version, Range: &span})
	if err != nil {
		return nil, unreached(err)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, length+1))
	if err = errors.Join(err, resp.Body.Close()); err != nil {
		return nil, unreached(err)
	}
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return nil, fileRefusal(resp, data)
	}
	// Another length is a range that was not answered as asked.
	if int64(len(data)) != length {
		return nil, errorx.New(errorx.KindUnavailable, "the file was not answered as asked")
	}
	return data, nil
}

// Close implements [io.Closer].
func (r *ranged) Close() error { return nil }

func orgUpload(u platformsdk.CoworkUpload) document.CoworkUpload {
	parts := u.Parts
	if parts == nil {
		parts = []int{}
	}
	return document.CoworkUpload{ID: u.Id, Size: u.Size, PartSize: u.PartSize, Parts: parts}
}

// StartUpload begins an upload to the organization.
func (f *OrgFiles) StartUpload(ctx context.Context, start document.CoworkUploadStart) (document.CoworkUpload, error) {
	api, err := f.client.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkUpload{}, err
	}
	draft := platformsdk.CoworkUploadDraft{Name: start.Name, Size: start.Size}
	if start.Page == "" {
		draft.Parent = optional(start.Parent)
	} else {
		draft.Page, draft.Version = &start.Page, &start.Version
	}
	resp, err := api.StartCoworkUploadWithResponse(ctx, f.org, draft)
	if err != nil {
		return document.CoworkUpload{}, unreached(err)
	}
	if resp.JSON201 == nil {
		return document.CoworkUpload{}, fileRefusal(resp.HTTPResponse, resp.Body)
	}
	return orgUpload(*resp.JSON201), nil
}

// GetUpload reads an upload and the parts kept of it.
func (f *OrgFiles) GetUpload(ctx context.Context, id string) (document.CoworkUpload, error) {
	api, err := f.client.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkUpload{}, err
	}
	resp, err := api.GetCoworkUploadWithResponse(ctx, f.org, id)
	if err != nil {
		return document.CoworkUpload{}, unreached(err)
	}
	if resp.JSON200 == nil {
		return document.CoworkUpload{}, fileRefusal(resp.HTTPResponse, resp.Body)
	}
	return orgUpload(*resp.JSON200), nil
}

// PutPart sends part n of the upload id on. r holds one part at most.
func (f *OrgFiles) PutPart(ctx context.Context, id string, n int, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return errorx.Wrap(err, "read the part", errorx.KindInvalidArgument)
	}
	api, err := f.client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.PutCoworkUploadPartWithBodyWithResponse(ctx, f.org, id, n,
		"application/octet-stream", bytes.NewReader(data))
	if err != nil {
		return unreached(err)
	}
	if resp.HTTPResponse.StatusCode >= http.StatusMultipleChoices {
		return fileRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// CancelUpload gives an upload up.
func (f *OrgFiles) CancelUpload(ctx context.Context, id string) error {
	api, err := f.client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.CancelCoworkUploadWithResponse(ctx, f.org, id)
	if err != nil {
		return unreached(err)
	}
	if resp.HTTPResponse.StatusCode >= http.StatusMultipleChoices {
		return fileRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// FinishUpload makes the page or its version. The platform names the
// editor from the session.
func (f *OrgFiles) FinishUpload(ctx context.Context, _, id string) (document.CoworkFile, error) {
	api, err := f.client.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkFile{}, err
	}
	resp, err := api.FinishCoworkUploadWithResponse(ctx, f.org, id)
	if err != nil {
		return document.CoworkFile{}, unreached(err)
	}
	if resp.JSON200 == nil {
		return document.CoworkFile{}, fileRefusal(resp.HTTPResponse, resp.Body)
	}
	return orgFile(*resp.JSON200)
}
