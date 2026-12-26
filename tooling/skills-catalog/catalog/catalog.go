// Package catalog is garam's list of public skills (ADR-0431 decision
// 6): a folder per skill under skills/catalog, read and held to the
// rules of a skill's text, and built into the one file that is
// published.
package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/garamsh/garam/lib/skilltext"
)

// Format is the format of the published file.
const Format = 1

// MaxBytes is the most bytes the published file holds.
const MaxBytes = 4 << 20

// The files of an entry's folder, which holds no other.
const (
	textFile    = "SKILL.md"
	entryFile   = "entry.yaml"
	licenseFile = "LICENSE.txt"
)

// readme is the one file beside the entries' folders.
const readme = "README.md"

var categories = []string{
	"docs", "mail", "calendar", "research", "support", "development", "design",
}

var (
	idForm     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	commitForm = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// Words is what garam writes of a skill, in both languages of the apps.
type Words struct {
	Ko string `json:"ko" yaml:"ko"`
	En string `json:"en" yaml:"en"`
}

// Source is where a skill's text is taken from.
type Source struct {
	Author     string `json:"author"`
	Repository string `json:"repository"`
	Path       string `json:"path"`
	Commit     string `json:"commit"`
}

// License is the licence a text is given on under, in full.
type License struct {
	SPDX string `json:"spdx"`
	Text string `json:"text"`
}

// Item is one skill of the published file.
type Item struct {
	ID         string   `json:"id"`
	Version    int      `json:"version"`
	Name       Words    `json:"name"`
	Summary    Words    `json:"summary"`
	Categories []string `json:"categories"`
	Body       string   `json:"body"`
	SHA256     string   `json:"sha256"`
	// Left counts the files of the source's folder that are not taken.
	Left    int     `json:"left"`
	Source  Source  `json:"source"`
	License License `json:"license"`
}

// entry is entry.yaml.
type entry struct {
	Version    int      `yaml:"version"`
	Name       Words    `yaml:"name"`
	Summary    Words    `yaml:"summary"`
	Categories []string `yaml:"categories"`
	Author     string   `yaml:"author"`
	Repository string   `yaml:"repository"`
	Path       string   `yaml:"path"`
	Commit     string   `yaml:"commit"`
	License    string   `yaml:"license"`
	Left       int      `yaml:"left"`
}

// Read answers the skills of the list in dir, in the order of their
// IDs, and refuses the whole list for one entry that is not as stated.
func Read(dir string) ([]Item, error) {
	found, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read the list: %w", err)
	}
	items := []Item{}
	for _, f := range found {
		if f.Name() == readme && f.Type().IsRegular() {
			continue
		}
		if !f.IsDir() || !idForm.MatchString(f.Name()) {
			return nil, fmt.Errorf("%s: the list holds a folder per skill, named in lower case", f.Name())
		}
		item, err := readEntry(filepath.Join(dir, f.Name()))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		item.ID = f.Name()
		items = append(items, item)
	}
	return items, nil
}

func readEntry(dir string) (Item, error) {
	held, err := os.ReadDir(dir)
	if err != nil {
		return Item{}, err
	}
	files := map[string][]byte{}
	for _, f := range held {
		// A link would publish a file from outside the list.
		if !f.Type().IsRegular() || !slices.Contains([]string{textFile, entryFile, licenseFile}, f.Name()) {
			return Item{}, fmt.Errorf("%s: an entry holds %s, %s and %s alone", f.Name(), textFile, entryFile, licenseFile)
		}
		if files[f.Name()], err = os.ReadFile(filepath.Join(dir, f.Name())); err != nil {
			return Item{}, err
		}
	}
	for _, name := range []string{textFile, entryFile, licenseFile} {
		if len(files[name]) == 0 {
			return Item{}, fmt.Errorf("%s is missing or empty", name)
		}
	}

	var e entry
	d := yaml.NewDecoder(bytes.NewReader(files[entryFile]))
	d.KnownFields(true)
	if err := d.Decode(&e); err != nil {
		return Item{}, fmt.Errorf("%s: %w", entryFile, err)
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return Item{}, fmt.Errorf("%s holds more than one document", entryFile)
	}
	if err := e.check(); err != nil {
		return Item{}, fmt.Errorf("%s: %w", entryFile, err)
	}

	text, err := skilltext.Parse(files[textFile])
	if err != nil {
		return Item{}, fmt.Errorf("%s: %w", textFile, err)
	}
	for _, shown := range []skilltext.Text{
		{Name: e.Name.Ko, Summary: e.Summary.Ko, Body: text.Body},
		{Name: e.Name.En, Summary: e.Summary.En, Body: text.Body},
	} {
		if err := skilltext.Check(shown); err != nil {
			return Item{}, err
		}
		if shown.Summary == "" {
			return Item{}, errors.New("a public skill says what it is for in both languages")
		}
	}

	return Item{
		Version: e.Version, Name: e.Name, Summary: e.Summary, Categories: e.Categories,
		Body: text.Body, SHA256: skilltext.Sum(text.Body), Left: e.Left,
		Source:  Source{Author: e.Author, Repository: e.Repository, Path: e.Path, Commit: e.Commit},
		License: License{SPDX: e.License, Text: string(files[licenseFile])},
	}, nil
}

func (e entry) check() error {
	switch {
	case e.Version < 1:
		return errors.New("version is 1 or more")
	case len(e.Categories) == 0:
		return errors.New("categories is empty")
	case e.Author == "" || e.Path == "" || e.License == "":
		return errors.New("author, path and license are set")
	case !strings.HasPrefix(e.Repository, "https://github.com/"):
		return errors.New("repository is an https://github.com/ address")
	case !commitForm.MatchString(e.Commit):
		return errors.New("commit is the 40 characters of one")
	case e.Left < 0:
		return errors.New("left is 0 or more")
	}
	for _, c := range e.Categories {
		if !slices.Contains(categories, c) {
			return fmt.Errorf("%q is no category: %s", c, strings.Join(categories, ", "))
		}
	}
	return nil
}

// Build answers the published file of the list in dir. The same list
// and sequence give the same bytes. An app takes no list of a lower
// sequence than the one it holds, so a later publication carries a
// higher one.
func Build(dir string, sequence int64) ([]byte, error) {
	if sequence < 1 {
		return nil, errors.New("the sequence is 1 or more")
	}
	items, err := Read(dir)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(struct {
		Format   int    `json:"format"`
		Sequence int64  `json:"sequence"`
		Items    []Item `json:"items"`
	}{Format, sequence, items}); err != nil {
		return nil, err
	}
	if out.Len() > MaxBytes {
		return nil, fmt.Errorf("the published file is %d bytes, over the %d an app reads", out.Len(), MaxBytes)
	}
	return out.Bytes(), nil
}

// Check holds the list in dir to the list in before, which is dir as it
// was: a skill whose text, source or licence differs carries a higher
// version, and no version goes down. A before that is not there is an
// empty list. An app shows a new version by the number alone.
func Check(dir, before string) error {
	now, err := Read(dir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(before); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	was, err := Read(before)
	if err != nil {
		return fmt.Errorf("the list as it was: %w", err)
	}
	old := map[string]Item{}
	for _, item := range was {
		old[item.ID] = item
	}
	for _, item := range now {
		prior, ok := old[item.ID]
		switch {
		case !ok:
		case item.Version < prior.Version:
			return fmt.Errorf("%s: version goes down, from %d to %d", item.ID, prior.Version, item.Version)
		case item.Version == prior.Version && !reflect.DeepEqual(given(item), given(prior)):
			return fmt.Errorf("%s: the text or its source changed and version is still %d", item.ID, item.Version)
		}
	}
	return nil
}

// given is what of an item a version stands for.
func given(i Item) Item {
	return Item{Body: i.Body, Left: i.Left, Source: i.Source, License: i.License}
}
