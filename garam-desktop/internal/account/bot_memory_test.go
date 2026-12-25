package account_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

func TestMemoryPage_SaysWhichPagesStayAndRefusesAnAnswerThatWouldLoseText(t *testing.T) {
	const empty = `{"properties":[],"views":[],"ownProperties":[]}`
	cases := map[string]struct {
		answer string
		held   bool
		fails  bool
	}{
		"text":            {answer: `{"id":"p","kind":"page","body":"one","sheet":` + empty + `}`},
		"empty text":      {answer: `{"id":"p","kind":"page","body":"","sheet":` + empty + `}`},
		"no text":         {answer: `{"id":"p","kind":"page","sheet":` + empty + `}`, fails: true},
		"a file":          {answer: `{"id":"p","kind":"file","sheet":` + empty + `}`, held: true},
		"another page":    {answer: `{"id":"q","kind":"page","body":"one","sheet":` + empty + `}`, fails: true},
		"a sheet's views": {answer: `{"id":"p","kind":"page","body":"","sheet":{"properties":[],"views":[{"id":"v"}]}}`, held: true},
		"a template":      {answer: `{"id":"p","kind":"page","body":"","sheet":{"properties":[],"views":[],"template":"x"}}`, held: true},
		"its own values": {
			answer: `{"id":"p","kind":"page","body":"","sheet":{"properties":[],"views":[],"ownProperties":[{"id":"a"}]}}`,
			held:   true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client, _ := botClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
				_, _ = fmt.Fprint(w, c.answer)
			})

			page, err := account.RegisteredBots{Client: client}.MemoryPage(t.Context(), "acme", "keeper", "p")

			assert.Equal(t, c.fails, err != nil, err)
			if !c.fails {
				require.NoError(t, err)
				assert.Equal(t, c.held, page.Held)
			}
		})
	}
}
