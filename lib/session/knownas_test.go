package session_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/session"
)

func TestKnownAs_FillsInWhoASignInDidNotKeepAndNothingElse(t *testing.T) {
	for name, c := range map[string]struct {
		held *session.Entry
		want string
	}{
		"a sign-in that kept nobody": {held: &session.Entry{RefreshToken: "r"}, want: "grn:user/sam"},
		"one that did":               {held: &session.Entry{RefreshToken: "r", Person: "grn:user/eve"}, want: "grn:user/eve"},
		"nobody signed in":           {held: &session.Entry{Org: "acme"}},
		"no entry":                   {},
	} {
		t.Run(name, func(t *testing.T) {
			s := session.New(session.App{}, "https://garam.example", t.TempDir()+"/credentials", nil)
			require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
				if c.held != nil {
					f.Endpoints[s.Endpoint] = c.held
				}
				return true, nil
			}))

			require.NoError(t, s.KnownAs("grn:user/sam"))

			got, err := s.Person()
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}
