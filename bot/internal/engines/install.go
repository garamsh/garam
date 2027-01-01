package engines

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"

	"github.com/garamsh/garam/bot/pkg/pinfetch"
)

// interruptible reads until ctx ends, so that unpacking stops with it.
type interruptible struct {
	ctx  context.Context //nolint:containedctx // lives for one copy
	from io.Reader
}

func (r interruptible) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.from.Read(p)
}

// fetch downloads p into a file of dir and unpacks it into staging. told
// is given the bytes of p fetched so far.
func fetch(ctx context.Context, client *http.Client, dir, staging string, p Piece, told func(int64)) error {
	digest, err := pinfetch.ParseDigest(p.Digest)
	if err != nil {
		return err
	}
	download, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(download.Name()) }()
	defer func() { _ = download.Close() }()
	if err := pinfetch.Download(ctx, client, p.URL, download, p.Size, digest, told); err != nil {
		return err
	}
	if info, err := download.Stat(); err != nil {
		return err
	} else if info.Size() != p.Size {
		return fmt.Errorf("%w: it is %d bytes, not %d", pinfetch.ErrUnverified, info.Size(), p.Size)
	}
	if _, err := download.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return unpack(ctx, download, staging, p)
}

// unpack puts the file of p that source holds into staging.
func unpack(ctx context.Context, source io.Reader, staging string, p Piece) error {
	destination := filepath.Join(staging, filepath.FromSlash(p.To))
	switch p.Unpack {
	case UnpackFile:
		return pinfetch.Write(destination, 0o600, interruptible{ctx, source}, p.Size)
	case UnpackZstd:
		return decompress(ctx, source, destination, p)
	case UnpackTarGz:
		return extract(ctx, source, staging, p)
	}
	return fmt.Errorf("unknown unpack %q", p.Unpack)
}

func decompress(ctx context.Context, source io.Reader, destination string, p Piece) error {
	want, err := pinfetch.ParseDigest(p.UnpackedDigest)
	if err != nil {
		return err
	}
	reader, err := zstd.NewReader(source)
	if err != nil {
		return fmt.Errorf("%w: %w", pinfetch.ErrUnverified, err)
	}
	defer reader.Close()
	sum := want.New()
	if err := pinfetch.Write(destination, 0o600, io.TeeReader(interruptible{ctx, reader}, sum), p.UnpackedSize); err != nil {
		return err
	}
	return want.Check(sum)
}

// extract takes p.From out of the archive. A name anywhere in it that
// leaves its folder refuses the archive, and so does a link or a special
// file among what is taken.
func extract(ctx context.Context, source io.Reader, staging string, p Piece) error {
	compressed, err := gzip.NewReader(source)
	if err != nil {
		return fmt.Errorf("%w: %w", pinfetch.ErrUnverified, err)
	}
	archive := tar.NewReader(interruptible{ctx, compressed})
	var total int64
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %w", pinfetch.ErrUnverified, err)
		}
		if strings.TrimSuffix(header.Name, "/") == "." {
			continue
		}
		name, err := pinfetch.Inside(header.Name)
		if err != nil {
			return err
		}
		rest, taken := under(name, p.From)
		if !taken || header.Typeflag == tar.TypeDir {
			continue
		}
		if header.Typeflag != tar.TypeReg {
			return fmt.Errorf("%w: %q is a link or a special file", pinfetch.ErrUnverified, header.Name)
		}
		total += header.Size
		if header.Size < 0 || total > p.UnpackedSize {
			return fmt.Errorf("%w: it unpacks to more than %d bytes", pinfetch.ErrUnverified, p.UnpackedSize)
		}
		mode := os.FileMode(0o600)
		if header.FileInfo().Mode()&0o100 != 0 {
			mode = 0o700
		}
		destination := filepath.Join(staging, filepath.FromSlash(p.To), filepath.FromSlash(rest))
		if err := pinfetch.Write(destination, mode, archive, header.Size); err != nil {
			return err
		}
	}
	if total != p.UnpackedSize {
		return fmt.Errorf("%w: it unpacks to %d bytes, not %d", pinfetch.ErrUnverified, total, p.UnpackedSize)
	}
	return nil
}

// under answers where name is below from: nothing for from itself, and
// for a from that ends in a slash the path inside that folder.
func under(name, from string) (rest string, ok bool) {
	if strings.HasSuffix(from, "/") {
		return strings.CutPrefix(name, from)
	}
	return "", name == from
}
