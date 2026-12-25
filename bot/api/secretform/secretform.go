// Package secretform finds, in one line of text, what has the form of a secret: a key block, a token
// with a known prefix, a JWT, an Authorization value, the user part of a URL, and the value of a
// name that says secret, token, password or key (bot ADR 0117 decision 4). It knows no secret's
// value, so what it finds is a matter of form alone.
package secretform

import (
	"regexp"
	"slices"
	"strings"
)

// Span is the bytes [Start, End) of a line.
type Span struct{ Start, End int }

// forms match a secret by itself. Where one has a group, the group is the secret.
var forms = []*regexp.Regexp{
	// A token with a known prefix.
	regexp.MustCompile(`(?:\b|_)((?:sk-[A-Za-z0-9_-]{16,}|(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}|` +
		`gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{16,}|` +
		`xox[abeoprs]-[A-Za-z0-9-]{10,}|(?:AKIA|ASIA)[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{30,}|ya29\.[0-9A-Za-z_-]{20,}|` +
		`npm_[A-Za-z0-9]{30,}|hf_[A-Za-z0-9]{30,}|pypi-[A-Za-z0-9_-]{30,}|whsec_[A-Za-z0-9]{24,}|` +
		`dop_v1_[0-9a-f]{40,}|shp(?:at|ca|pa|ss)_[0-9a-fA-F]{30,}|SG\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}))`),
	// A JWT.
	regexp.MustCompile(`eyJ[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]*`),
	// An Authorization value, with or without the header's name.
	regexp.MustCompile(`(?i)\b(?:proxy-)?authorization\\?["']?\s*[:=]\s*\\?["']?((?:(?:bearer|basic|token|apikey)\s+)?[^\s"'\\,;]+)`),
	regexp.MustCompile(`(?i)\bbearer\s+([A-Za-z0-9._~+/=-]{16,})`),
	// The user part of a URL.
	regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://([^/\s"'?#]+)@`),
}

// assigned matches a name given a value: by = or : or =>, or a long flag by a space. The groups are
// the name and, of the ways a value is written, the one that matched.
var assigned = regexp.MustCompile(`(?:(--[A-Za-z0-9-]+)(?:=|\s+)|([\p{L}\p{N}_.-]+)\\?["']?\s*(?:=>|:=|=|:)\s*)` +
	`(?:\\?"((?:[^"\\]|\\[^"])+)\\?"|'([^']+)'|([^\s"',;&]+))`)

// secretWords are the words of a name that says its value is a secret.
var secretWords = []string{
	"secret", "secrets", "token", "password", "passwd", "pwd", "passphrase", "key", "apikey",
	"secretkey", "accesskey", "privatekey", "credential", "credentials", "cookie", "비밀번호", "암호",
}

// namesSecret says whether one of name's words, as _ - . and capitals part them, is a secret's.
func namesSecret(name string) bool {
	var words []string
	var word strings.Builder
	lower := false
	for _, r := range name {
		upper := r >= 'A' && r <= 'Z'
		if r == '_' || r == '-' || r == '.' || upper && lower {
			words = append(words, word.String())
			word.Reset()
		}
		lower = r >= 'a' && r <= 'z'
		if r != '_' && r != '-' && r != '.' {
			word.WriteRune(r)
		}
	}
	words = append(words, word.String())
	return slices.ContainsFunc(words, func(w string) bool { return slices.Contains(secretWords, strings.ToLower(w)) })
}

// Find answers what in line has the form of a secret, in no order, and spans that overlap. A key
// block is told apart by [BlockBegins] and [BlockEnds], since it spans lines.
func Find(line string) []Span {
	var found []Span
	for _, form := range forms {
		for _, at := range form.FindAllStringSubmatchIndex(line, -1) {
			if len(at) > 2 && at[2] >= 0 {
				found = append(found, Span{at[2], at[3]})
			} else {
				found = append(found, Span{at[0], at[1]})
			}
		}
	}
	// A name's value may itself hold a name given a value, so the search goes on inside it.
	for from := 0; from < len(line); {
		at := assigned.FindStringSubmatchIndex(line[from:])
		if at == nil {
			break
		}
		name := 2
		if at[name] < 0 {
			name = 4
		}
		if namesSecret(line[from+at[name] : from+at[name+1]]) {
			for value := 6; value < len(at); value += 2 {
				if at[value] >= 0 {
					found = append(found, Span{from + at[value], from + at[value+1]})
				}
			}
		}
		from += at[name+1]
	}
	return found
}

var (
	begins = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]+-----`)
	ends   = regexp.MustCompile(`-----END [A-Z0-9 ]+-----`)
)

// BlockBegins answers where the first PEM block of line begins, and whether one does.
func BlockBegins(line string) (int, bool) {
	at := begins.FindStringIndex(line)
	if at == nil {
		return 0, false
	}
	return at[0], true
}

// BlockEnds answers where the first end of a PEM block in line is over, and whether there is one.
func BlockEnds(line string) (int, bool) {
	at := ends.FindStringIndex(line)
	if at == nil {
		return 0, false
	}
	return at[1], true
}

// Holds says whether text, of any number of lines, holds what has the form of a secret.
func Holds(text string) bool {
	for line := range strings.Lines(text) {
		if _, block := BlockBegins(line); block || len(Find(line)) > 0 {
			return true
		}
	}
	return false
}
