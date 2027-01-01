package engines

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// Each way of unpacking stops when its context has ended.
func TestUnpackStopsWhenCancelled(t *testing.T) {
	encoder, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	digest := "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	for name, tc := range map[string]struct {
		source []byte
		piece  Piece
	}{
		"a file kept as it is": {[]byte("tool"), Piece{Unpack: UnpackFile, To: "a", Size: 4}},
		"zstd":                 {encoder.EncodeAll([]byte("tool"), nil), Piece{Unpack: UnpackZstd, To: "a", UnpackedSize: 4, UnpackedDigest: digest}},
		"an archive":           {[]byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 0xff, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0}, Piece{Unpack: UnpackTarGz, From: "a", To: "a", UnpackedSize: 4}},
	} {
		if err := unpack(ctx, bytes.NewReader(tc.source), t.TempDir(), tc.piece); !errors.Is(err, context.Canceled) {
			t.Errorf("%s = %v", name, err)
		}
	}
}
