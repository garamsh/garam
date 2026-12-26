// Package secretform finds, in one line of text, what has the form of a secret: a key block, a token
// with a known prefix, a JWT, a Bearer value, the user part of a URL, a password given to curl's -u
// or mysql's -p, and the value of a name that says secret, token or password (bot ADR 0117 decision
// 4). It knows no secret's value, so what it finds is a matter of form alone.
package secretform

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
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
	// A Bearer value.
	regexp.MustCompile(`(?i)\bbearer\s+([A-Za-z0-9._~+/=-]{16,})`),
	// The user part of a URL.
	regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://([^/\s"'?#]+)@`),
}

// assigned matches a name about to be given a value: by a sign, or a long flag by a space. A name may
// be a key's, written as words, and may close a subscript, as in environ["KEY"]=. The value is read
// apart, and only after a name that says secret, so that no byte is read twice. The groups are a
// flag's name, another name, and the sign after it.
var assigned = regexp.MustCompile(`(?:(--[A-Za-z0-9-]+)(?:=|[ \t]+)|` +
	`((?:(?i:api|secret|private|access|auth|signing|encryption|master|client|account|deploy)[ \t]+)+(?i:keys?)|[\p{L}\p{N}_.-]+)` +
	`\\?["']?[ \t]*\]?[ \t]*(===|==|=>|:=|=|:|：)[ \t]*)`)

// shortFlags are the passwords a command takes by a short flag: where tool is on the line, what
// stands after flag is the password.
var shortFlags = []struct{ tool, flag *regexp.Regexp }{
	// mysql takes it written against -p, and asks for it where a space follows.
	{regexp.MustCompile(`\b(?:mysql|mysqldump|mysqladmin|mysqlimport|mariadb|mariadb-dump|mariadb-admin)\b`), regexp.MustCompile(`[ \t]-p`)},
	{regexp.MustCompile(`\bsshpass\b`), regexp.MustCompile(`[ \t]-p[ \t]*`)},
	{regexp.MustCompile(`\bredis-cli\b`), regexp.MustCompile(`[ \t]-a[ \t]+`)},
	{regexp.MustCompile(`-[a-z]*(?:store|key)pass\b`), regexp.MustCompile(`-[a-z]*(?:store|key)pass[ \t]+`)},
}

var (
	// userFlag matches up to the password of -u name:password, as curl takes it.
	userFlag = regexp.MustCompile(`(?:^|\s)(?:-[A-Za-z]*[uU]|--user|--proxy-user)(?:[ \t]+|=)?(?:(")[^":]*:|(')[^':]*:|[^\s"':=]+:)`)
	curl     = regexp.MustCompile(`\bcurl\b`)
	// element and pair are a name and its value as XML and a list of variables write them.
	element = regexp.MustCompile(`<([A-Za-z][A-Za-z0-9_.:-]*)(?:[ \t][^<>]*)?>([^<]+)`)
	pair    = regexp.MustCompile(`"(?:name|key)"[ \t]*:[ \t]*"([^"]*)"[ \t]*,[ \t]*"value"[ \t]*:[ \t]*"((?:[^"\\]|\\.)*)`)
	// position is what follows a source file's name in a message about one of its lines.
	position   = regexp.MustCompile(`^[0-9]+(?::|$)`)
	sourceFile = regexp.MustCompile(`\.(?:c|cc|cpp|go|h|java|js|jsx|kt|md|py|rb|rs|swift|ts|tsx)$`)
	// count is a value that is a number of things and nothing else.
	count = regexp.MustCompile(`^[0-9]+["'\\]*[,;)\]}]*[ \t\r\n]*$`)
	// upperKey is a variable that is some key, as STRIPE_KEY.
	upperKey = regexp.MustCompile(`^[A-Z0-9_]*[A-Z0-9]_KEYS?$`)
)

// The words of a name that say its value is a secret.
var (
	secretWords = []string{
		"secret", "secrets", "token", "tokens", "password", "passwords", "passwd", "passwds", "pass",
		"passes", "passcode", "pw", "pwd", "pwds", "passphrase", "passphrases", "apikey", "apikeys",
		"secretkey", "accesskey", "privatekey", "credential", "credentials", "cookie", "cookies",
		"authorization", "비밀번호", "암호",
	}
	// secretEnds are what a word that runs two together ends with.
	secretEnds = []string{
		"password", "passwords", "passwd", "token", "tokens", "apikey", "apikeys", "secretkey",
		"accesskey", "privatekey",
	}
	// countWords name a number of things as often as a secret.
	countWords = []string{"tokens", "pass", "passes"}
	// keyKinds are the words before "key" that make it a secret one; "key" alone is a map's or a
	// table's as often as not.
	keyKinds = []string{
		"api", "secret", "private", "access", "auth", "signing", "encryption", "master", "client",
		"account", "deploy",
	}
)

// words parts name as spaces, _ - . and capitals do, in lower case and without the digits that number
// them.
func words(name string) []string {
	var found []string
	var word []rune
	part := func() {
		if w := strings.TrimRight(strings.ToLower(string(word)), "0123456789"); w != "" {
			found = append(found, w)
		}
		word = word[:0]
	}
	runes := []rune(name)
	for i, r := range runes {
		if strings.ContainsRune("_-. \t", r) {
			part()
			continue
		}
		// A capital begins a word after a small letter, and ends a run of capitals where a small
		// letter follows it, as in APIToken.
		if isUpper(r) && i > 0 && (isLower(runes[i-1]) ||
			isUpper(runes[i-1]) && i+1 < len(runes) && isLower(runes[i+1])) {
			part()
		}
		word = append(word, r)
	}
	part()
	return found
}

func isUpper(r rune) bool { return r >= 'A' && r <= 'Z' }

func isLower(r rune) bool { return r >= 'a' && r <= 'z' }

// secretWord answers the word of name that says its value is a secret.
func secretWord(name string) (string, bool) {
	parts := words(name)
	for i, w := range parts {
		if slices.Contains(secretWords, w) ||
			slices.ContainsFunc(secretEnds, func(end string) bool { return strings.HasSuffix(w, end) }) ||
			(w == "key" || w == "keys") && i > 0 && slices.Contains(keyKinds, parts[i-1]) {
			return w, true
		}
	}
	if upperKey.MatchString(name) {
		return "key", true
	}
	return "", false
}

func namesSecret(name string) bool {
	_, ok := secretWord(name)
	return ok
}

// namesLine says whether name's value is the whole rest of its line however it is written, as a
// header's is.
func namesLine(name string) bool {
	return slices.ContainsFunc(words(name), func(w string) bool {
		return w == "authorization" || w == "cookie" || w == "cookies"
	})
}

// quoted reads the value in quotes that begins at at, and answers where it begins and ends inside
// them. Its escapes are part of it, and a quote that is not closed takes the rest of the line. A
// quote written \" is that of a text inside a JSON string. ok is false where no quote is at at.
func quoted(line string, at int) (from, to int, ok bool) {
	rest := line[at:]
	switch {
	case strings.HasPrefix(rest, `\"`), strings.HasPrefix(rest, `\'`):
		quote, slashes := rest[1], 0
		for i := at + 2; i < len(line); i++ {
			if line[i] == '\\' {
				slashes++
				continue
			}
			// The closing quote has one backslash of its own, after any pairs of the value's.
			if line[i] == quote && slashes%4 == 1 {
				return at + 2, i - 1, true
			}
			slashes = 0
		}
		return at + 2, len(line), true
	case strings.HasPrefix(rest, `"`), strings.HasPrefix(rest, `'`):
		return at + 1, closing(line, at), true
	}
	return 0, 0, false
}

// closing answers where the quote that opens at at is closed, or the line's end.
func closing(line string, at int) int {
	for i := at + 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case line[at]:
			return i
		}
	}
	return len(line)
}

// joined answers where a value goes on to where more is written against its closing quote at at, as a
// shell joins them: to the next space outside quotes. ok is false where nothing is.
func joined(line string, at int) (end int, ok bool) {
	i := at + 1
	if i >= len(line) || line[at] != '"' && line[at] != '\'' || strings.IndexByte(" \t\r\n,;}])&|<>:", line[i]) >= 0 {
		return 0, false
	}
	for i < len(line) && strings.IndexByte(" \t\r\n", line[i]) < 0 {
		switch line[i] {
		case '\\':
			i += 2
		case '"', '\'':
			i = closing(line, i) + 1
		default:
			i++
		}
	}
	return min(i, len(line)), true
}

// word answers where the run of line from at that holds no space ends.
func word(line string, at int) int {
	if end := strings.IndexAny(line[at:], " \t\r\n"); end >= 0 {
		return at + end
	}
	return len(line)
}

// rest answers where the line that at is in ends.
func rest(line string, at int) int {
	if end := strings.IndexAny(line[at:], "\r\n"); end >= 0 {
		return at + end
	}
	return len(line)
}

// assignment is a value a line gives a name that says secret, and the sign between them, empty
// after a flag.
type assignment struct {
	name, sign string
	Span
}

// named answers the values of line's names that say secret.
func named(line string) []assignment {
	var found []assignment
	read := 0
	for _, at := range assigned.FindAllStringSubmatchIndex(line, -1) {
		if at[0] < read {
			continue
		}
		var name, sign string
		start := at[2]
		if start >= 0 {
			name = line[at[2]:at[3]]
		} else {
			start = at[4]
			name, sign = line[at[4]:at[5]], line[at[6]:at[7]]
		}
		secret, ok := secretWord(name)
		// "--- PASS: TestX" is how a test says it passed.
		if !ok || name == "PASS" && strings.HasSuffix(line[:start], "--- ") {
			continue
		}
		colon := sign == ":" || sign == "："
		if colon && sourceFile.MatchString(name) && position.MatchString(line[at[1]:]) {
			continue
		}
		// A count is told from the value's head, so that one that is skipped costs no more.
		head := at[1]
		for head < len(line) && strings.IndexByte(`\"'`, line[head]) >= 0 {
			head++
		}
		// Only "name: number" with nothing after it is a count.
		if colon && slices.Contains(countWords, secret) && count.MatchString(line[head:]) {
			continue
		}
		from, to, ok := quoted(line, at[1])
		switch {
		case ok:
			if end, more := joined(line, to); more {
				to = end
			}
		case colon || sign == "=>" || sign != "" && namesLine(name):
			from, to = at[1], rest(line, at[1])
		default:
			from, to = at[1], word(line, at[1])
		}
		if from < to {
			found = append(found, assignment{name, sign, Span{from, to}})
		}
		read = max(to, at[1])
	}
	return found
}

// given answers the passwords line gives a command by a short flag, and the values of names written
// as XML and as a list of variables write them.
func given(line string) []Span {
	var found []Span
	read := 0
	curled := curl.MatchString(line)
	for _, at := range userFlag.FindAllStringSubmatchIndex(line, -1) {
		if at[0] < read {
			continue
		}
		from, to := at[1], word(line, at[1])
		var quote string
		for group := 2; group < len(at); group += 2 {
			if at[group] >= 0 {
				quote = line[at[group]:at[group+1]]
			}
		}
		if quote != "" {
			to = len(line)
			if end := strings.Index(line[from:], quote); end >= 0 {
				to = from + end
			}
		}
		// -u 1000:1000 is a user and a group, unless curl is given it.
		user := line[strings.LastIndexAny(line[:from-1], " \t=uU")+1 : from-1]
		ids := digits.MatchString(user) && digits.MatchString(line[from:to])
		if from < to && (!ids || curled) {
			found = append(found, Span{from, to})
		}
		read = to
	}
	for _, short := range shortFlags {
		tool := short.tool.FindStringIndex(line)
		if tool == nil {
			continue
		}
		read = 0
		for _, at := range short.flag.FindAllStringIndex(line, -1) {
			if at[0] < read {
				continue
			}
			from, to, ok := quoted(line, at[1])
			if !ok {
				from, to = at[1], word(line, at[1])
			}
			if from < to {
				found = append(found, Span{from, to})
			}
			read = max(to, at[1])
		}
	}
	for _, form := range []*regexp.Regexp{element, pair} {
		for _, at := range form.FindAllStringSubmatchIndex(line, -1) {
			if namesSecret(line[at[2]:at[3]]) && at[4] < at[5] {
				found = append(found, Span{at[4], at[5]})
			}
		}
	}
	return found
}

var digits = regexp.MustCompile(`^[0-9]+$`)

// Find answers what in line has the form of a secret, in no order, and spans that overlap. A key
// block is told apart by [BlockBegins] and [BlockEnds], since it spans lines. It takes time that
// grows with the line's length and no faster.
func Find(line string) []Span {
	found := alone(line)
	for _, value := range named(line) {
		found = append(found, value.Span)
	}
	return append(found, given(line)...)
}

// alone answers what in line is a secret by its own form, whatever stands before it.
func alone(line string) []Span {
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
	return found
}

// HasForm says whether line holds what is a secret by its own form, such as a token by its prefix,
// whatever name it is or is not given.
func HasForm(line string) bool { return len(alone(line)) > 0 }

// HoldsInName is [Holds] for a short line a model names something with, where a heading such as "fix
// token: refresh flow" gives a name no value. After a colon, plain words are let pass: two or more of
// them, or one after a key's name, as in "API key: rotation". A password's, a secret's and a
// credential's name lets none pass.
func HoldsInName(line string) bool {
	if _, block := BlockBegins(line); block || HasForm(line) || len(given(line)) > 0 {
		return true
	}
	return slices.ContainsFunc(named(line), func(a assignment) bool {
		word, _ := secretWord(a.name)
		least := 2
		if word == "key" || word == "keys" {
			least = 1
		}
		return a.sign != ":" && a.sign != "：" || guarded(a.name) || !phrase(line[a.Start:a.End], least)
	})
}

func guarded(name string) bool {
	return slices.ContainsFunc(words(name), func(w string) bool {
		return strings.HasPrefix(w, "pass") || strings.HasPrefix(w, "pw") || strings.HasPrefix(w, "secret") ||
			strings.HasPrefix(w, "credential") || w == "암호" || w == "비밀번호" ||
			strings.HasSuffix(w, "password") || strings.HasSuffix(w, "passwords") || strings.HasSuffix(w, "passwd")
	})
}

// phrase says whether value is least or more words of letters alone, capitals only at their heads.
func phrase(value string, least int) bool {
	fields := strings.Fields(value)
	for _, field := range fields {
		for i, r := range field {
			if !unicode.IsLetter(r) || i > 0 && unicode.IsUpper(r) {
				return false
			}
		}
	}
	return len(fields) >= least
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
