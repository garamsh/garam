package wsl

import (
	"archive/tar"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The mark, which is root's in the distribution (ADR-0477, §Hard to change
// after release). An app released later reads it as this one writes it.
const (
	markFolder  = "etc/garam"
	markFile    = markFolder + "/mark.json"
	markProduct = "garam-linux"
	markForm    = 1
	// wholeFile is the last file of an import, without which a distribution
	// was not imported to the end.
	wholeFile = markFolder + "/whole"
	wholeSaid = "whole"
)

// mark says who made a distribution.
type mark struct {
	Product string `json:"product"`
	Form    int    `json:"form"`
	// Build is "release" or "development".
	Build string `json:"build"`
	// Setup is an identity of this PC's setup.
	Setup string `json:"setup"`
}

var setupForm = regexp.MustCompile(`^[0-9a-f]{32}$`)

// setupFile holds the identity of the setup, in the folder of the disks.
const setupFile = "setup"

// setup is the identity of this PC's setup, which is drawn where folder
// holds none.
func setup(folder string) (string, error) {
	file := filepath.Join(folder, setupFile)
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		b, err = drawSetup(folder, file)
	}
	if err != nil {
		return "", fmt.Errorf("read the setup's identity: %w", err)
	}
	if id := string(b); setupForm.MatchString(id) {
		return id, nil
	}
	return "", fmt.Errorf("%s holds no identity of a setup", file)
}

// drawSetup writes a new identity to file, whole, and leaves one that is
// there by then.
func drawSetup(folder, file string) (_ []byte, err error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	temp, err := os.CreateTemp(folder, setupFile+"-*")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.Remove(temp.Name())) }()
	_, err = temp.WriteString(hex.EncodeToString(random[:]))
	if err = errors.Join(err, temp.Sync(), temp.Close()); err != nil {
		return nil, err
	}
	if err := os.Link(temp.Name(), file); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return os.ReadFile(file)
}

// errMarked is a system that holds a mark of its own.
var errMarked = errors.New("the system holds a mark already")

// marked is the tar system with m as its first files, so that no part of a
// distribution is ever there without it. The reader has to be read to its
// end or closed.
func marked(system io.Reader, m mark) (io.ReadCloser, error) {
	body, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	r, w := io.Pipe()
	go func() { w.CloseWithError(writeMarked(w, system, body)) }()
	return r, nil
}

func writeMarked(w io.Writer, system io.Reader, body []byte) error {
	out := tar.NewWriter(w)
	epoch := time.Unix(0, 0)
	for _, h := range []*tar.Header{
		{Typeflag: tar.TypeDir, Name: "./etc/", Mode: 0o755, ModTime: epoch},
		{Typeflag: tar.TypeDir, Name: "./" + markFolder + "/", Mode: 0o755, ModTime: epoch},
		{Typeflag: tar.TypeReg, Name: "./" + markFile, Mode: 0o644, ModTime: epoch, Size: int64(len(body))},
	} {
		if err := out.WriteHeader(h); err != nil {
			return err
		}
	}
	if _, err := out.Write(body); err != nil {
		return err
	}
	in := tar.NewReader(system)
	for {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			last := &tar.Header{Typeflag: tar.TypeReg, Name: "./" + wholeFile, Mode: 0o644, ModTime: epoch, Size: int64(len(wholeSaid))}
			if err := out.WriteHeader(last); err != nil {
				return err
			}
			if _, err := io.WriteString(out, wholeSaid); err != nil {
				return err
			}
			return out.Close()
		}
		if err != nil {
			return fmt.Errorf("read the system: %w", err)
		}
		if inMarkFolder(h.Name) || (h.Typeflag == tar.TypeLink && inMarkFolder(h.Linkname)) {
			return fmt.Errorf("%w: %s", errMarked, h.Name)
		}
		h.Format = tar.FormatPAX
		if err := out.WriteHeader(h); err != nil {
			return fmt.Errorf("pass %s on: %w", h.Name, err)
		}
		if _, err := io.Copy(out, in); err != nil {
			return fmt.Errorf("pass %s on: %w", h.Name, err)
		}
	}
}

func inMarkFolder(name string) bool {
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	return name == markFolder || strings.HasPrefix(name, markFolder+"/")
}
