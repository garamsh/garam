package hostworkspace

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBareOrigin_HoldsNoUserOrPassword(t *testing.T) {
	for address, want := range map[string]string{
		"https://user:pw@example.com/a/b.git":     "https://example.com/a/b.git",
		"https://token@example.com/a.git?x=token": "https://example.com/a.git",
		"ssh://git@example.com:22/a.git":          "ssh://example.com:22/a.git",
		"git@example.com:a/b.git":                 "example.com:a/b.git",
		"user:pw@example.com:a/b.git":             "example.com:a/b.git",
		"example.com:a/b.git":                     "example.com:a/b.git",
		"ext::sh -c touch% x":                     "",
		"file:///workspace/other":                 "",
		"/workspace/other":                        "",
		"../other":                                "",
		"https://%zz":                             "",
	} {
		assert.Equal(t, want, bareOrigin(address), "address %q", address)
	}
}

func TestChecked_ActsOnNoAnswerThatIsNoCommit(t *testing.T) {
	require.NoError(t, checked(strings.Repeat("a", 40), 1, nil))
	for _, base := range []string{"", "--move", "HEAD", strings.Repeat("a", 39), strings.Repeat("a", 40) + " x"} {
		assert.Error(t, checked(base, 1, nil), "%q", base)
	}
	assert.Error(t, checked(strings.Repeat("a", 40), -1, nil))
}

func TestCopies_LockInTheOrderOfTheNames(t *testing.T) {
	var c copies
	held := c.of("a")
	held.Lock()
	done := make(chan struct{})

	go func() {
		defer close(done)
		_, release, err := c.begin(t.Context(), "b", &c, "a")
		if err == nil {
			release()
		}
	}()

	assert.Never(t, func() bool {
		free := c.of("b").TryLock()
		if free {
			c.of("b").Unlock()
		}
		return !free
	}, 200*time.Millisecond, 10*time.Millisecond)
	held.Unlock()
	<-done
}
