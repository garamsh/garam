package workredact_test

import (
	"math/rand/v2"
	"strings"
	"testing"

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
		"an Authorization header":       {"-H 'Authorization: Bearer abc.def'", "-H 'Authorization: [redacted]'"},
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
func pieces(r *workredact.Redactor, text string, cut func() int) string {
	s := r.Stream()
	var out strings.Builder
	for text != "" {
		n := min(max(cut(), 1), len(text))
		out.WriteString(s.Write(text[:n]))
		for _, secret := range leaks {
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

	assert.Equal(t, want, pieces(r, sample, func() int { return 1 }), "one character at a time")
	for at := range len(sample) {
		first := true
		got := pieces(r, sample, func() int {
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
	f.Fuzz(func(t *testing.T, text string, seed uint64) {
		r := workredact.New([]string{placed})
		random := rand.New(rand.NewPCG(seed, seed))
		want := r.Text(text)

		got := pieces(r, text, func() int { return random.IntN(9) + 1 })

		if !strings.HasPrefix(got, "leaked") {
			require.Equal(t, want, got)
		}
		require.NotContains(t, want, placed)
	})
}

func TestReadsSecrets(t *testing.T) {
	for _, subject := range []string{
		".env", "/w/app/.env.production", "cat ./.env | grep X", `head -n1 "/home/bot/.ssh/id_ed25519"`,
		"certs/server.pem", "cat ~/.aws/credentials", "~/.docker/config.json", "docker --env-file=prod.env up",
		"config/secrets.yaml",
	} {
		assert.True(t, workredact.ReadsSecrets(subject), subject)
	}
	for _, subject := range []string{
		"", ".env.example", "id_ed25519.pub", "environment.go", "cat config.json", "secrets.go", "go test ./...",
	} {
		assert.False(t, workredact.ReadsSecrets(subject), subject)
	}
}
