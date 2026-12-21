package browserpin

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func zipOf(t *testing.T, size int) ([]byte, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	header := &zip.FileHeader{Name: Binary, Method: zip.Deflate}
	header.SetMode(0o755)
	file, err := writer.CreateHeader(header)
	require.NoError(t, err)
	_, err = file.Write(bytes.Repeat([]byte{'a'}, size))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	digest := sha256.Sum256(buffer.Bytes())
	return buffer.Bytes(), hex.EncodeToString(digest[:])
}

func serve(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(data) }))
	t.Cleanup(server.Close)
	return server
}

func TestInstall_RefusesADownloadLargerThanMaxZip(t *testing.T) {
	data, digest := zipOf(t, 100)
	server := serve(t, data)
	pin := Pin{Version: "1.2.3.4", SHA256: digest}
	dir := t.TempDir()

	old := maxZip
	maxZip = int64(len(data)) - 1
	defer func() { maxZip = old }()
	err := Install(t.Context(), server.Client(), server.URL, dir, pin)
	assert.ErrorContains(t, err, "larger than")
	assert.NoFileExists(t, BinaryPath(dir, pin.Version))

	maxZip = int64(len(data))
	assert.NoError(t, Install(t.Context(), server.Client(), server.URL, dir, pin), "the control: at the limit it is taken")
}

func TestInstall_RefusesABuildThatUnpacksBeyondMaxUnpacked(t *testing.T) {
	data, digest := zipOf(t, 4096)
	server := serve(t, data)
	pin := Pin{Version: "1.2.3.4", SHA256: digest}
	dir := t.TempDir()

	old := maxUnpacked
	maxUnpacked = 4095
	defer func() { maxUnpacked = old }()
	err := Install(t.Context(), server.Client(), server.URL, dir, pin)
	assert.ErrorContains(t, err, "unpacks to more than")
	assert.NoFileExists(t, BinaryPath(dir, pin.Version))

	maxUnpacked = 4096
	assert.NoError(t, Install(t.Context(), server.Client(), server.URL, dir, pin), "the control: at the limit it is taken")
}
