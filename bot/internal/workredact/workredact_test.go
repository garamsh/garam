package workredact_test

import (
	"encoding/base64"
	"encoding/json"
	"math/rand/v2"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/workredact"
)

// The secrets of the tests are made of parts, so that no scanner takes this file to hold one.
var (
	placed = "hunter2-" + "value-91c2"
	prefix = "ghp_" + strings.Repeat("a1B2", 9)
	jwt    = "eyJ" + "hbGciOiJIUzI1NiJ9" + "." + "eyJzdWIiOiJ4In0" + "." + "c2lnbmF0dXJl"
	block  = "-----BEGIN " + "PRIVATE KEY-----\nMIIEvQIBADANBg\nkqhkiG9w0BAQEF\n-----END " + "PRIVATE KEY-----"
)

func TestText(t *testing.T) {
	r := workredact.New([]string{placed, "true", "  line-one-of-a-value\n\tline-two-of-a-value\n"})
	for name, tt := range map[string]struct{ in, want string }{
		"a value the place gave":        {"got " + placed + " back", "got [redacted] back"},
		"two of them touching":          {placed + placed, "[redacted]"},
		"a short value is left":         {"true or false", "true or false"},
		"a line of a value of several":  {"    line-two-of-a-value", "    [redacted]"},
		"a token by its prefix":         {"use " + prefix + " now", "use [redacted] now"},
		"a JWT":                         {"cookie " + jwt, "cookie [redacted]"},
		"an Authorization header":       {"-H 'Authorization: Bearer abc.def'", "-H 'Authorization: [redacted]"},
		"a header inside JSON":          {`{\"authorization\": \"Basic dXNlcg==\"}`, `{\"authorization\": \"[redacted]\"}`},
		"a Bearer alone":                {"sent Bearer abcdefghij0123456789", "sent Bearer [redacted]"},
		"the user part of a URL":        {"git clone https://kim:pw@host/x.git", "git clone https://[redacted]@host/x.git"},
		"a variable":                    {"export DB_PASSWORD=swordfish", "export DB_PASSWORD=[redacted]"},
		"a camel case name":             {`apiKey: "abc 123"`, `apiKey: "[redacted]"`},
		"a JSON member":                 {`{"client_secret":"s3","id":"7"}`, `{"client_secret":"[redacted]","id":"7"}`},
		"a flag":                        {"login --token t0k3n --user kim", "login --token [redacted] --user kim"},
		"a variable after another":      {"cmd=env API_TOKEN=abc", "cmd=env API_TOKEN=[redacted]"},
		"a Korean name":                 {"비밀번호: 열려라참깨", "비밀번호: [redacted]"},
		"a name that says none":         {"monkey=banana tokenizer: fast", "monkey=banana tokenizer: fast"},
		"a PEM block":                   {"a\n" + block + "\nb", "a\n[redacted]\n[redacted]\n[redacted]\n[redacted]\nb"},
		"a PEM block in one line":       {`k="-----BEGIN X-----\nabc\n-----END X-----" z`, `k="[redacted]" z`},
		"a PEM block that does not end": {"-----BEGIN X-----\nabc", "[redacted]\n[redacted]"},
		"plain words":                   {"the build passed\r\n3 tests", "the build passed\r\n3 tests"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, r.Text(tt.in))
		})
	}
}

func TestText_ALineWithoutEndIsTakenOutWhole(t *testing.T) {
	r := workredact.New(nil)

	got := r.Text(strings.Repeat("x", 300<<10) + "\nafter")

	assert.Equal(t, "[redacted]\nafter", got)
}

// leaks are what of the test's secrets must be nowhere in a redacted text.
var leaks = []string{placed, prefix, jwt, "MIIEvQIBADANBg", "kqhkiG9w0BAQEF", "swordfish"}

var sample = "start " + placed + "\nAuthorization: token " + prefix + "\n" + block +
	"\rDB_PASSWORD=swordfish " + jwt + " end"

// pieces cuts text where cut says to, and answers what a stream makes of them.
func pieces(r *workredact.Redactor, text string, secrets []string, cut func() int) string {
	s := r.Stream()
	var out strings.Builder
	for text != "" {
		n := min(max(cut(), 1), len(text))
		out.WriteString(s.Write(text[:n]))
		for _, secret := range secrets {
			if strings.Contains(out.String(), secret) {
				return "leaked while running: " + secret
			}
		}
		text = text[n:]
	}
	out.WriteString(s.End())
	return out.String()
}

func TestStream_HoweverTheTextIsCut(t *testing.T) {
	r := workredact.New([]string{placed})
	want := r.Text(sample)
	for _, secret := range leaks {
		require.Contains(t, sample, secret)
		require.NotContains(t, want, secret)
	}

	assert.Equal(t, want, pieces(r, sample, leaks, func() int { return 1 }), "one character at a time")
	for at := range len(sample) {
		first := true
		got := pieces(r, sample, leaks, func() int {
			if first {
				first = false
				return at
			}
			return len(sample)
		})
		require.Equal(t, want, got, "in two pieces cut at %d", at)
	}
}

func FuzzStream(f *testing.F) {
	f.Add(sample, uint64(1))
	f.Add("a"+placed+"b\n-----BEGIN X-----\n", uint64(7))
	f.Add("\x1b]8;;x\x07 %25 \\u0041 \x1b(B"+placed, uint64(3))
	f.Fuzz(func(t *testing.T, text string, seed uint64) {
		r := workredact.New([]string{placed})
		random := rand.New(rand.NewPCG(seed, seed))
		want := r.Text(text)

		// Of the test's secrets only the place's value is one wherever a fuzzed text puts it.
		got := pieces(r, text, []string{placed}, func() int { return random.IntN(9) + 1 })

		require.Equal(t, want, got)
		require.NotContains(t, want, placed)
	})
}

func TestReadsSecrets(t *testing.T) {
	for _, subject := range []string{
		".env", "/w/app/.env.production", "cat ./.env | grep X", `head -n1 "/home/bot/.ssh/id_ed25519"`,
		"certs/server.pem", "cat ~/.aws/credentials", "~/.docker/config.json", "docker --env-file=prod.env up",
		"config/secrets.yaml", "cat .env*", "cat .env[a-z]", "cat {a,.env}", "git show HEAD:id_rsa",
		"cat ~/.ssh/*", "cat ~/.aws/*", "cp id_rsa.bak x", "cat /proc/self/environ", "cat /proc/1234/environ",
		"cat .e*", "cat [.]env", "cat ~/.kube/*", "tar c ~/.ssh",
	} {
		assert.True(t, workredact.ReadsSecrets(subject), subject)
	}
	for _, subject := range []string{
		"", ".env.example", "id_ed25519.pub", "environment.go", "cat config.json", "secrets.go", "go test ./...",
		"jq .items[].key", "jq .items.key", "ls *", "cat ~/.ssh/id_ed25519.pub",
	} {
		assert.False(t, workredact.ReadsSecrets(subject), subject)
	}
}

// A value the place knows is found however a tool writes it.
func TestText_AValueWrittenAnotherWay(t *testing.T) {
	value := "p@ss w/rd&" + "<91c2>+more"
	other := "p/a&b" + "!c*d(e)"
	korean := "비밀한-" + "값이다"
	r := workredact.New([]string{value, other, korean})
	inner, err := json.Marshal(map[string]string{"v": other + "\n" + korean})
	require.NoError(t, err)
	twice, err := json.Marshal(string(inner))
	require.NoError(t, err)
	for name, written := range map[string]string{
		"JSON":                `p@ss w/rd\u0026\u003c91c2\u003e+more`,
		"a URL's query":       url.QueryEscape(value),
		"a URL's path":        url.PathEscape(value),
		"every sign escaped":  "p/a%26b%21c%2Ad%28e%29",
		"small hex":           "p%2fa%26b!c*d(e)",
		"an escaped slash":    `p\/a&b!c*d(e)`,
		"JSON inside JSON":    string(twice),
		"Korean escapes":      `\ube44\ubc00\ud55c-\uac12\uc774\ub2e4`,
		"base64":              base64.StdEncoding.EncodeToString([]byte(value)),
		"base64 after a byte": base64.StdEncoding.EncodeToString([]byte("a" + value)),
		"base64 after two":    base64.URLEncoding.EncodeToString([]byte("ab" + value + "cd")),
	} {
		got := r.Text("out: " + written + " done")

		assert.Contains(t, got, workredact.Mark, name)
		for _, part := range []string{"91c2", "w/rd", "c%2Ad", "c*d", "ube44", "ub2e4", "값이다"} {
			assert.NotContains(t, got, part, "%s: %q", name, got)
		}
	}
}

// Terminal codes are taken out of a text before anything is looked for, so none parts a secret or
// carries one.
func TestText_TerminalCodes(t *testing.T) {
	known := "Tr0ub4" + "dor&3xyz"
	r := workredact.New([]string{known})
	token := "ghp_" + strings.Repeat("a1B2", 9)
	for in, want := range map[string]string{
		"a \x1b]8;;https://kim:hunter2@h/\x07link\x1b]8;;\x07 b":  "a link b",
		"\x1b]0;" + known + "\x07ok":                              "ok",
		"\x1bP" + known + "\x1b\\ok":                              "ok",
		"Tr0ub4\x1b(B\x1b[mdor&3xyz":                              "[redacted]",
		"Tr0ub4\x0f\bdor&3xyz":                                    "[redacted]",
		"Tr0ub4\u009b1mdor&3xyz":                                  "[redacted]",
		"Tr0ub4\x9b31mdor&3xyz":                                   "[redacted]",
		"\x1b[01;31m\x1b[K" + token + "\x1b[m\x1b[K":              "[redacted]",
		"ghp_\x1b[01;31m" + strings.Repeat("a1B2", 9) + "\x1b[0m": "[redacted]",
		"\x1b[32m통과\x1b[0m\ttab":                                  "통과\ttab",
		"\x1b]0;a title never closed\nDB_PASSWORD=swordfish":      "\nDB_PASSWORD=[redacted]",
		"Token\x1b[20G" + token:                                   "Token [redacted]",
		"Token\x1b[5C" + token:                                    "Token [redacted]",
		"Token\x1b[2;1H" + token:                                  "Token [redacted]",
		"A=x\x00" + token:                                         "A=x [redacted]",
		"HOME=/root\x00STRIPE_KEY=hunter2\x00A=1":                 "HOME=/root STRIPE_KEY=[redacted] A=1",
		"LANG=C\x00PW=hunter2":                                    "LANG=C PW=[redacted]",
	} {
		assert.Equal(t, want, r.Text(in), "%q", in)
		for at := range len(in) {
			s := r.Stream()
			require.Equal(t, want, s.Write(in[:at])+s.Write(in[at:])+s.End(), "%q cut at %d", in, at)
		}
	}
}

func TestAdd_AValueGotWhileTheTaskRuns(t *testing.T) {
	r := workredact.New(nil)
	s := r.Stream()
	require.Equal(t, "", s.Write("got "+placed))

	r.Add(placed)

	assert.Equal(t, "got [redacted]", s.End())
}

func TestText_ALongLineThatBeginsABlock(t *testing.T) {
	for name, cut := range map[string]int{"whole": 1 << 30, "in pieces": 7777} {
		s := workredact.New(nil).Stream()
		text := strings.Repeat("a", 300_000) + "-----BEGIN " + "PRIVATE KEY-----\nMIIEvQIBADANBg\n"
		var out strings.Builder
		for text != "" {
			n := min(cut, len(text))
			out.WriteString(s.Write(text[:n]))
			text = text[n:]
		}
		out.WriteString(s.End())

		assert.NotContains(t, out.String(), "MIIEvQIBADANBg", name)
	}
}

func TestText_AValueThatRepeatsTakesTimeInProportion(t *testing.T) {
	r := workredact.New([]string{strings.Repeat("a", 64)})
	began := time.Now()

	got := r.Text(strings.Repeat("a", 200<<10))

	assert.Equal(t, workredact.Mark, got)
	assert.Less(t, time.Since(began), 2*time.Second)
}

func TestText_ALongLineOfEscapesTakesAMoment(t *testing.T) {
	r := workredact.New([]string{placed})
	for _, part := range []string{`\`, "%25", `\u0041`, "\x1b[1m", "\x1b]", "tokens: 5, ", "\x00", "\x1b[C"} {
		began := time.Now()

		r.Text(strings.Repeat(part, 256<<10/len(part)))

		assert.Less(t, time.Since(began), 5*time.Second, part)
	}
}
