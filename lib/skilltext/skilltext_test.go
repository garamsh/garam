package skilltext_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/skilltext"
)

func TestParse(t *testing.T) {
	long := strings.Repeat("가", skilltext.MaxSummaryRunes)
	words := "Run !`touch mark` and @/etc/hostname.\n\n```!\nrm -rf x\n```\n<!-- note -->\n$ARGUMENTS\n"
	tests := []struct {
		name, file string
		want       skilltext.Text
	}{
		{
			name: "a head gives the name and the summary alone",
			file: "---\nname: Refunds\ndescription: When money is asked back\nallowed-tools: Bash\nhooks:\n  Stop: x\n---\n\nDo this.\n",
			want: skilltext.Text{Name: "Refunds", Summary: "When money is asked back", Body: "\nDo this.\n"},
		},
		{name: "no head", file: "# Refunds\n\nDo this.", want: skilltext.Text{Body: "# Refunds\n\nDo this."}},
		{name: "a divider later is no head", file: "a\n---\nb\n---\n", want: skilltext.Text{Body: "a\n---\nb\n---\n"}},
		{name: "a head that is not closed is text", file: "---\nname: x\nDo this.", want: skilltext.Text{Body: "---\nname: x\nDo this."}},
		{name: "an empty head", file: "---\n---\nDo this.", want: skilltext.Text{Body: "Do this."}},
		{name: "a head closed by the last line", file: "---\nname: x\n---", want: skilltext.Text{Name: "x"}},
		{name: "carriage returns", file: "---\r\nname: x\r\n---\r\none\r\ntwo", want: skilltext.Text{Name: "x", Body: "one\ntwo"}},
		{name: "a byte order mark", file: "\ufeff---\nname: x\n---\ny", want: skilltext.Text{Name: "x", Body: "y"}},
		{name: "a summary of several lines is one", file: "---\ndescription: |\n  one\n  two\n---\ny", want: skilltext.Text{Summary: "one two", Body: "y"}},
		{name: "a long summary is cut", file: "---\ndescription: " + long + "나\n---\ny", want: skilltext.Text{Summary: long, Body: "y"}},
		{name: "no value", file: "---\nname:\ndescription: ~\n---\ny", want: skilltext.Text{Body: "y"}},
		{name: "what an engine would run stays as written", file: "---\nname: x\n---\n" + words, want: skilltext.Text{Name: "x", Body: words}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := skilltext.Parse([]byte(tc.file))
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestParse_Refused(t *testing.T) {
	big := "---\nnote: " + strings.Repeat("a", skilltext.MaxHeadBytes) + "\n---\ny"
	for name, file := range map[string]string{
		"an alias":             "---\nname: &a x\ndescription: *a\n---\ny",
		"an alias in a key":    "---\na: &a [x]\nb: [*a, *a]\n---\ny",
		"a head too large":     big,
		"not YAML":             "---\nname: [x\n---\ny",
		"no list of keys":      "---\n- x\n---\ny",
		"a name that is a map": "---\nname:\n  a: b\n---\ny",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := skilltext.Parse([]byte(file))
			assert.Zero(t, refusal(t, err))
		})
	}
}

// refusal answers the line err refuses a text at.
func refusal(t *testing.T, err error) int {
	t.Helper()
	var refused *skilltext.Error
	require.ErrorAs(t, err, &refused)
	require.True(t, errorx.IsKind(err, errorx.KindInvalidArgument))
	reason, ok := errorx.ReasonOf(err)
	require.True(t, ok)
	require.Equal(t, "skill.text", reason.Code)
	return refused.Line
}

func TestCheck_Bounds(t *testing.T) {
	name := strings.Repeat("가", skilltext.MaxNameRunes)
	summary := strings.Repeat("가", skilltext.MaxSummaryRunes)
	body := strings.Repeat("a", skilltext.MaxBodyBytes)
	require.NoError(t, skilltext.Check(skilltext.Text{Name: name, Summary: summary, Body: body}))
	require.NoError(t, skilltext.Check(skilltext.Text{Name: "n", Body: "x"}))
	for why, text := range map[string]skilltext.Text{
		"a long name":         {Name: name + "a", Body: "x"},
		"a long summary":      {Name: "n", Summary: summary + "a", Body: "x"},
		"a long body":         {Name: "n", Body: body + "a"},
		"no name":             {Body: "x"},
		"no body":             {Name: "n"},
		"a blank body":        {Name: "n", Body: " \n\t\n"},
		"a name of two lines": {Name: "a\nb", Body: "x"},
		"a summary of two":    {Name: "n", Summary: "a\nb", Body: "x"},
		"a name not UTF-8":    {Name: "n\xff", Body: "x"},
		"a body not UTF-8":    {Name: "n", Body: "x\xff"},
		// The bound is of bytes: a third as many of three.
		"a long body of Hangul": {Name: "n", Body: strings.Repeat("가", skilltext.MaxBodyBytes/3+1)},
	} {
		t.Run(why, func(t *testing.T) {
			assert.Zero(t, refusal(t, skilltext.Check(text)))
		})
	}
}

// The table is the one the platform holds an organization's skill to.
func TestCheck_CharactersNobodySees(t *testing.T) {
	for name, held := range map[string]string{
		"null":                      "\x00",
		"escape":                    "\x1b",
		"delete":                    "\x7f",
		"a next line":               "\u0085",
		"a carriage return alone":   "\ry",
		"zero width space":          "\u200b",
		"joiner between letters":    "a\u200db",
		"joiner after an emoji":     "👩\u200d",
		"joiner before an emoji":    "\u200d💻",
		"joiner between Hangul":     "가\u200d나",
		"selector after a letter":   "a\ufe0f",
		"selector of a lone digit":  "1\ufe0f",
		"two selectors":             "❤\ufe0f\ufe0f",
		"another selector":          "❤\ufe00",
		"a supplementary selector":  "a\U000e0100",
		"a tag character":           "\U000e0061",
		"right to left override":    "\u202e",
		"a direction isolate":       "\u2066",
		"a byte order mark":         "\ufeff",
		"a soft hyphen":             "\u00ad",
		"a Hangul filler":           "\u3164",
		"a line separator":          "\u2028",
		"a paragraph separator":     "\u2029",
		"a combining grapheme join": "\u034f",
	} {
		t.Run(name, func(t *testing.T) {
			err := skilltext.Check(skilltext.Text{Name: "n", Body: "one\ntwo\nx " + held + "\nfour"})
			assert.Equal(t, 3, refusal(t, err))
			assert.Zero(t, refusal(t, skilltext.Check(skilltext.Text{Name: "n " + held, Body: "x"})))
			assert.Zero(t, refusal(t, skilltext.Check(skilltext.Text{Name: "n", Summary: "s " + held, Body: "x"})))
		})
	}
	for name, held := range map[string]string{
		"a tab":                        "a\tb",
		"a return before a line feed":  "a\r\nb",
		"a joined emoji":               "👩\u200d💻",
		"a joined emoji with a tone":   "👩🏽\u200d💻",
		"a joiner after a selector":    "🏳\ufe0f\u200d🌈",
		"a selector after a symbol":    "❤\ufe0f",
		"a keycap":                     "1\ufe0f\u20e3 #\ufe0f\u20e3",
		"an arrow drawn as an emoji":   "↔\ufe0f ‼\ufe0f ℹ\ufe0f",
		"Hangul, kana and Han":         "한글 かな 漢字",
		"a prepended mark of a script": "\u0600",
	} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, skilltext.Check(skilltext.Text{Name: "n", Body: held}))
		})
	}
}

func TestSum(t *testing.T) {
	assert.Equal(t, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", skilltext.Sum("hello"))
}

func TestPlain_IsOneLineAReaderSeesWhole(t *testing.T) {
	assert.True(t, skilltext.Plain("skills/답장/SKILL.md"))
	for _, s := range []string{"a\nb", "a\r\n", "a\u202eb", "a\u200bb", "a\x00"} {
		assert.False(t, skilltext.Plain(s), "%q", s)
	}
	assert.True(t, skilltext.Visible("one\r\ntwo\n"))
	assert.False(t, skilltext.Visible("one\ntwo\u202e"))
}
