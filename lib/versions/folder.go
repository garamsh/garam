package versions

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ProtonMail/go-crypto/openpgp"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrFolder is a folder that does not hold what its `update.json` lists.
var ErrFolder = errorx.New(errorx.KindDataLoss, "the version's folder is not what its update.json lists")

// Coming begins the name of the folder a version is downloaded into. No
// version's name begins so.
const Coming = ".new-"

// maxManifest bounds what is read of an `update.json` or its signature.
const maxManifest = 1 << 20

// ReadManifest reads the `update.json` of a folder, whoever wrote it.
func ReadManifest(dir string) (Manifest, error) {
	raw, err := readSmall(filepath.Join(dir, ManifestName))
	if err != nil {
		return Manifest{}, err
	}
	return ParseManifest(raw)
}

// CheckFolder holds dir, the folder of version, to its signature and to
// every file listed: a folder that holds one more, one less, a link or a
// changed byte is refused.
func CheckFolder(dir, version string, keys openpgp.EntityList) (Manifest, error) {
	raw, err := readSmall(filepath.Join(dir, ManifestName))
	if err != nil {
		return Manifest{}, err
	}
	signatures, err := readSmall(filepath.Join(dir, SignatureName))
	if err != nil {
		return Manifest{}, err
	}
	if err := CheckSigned(raw, signatures, keys); err != nil {
		return Manifest{}, err
	}
	m, err := ParseManifest(raw)
	if err != nil {
		return Manifest{}, err
	}
	if m.Version != version {
		return Manifest{}, fmt.Errorf("%w: it is of %s", ErrFolder, m.Version)
	}
	if err := checkFiles(dir, m.Files); err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	return m, nil
}

func checkFiles(dir string, files []File) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	listed := map[string]bool{ManifestName: true, SignatureName: true}
	for _, f := range files {
		listed[f.Path] = true
	}
	for _, e := range entries {
		if !listed[e.Name()] {
			return fmt.Errorf("it holds %s", e.Name())
		}
	}
	found := make(chan error, len(files))
	for _, f := range files {
		go func() { found <- checkFile(filepath.Join(dir, f.Path), f) }()
	}
	var all []error
	for range files {
		all = append(all, <-found)
	}
	return errors.Join(all...)
}

func checkFile(path string, want File) error {
	f, info, err := openRegular(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if info.Size() != want.Size {
		return fmt.Errorf("%s has %d bytes", want.Path, info.Size())
	}
	if mode := fmt.Sprintf("%04o", info.Mode().Perm()); mode != want.Mode {
		return fmt.Errorf("%s has mode %s", want.Path, mode)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want.SHA256 {
		return fmt.Errorf("%s has another SHA-256", want.Path)
	}
	return nil
}

func readSmall(path string) ([]byte, error) {
	f, _, err := openRegular(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxManifest+1))
	if err == nil && len(raw) > maxManifest {
		err = fmt.Errorf("%s is too long", filepath.Base(path))
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFolder, err)
	}
	return raw, nil
}

// openRegular opens a regular file and follows no link.
func openRegular(path string) (*os.File, os.FileInfo, error) {
	named, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !named.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s is no regular file", filepath.Base(path))
	}
	f, err := os.Open(path) //nolint:gosec // the caller names a version's folder
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err == nil && !os.SameFile(named, info) {
		err = fmt.Errorf("%s was replaced", filepath.Base(path))
	}
	if err != nil {
		return nil, nil, errors.Join(err, f.Close())
	}
	return f, info, nil
}
