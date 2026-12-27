package v1alpha1_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

func TestCheckFiles_TakesWhatMSG10TakesAndRefusesTheRest(t *testing.T) {
	file := func(name string, size int) v1alpha1.MessageFile {
		return v1alpha1.MessageFile{Name: name, Data: make([]byte, size)}
	}
	many := make([]v1alpha1.MessageFile, v1alpha1.MaxMessageFiles+1)
	for i := range many {
		many[i] = file(strings.Repeat("n", i+1), 1)
	}
	for label, c := range map[string]struct {
		files []v1alpha1.MessageFile
		ok    bool
	}{
		"none":                  {nil, true},
		"a name with spaces":    {[]v1alpha1.MessageFile{file("my notes (1).txt", 1)}, true},
		"a name of unicode":     {[]v1alpha1.MessageFile{file("메모.txt", 1)}, true},
		"a name of 255 bytes":   {[]v1alpha1.MessageFile{file(strings.Repeat("n", 255), 0)}, true},
		"a hidden name":         {[]v1alpha1.MessageFile{file(".env", 1)}, true},
		"a file at its bound":   {[]v1alpha1.MessageFile{file("a", v1alpha1.MaxFileBytes)}, true},
		"an empty name":         {[]v1alpha1.MessageFile{file("", 1)}, false},
		"a dot":                 {[]v1alpha1.MessageFile{file(".", 1)}, false},
		"a double dot":          {[]v1alpha1.MessageFile{file("..", 1)}, false},
		"a slash":               {[]v1alpha1.MessageFile{file("a/b", 1)}, false},
		"a backslash":           {[]v1alpha1.MessageFile{file(`a\b`, 1)}, false},
		"a NUL":                 {[]v1alpha1.MessageFile{file("a\x00b", 1)}, false},
		"a newline":             {[]v1alpha1.MessageFile{file("a\nb", 1)}, false},
		"a bidi override":       {[]v1alpha1.MessageFile{file("a\u202eb", 1)}, false},
		"invalid UTF-8":         {[]v1alpha1.MessageFile{file("a\xffb", 1)}, false},
		"a name of 256 bytes":   {[]v1alpha1.MessageFile{file(strings.Repeat("n", 256), 0)}, false},
		"a repeated name":       {[]v1alpha1.MessageFile{file("a", 1), file("a", 1)}, false},
		"a file past its bound": {[]v1alpha1.MessageFile{file("a", v1alpha1.MaxFileBytes+1)}, false},
		"too many files":        {many, false},
		"a type with a newline": {[]v1alpha1.MessageFile{{Name: "a", Type: "text/plain\nx"}}, false},
		"files past the bound in all": {[]v1alpha1.MessageFile{
			file("a", v1alpha1.MaxFileBytes), file("b", v1alpha1.MaxFileBytes), file("c", v1alpha1.MaxFilesBytes-2*v1alpha1.MaxFileBytes+1),
		}, false},
	} {
		err := v1alpha1.CheckFiles(c.files)
		if c.ok {
			assert.NoError(t, err, label)
		} else {
			assert.Error(t, err, label)
		}
	}
}

func TestBodyLimit_IsLargerForAMessagesPutAlone(t *testing.T) {
	prefix := v1alpha1.Prefix + "/objects/Bot/mira"
	assert.EqualValues(t, v1alpha1.MaxMessageBody, v1alpha1.BodyLimit(http.MethodPut, prefix+"/messages/task-1"))
	for _, c := range [][2]string{
		{http.MethodGet, prefix + "/messages/task-1"},
		{http.MethodPut, prefix},
		{http.MethodPut, prefix + "/tools/t"},
		{http.MethodPut, prefix + "/messages/task-1/x"},
		{http.MethodPut, v1alpha1.Prefix + "/bindings/x"},
	} {
		assert.EqualValues(t, v1alpha1.MaxBody, v1alpha1.BodyLimit(c[0], c[1]), c[0]+" "+c[1])
	}
}

func TestDecodeNewMessage_CountsTheFilesBeforeItDecodesAny(t *testing.T) {
	eleven := `{"content":"x","files":[` + strings.Repeat(`"not base64 or a file",`, 10) + `"last"]}`

	_, err := v1alpha1.DecodeNewMessage([]byte(eleven))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "at most 10 files", "the count is refused before a file is read")
	assert.NotContains(t, err.Error(), "is not a file")
}

func TestDecodeNewMessage_ReadsContentEnvironmentAndFilesAndIgnoresWhatItDoesNotKnow(t *testing.T) {
	got, err := v1alpha1.DecodeNewMessage([]byte(
		`{"content":"x","environment":{"A":"1"},"extra":true,"files":[{"name":"a","type":"t","data":"aGk="}]}`))

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.NewMessage{
		Content: "x", Environment: map[string]string{"A": "1"},
		Files: []v1alpha1.MessageFile{{Name: "a", Type: "t", Data: []byte("hi")}},
	}, got)
	_, err = v1alpha1.DecodeNewMessage([]byte(`{"files":[{"data":"!!"}]}`))
	assert.Error(t, err, "control: a file whose bytes are not base64 is refused")
}

func TestDecodeNewMessage_ReadsTheConversationAndWhetherItAsksForASuggestion(t *testing.T) {
	got, err := v1alpha1.DecodeNewMessage([]byte(`{"content":"hi","suggest":true,"conversation":"c","earlier":"e"}`))
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.NewMessage{Content: "hi", Suggest: true, Conversation: "c", Earlier: "e"}, got)
}
