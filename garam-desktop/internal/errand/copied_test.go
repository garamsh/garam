package errand

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// letters is n letters no two windows of which are the same.
func letters(n int) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		b.WriteString(string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('A'+i/676%26)))
	}
	return b.String()[:n]
}

func TestCopied(t *testing.T) {
	soul := letters(200)
	spaced := strings.Join(strings.SplitAfter(soul[10:90], ""), " ")
	korean := strings.Repeat("가나다라마바사아자차", 7) + "하나둘셋넷다섯여섯"
	tests := []struct {
		name, text, source string
		let                []string
		length             int
		passage            string
	}{
		{name: "79 letters", text: "So: " + soul[10:89] + ".", source: soul},
		{name: "80 letters", text: "So: " + soul[10:90] + ".", source: soul, length: 80, passage: soul[10:90]},
		{name: "80 letters apart by spaces and marks", text: "- **" + spaced + "**", source: soul, length: 80, passage: spaced},
		{name: "80 letters over lines", text: soul[10:50] + "\n\n> " + soul[50:95], source: soul, length: 85,
			passage: soul[10:50] + "\n\n> " + soul[50:95]},
		{name: "the whole of it", text: soul, source: soul, length: 200, passage: soul},
		{name: "79 of a longer alphabet", text: korean, source: korean},
		{name: "80 of a longer alphabet", text: korean + "일", source: "! " + korean + " 일 이", length: 80, passage: korean + "일"},
		{name: "what the owner let", text: "x " + soul[10:100], source: soul, let: []string{soul[10:100]}},
		{name: "a part of what the owner let", text: soul[12:98], source: soul, let: []string{soul[10:100]}},
		{name: "more than the owner let", text: soul[10:101], source: soul, let: []string{soul[10:100]}, length: 91, passage: soul[10:101]},
		{name: "another part after what the owner let", text: soul[0:90] + "\n" + soul[100:190], source: soul,
			let: []string{soul[0:90]}, length: 90, passage: soul[100:190]},
		{name: "nothing", text: "", source: soul},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			passage, source, length := copied(tt.text, []plain{plainOf("other words"), plainOf(tt.source)}, tt.let)
			assert.Equal(t, tt.length, length)
			assert.Equal(t, strings.TrimSpace(tt.passage), passage)
			if length > 0 {
				assert.Equal(t, 1, source)
			}
		})
	}
}
