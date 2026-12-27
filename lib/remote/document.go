// Package remote is the format an owner's devices use to approve each
// other and to seal words for one another through garam (ADR-0447,
// ADR-0457, ADR-0459). It follows specs/remote-devices, whose test
// vectors it is held to, and does no input or output: the caller
// carries, stores and shows.
package remote

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// Version is the version of the format, the member v of a document.
const Version = 1

// MaxDocument is the most bytes of a document.
const MaxDocument = 16384

// maxInteger is the highest integer every JSON reader keeps exactly.
const maxInteger = 1<<53 - 1

// Bytes is binary data, base64url without padding in JSON.
type Bytes []byte

// MarshalText writes b as base64url.
func (b Bytes) MarshalText() ([]byte, error) {
	return base64.RawURLEncoding.AppendEncode(nil, b), nil
}

// UnmarshalText reads base64url and refuses every other writing of the
// same bytes.
func (b *Bytes) UnmarshalText(text []byte) error {
	out, err := base64.RawURLEncoding.AppendDecode(nil, text)
	if err != nil {
		return errorx.Wrap(err, "read base64url", errorx.KindInvalidArgument)
	}
	// The decoder passes over line breaks and unused bits.
	if again, _ := Bytes(out).MarshalText(); !bytes.Equal(again, text) {
		return ErrForm
	}
	*b = out
	return nil
}

// Hash is 32 bytes: a hash, a device's ID or a random value.
type Hash [32]byte

// MarshalText writes h as base64url.
func (h Hash) MarshalText() ([]byte, error) { return Bytes(h[:]).MarshalText() }

// UnmarshalText reads 32 bytes of base64url.
func (h *Hash) UnmarshalText(text []byte) error {
	var b Bytes
	if err := b.UnmarshalText(text); err != nil {
		return err
	}
	if len(b) != len(h) {
		return ErrForm
	}
	copy(h[:], b)
	return nil
}

// String is h as the documents write it.
func (h Hash) String() string { return base64.RawURLEncoding.EncodeToString(h[:]) }

// Encode writes a document in its one form: RFC 8785 with integers
// alone.
func Encode(document any) ([]byte, error) {
	var plain bytes.Buffer
	if err := json.NewEncoder(&plain).Encode(document); err != nil {
		return nil, errorx.Wrap(err, "encode a document", errorx.KindInvalidArgument)
	}
	read := json.NewDecoder(&plain)
	read.UseNumber()
	var value any
	if err := read.Decode(&value); err != nil {
		return nil, errorx.Wrap(err, "encode a document", errorx.KindInvalidArgument)
	}
	return appendValue(nil, value)
}

func appendValue(b []byte, value any) ([]byte, error) {
	var err error
	switch v := value.(type) {
	case bool:
		return strconv.AppendBool(b, v), nil
	case string:
		return appendString(b, v), nil
	case json.Number:
		n, err := strconv.ParseUint(v.String(), 10, 64)
		if err != nil || n > maxInteger {
			return nil, ErrForm
		}
		return strconv.AppendUint(b, n, 10), nil
	case []any:
		b = append(b, '[')
		for i, one := range v {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = appendValue(b, one); err != nil {
				return nil, err
			}
		}
		return append(b, ']'), nil
	case map[string]any:
		names := make([]string, 0, len(v))
		for name := range v {
			names = append(names, name)
		}
		slices.Sort(names)
		b = append(b, '{')
		for i, name := range names {
			if i > 0 {
				b = append(b, ',')
			}
			b = append(appendString(b, name), ':')
			if b, err = appendValue(b, v[name]); err != nil {
				return nil, err
			}
		}
		return append(b, '}'), nil
	}
	return nil, ErrForm
}

func appendString(b []byte, s string) []byte {
	const hexadecimal = "0123456789abcdef"
	short := map[rune]byte{'"': '"', '\\': '\\', '\b': 'b', '\t': 't', '\n': 'n', '\f': 'f', '\r': 'r'}
	b = append(b, '"')
	for _, r := range s {
		switch c, ok := short[r]; {
		case ok:
			b = append(b, '\\', c)
		case r < 0x20:
			b = append(b, '\\', 'u', '0', '0', hexadecimal[r>>4], hexadecimal[r&0xf])
		default:
			b = utf8.AppendRune(b, r)
		}
	}
	return append(b, '"')
}

// decode reads a document into to, a pointer to its type. Writing it
// again has to give the same bytes, which refuses white space, another
// order, a repeated or missing member and every other writing.
func decode(document []byte, to any) error {
	if len(document) > MaxDocument {
		return ErrSize
	}
	var version struct {
		V json.Number `json:"v"`
	}
	if json.Unmarshal(document, &version) == nil {
		if v, err := strconv.ParseUint(version.V.String(), 10, 64); err == nil && v != Version {
			return ErrVersion
		}
	}
	read := json.NewDecoder(bytes.NewReader(document))
	read.DisallowUnknownFields()
	if err := read.Decode(to); err != nil {
		return ErrForm
	}
	again, err := Encode(to)
	if err != nil || !bytes.Equal(again, document) {
		return ErrForm
	}
	return nil
}

// ValidName says whether s may name a device.
func ValidName(s string) bool {
	n := utf8.RuneCountInString(s)
	if n < 1 || n > 64 || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		for _, unseen := range unseenRunes {
			if r >= unseen[0] && r <= unseen[1] {
				return false
			}
		}
	}
	return true
}

// unseenRunes are the characters nobody sees or that turn a text's
// direction. They are listed and not read from a Unicode table, which
// differs by language and release.
var unseenRunes = [][2]rune{
	{0x00, 0x1f},
	{0x7f, 0x9f},
	{0xad, 0xad},
	{0x61c, 0x61c},
	{0x115f, 0x1160},
	{0x200b, 0x200f},
	{0x2028, 0x202e},
	{0x2060, 0x206f},
	{0x3164, 0x3164},
	{0xfeff, 0xfeff},
	{0xffa0, 0xffa0},
}

func validAccount(s string) bool {
	if len(s) < 1 || len(s) > 200 {
		return false
	}
	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}
