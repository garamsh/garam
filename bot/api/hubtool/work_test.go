package hubtool_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
)

func TestWorkTool_SaysToWriteNothingPersonalAndToCopyNoText(t *testing.T) {
	tool := hubtool.WorkTool()

	assert.Contains(t, tool.Description, "Write nothing personal, such as a person's name, a contact or a secret value, and copy nobody's text.")
	var annotations map[string]bool
	require.NoError(t, json.Unmarshal([]byte(hubtool.WorkAnnotations), &annotations))
	assert.Equal(t, map[string]bool{"readOnlyHint": true, "idempotentHint": true, "destructiveHint": false, "openWorldHint": false}, annotations)
	assert.False(t, slices.ContainsFunc(hubtool.Tools(), func(one hubtool.Tool) bool { return one.Name == hubtool.NameWork }),
		"a place that keeps no name lists the tool")
}

func TestWorkName_IsOneLineOfAtMost60Characters(t *testing.T) {
	name, ok := hubtool.WorkName(" 보고서를\n\t정리하는 중\x00\u202e ")
	assert.True(t, ok)
	assert.Equal(t, "보고서를 정리하는 중", name)

	long, ok := hubtool.WorkName(strings.Repeat("긴", 80))
	assert.True(t, ok)
	assert.Equal(t, 60, utf8.RuneCountInString(long))
}

func TestWorkName_IsNoneOfWhatLooksLikeASecret(t *testing.T) {
	token := "ghp_" + strings.Repeat("a1B2", 9)
	for _, name := range []string{
		"", " \n ", "deploy with " + token, strings.Repeat("x ", 40) + token,
		"password:\nswordfish", "log in as https://kim:pw@host",
	} {
		got, ok := hubtool.WorkName(name)
		assert.False(t, ok, "%q is kept as %q", name, got)
		assert.Empty(t, got)
	}
}

func TestReadWork(t *testing.T) {
	work, err := hubtool.ReadWork(json.RawMessage(`{"name":"sorting","done":1,"total":3}`))
	require.NoError(t, err)
	assert.Equal(t, "sorting", work.Name)
	assert.Equal(t, 1, *work.Done)
	assert.Equal(t, 3, *work.Total)

	for _, arguments := range []string{
		`{}`, `{"name":"a","done":4,"total":3}`, `{"name":"a","done":-1}`, `{"name":"a","total":0}`,
		`{"name":"a","more":1}`, `{"name":"token: swordfish"}`,
	} {
		_, err := hubtool.ReadWork(json.RawMessage(arguments))
		require.Error(t, err, arguments)
		assert.NotContains(t, err.Error(), "swordfish")
	}
}

func TestWorkName_FindsASecretThatIsParted(t *testing.T) {
	for _, name := range []string{
		"ghp_" + "a1B2a1B2a1\u200bB2a1B2a1B2a1B2a1B2a1B2", "AKIA\n" + "ABCDEFGHIJKLMNOP",
		"deploy with AKIA " + "ABCDEFGH IJKLMNOP now", "token: swordfish", "password: correct horse battery",
		"API key: hunter2", "secret key: hunter2", "curl -u kim:48213977",
		"\u3164", "\u2800\u2800", "\ufe0f",
	} {
		got, ok := hubtool.WorkName(name)
		assert.False(t, ok, "%q is kept as %q", name, got)
	}
}

func TestWorkName_KeepsAHeadingAndAPicture(t *testing.T) {
	for _, name := range []string{
		"API key: rotation", "fix token: refresh flow", "👨\u200d👩\u200d👧 가족 사진 정리",
		"❤\ufe0f\u200d🔥 고르기",
	} {
		got, ok := hubtool.WorkName(name)
		assert.True(t, ok, "%q", name)
		assert.Equal(t, name, got)
	}
	got, ok := hubtool.WorkName("a\u200db")
	assert.True(t, ok)
	assert.Equal(t, "ab", got)
}
