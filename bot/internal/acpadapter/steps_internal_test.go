package acpadapter

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWrapped_TakesTheShellOffACommand(t *testing.T) {
	for line, want := range map[string]string{
		`/usr/bin/bash -lc 'echo oops; exit 3'`: `echo oops; exit 3`,
		`bash -c "echo 'a b' \"c\" \$HOME"`:     `echo 'a b' "c" $HOME`,
		`/bin/zsh -lc 'it'"'"'s'`:               `it's`,
		`bash -lc 'a'\''b'`:                     `a'b`,
		`sh -c ls`:                              `ls`,
		"bash -lc 'one\ntwo'":                   "one\ntwo",
		`bash -lc ''`:                           ``,
	} {
		words, ok := shellWords(line)
		assert.True(t, ok, line)
		command, ok := wrapped(words)
		assert.True(t, ok, line)
		assert.Equal(t, want, command, line)
	}
	// What cannot be undone stays as it is.
	for _, line := range []string{
		`bash -lc 'left open`,
		`bash -lc "echo $HOME"`,
		`bash -lc ls; rm x`,
		`bash -lc ls && true`,
		`bash -lc $(cat x)`,
		`bash -lc one two`,
		`python -c 'print(1)'`,
		`echo -c x`,
	} {
		words, _ := shellWords(line)
		_, ok := wrapped(words)
		assert.False(t, ok, line)
	}
}

func TestSince_TellsWhatIsNewOfAnOutputThatRepeats(t *testing.T) {
	assert.Equal(t, "c\n", since("a\nb\n", "a\nb\nc\n"))
	// The agent kept the latest alone, of lines that repeat.
	block := strings.Repeat("waiting\nstill\n", 100)
	assert.Equal(t, "done\n", since(block, block[len("waiting\nstill\n"):]+"done\n"))
	assert.Equal(t, "waiting\n", since(block, block[len("waiting\n"):]+"waiting\n"))
	assert.Equal(t, "new", since("old", "new"))
	assert.Empty(t, since("old", ""))
	assert.Empty(t, since(block, block), "nothing tells what of it is new")
}
