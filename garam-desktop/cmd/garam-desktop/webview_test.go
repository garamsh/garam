package main

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebViewPresent(t *testing.T) {
	absent := errors.New("no such key")
	for name, tc := range map[string]struct {
		pc, person string
		want       bool
	}{
		"for the whole PC":   {pc: "141.0.3537.57", want: true},
		"for one person":     {person: "141.0.3537.57", want: true},
		"nowhere":            {},
		"an emptied install": {pc: "0.0.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			got := webViewPresent(func(wholePC bool, _ string) (string, error) {
				v := tc.person
				if wholePC {
					v = tc.pc
				}
				if v == "" {
					return "", absent
				}
				return v, nil
			})

			assert.Equal(t, tc.want, got)
		})
	}
}

func TestPackageDeclaresTheClassTheAppNames(t *testing.T) {
	manifest, err := os.ReadFile("../../packaging/windows/AppxManifest.xml")
	require.NoError(t, err)

	class := toastActivator[1 : len(toastActivator)-1]
	assert.Contains(t, string(manifest), `ToastActivatorCLSID="`+class+`"`)
	assert.Contains(t, string(manifest), `<com:Class Id="`+class+`" />`)
}
