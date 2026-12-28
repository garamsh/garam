package store_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// What Linux has written stays where it is: these are the paths as every
// release there has had them.
func TestPath(t *testing.T) {
	home := func() (string, error) { return "/home/ada", nil }
	tests := []struct{ name, data, want string }{
		{"set", "/data", "/data/garam/desktop/hub.db"},
		{"unset", "", "/home/ada/.local/share/garam/desktop/hub.db"},
		{"relative", "data", "/home/ada/.local/share/garam/desktop/hub.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.Path(func(string) string { return tt.data }, home)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
