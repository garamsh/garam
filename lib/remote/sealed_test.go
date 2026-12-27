package remote_test

import (
	"crypto/ecdh"
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

var sealed = flag.String("sealed", "", "a file in the form of envelopes.json that another implementation wrote")

// The vectors hold the other implementations to this one. This holds
// this one to them: garam-mobile/remote's gate writes the file and runs
// it (ADR-0461).
func TestOpen_WhatAnotherImplementationSealed(t *testing.T) {
	if *sealed == "" {
		t.Skip("set -sealed to the file of another implementation")
	}
	raw, err := os.ReadFile(*sealed)
	require.NoError(t, err)
	var file envelopeVectors
	require.NoError(t, json.Unmarshal(raw, &file))
	require.NotEmpty(t, file.Cases)

	// A file of envelopes between a phone and a PC has no browser to
	// leave.
	if len(file.Leaving.Document) > 0 {
		l, err := remote.ReadList(file.Account, file.Entries, []remote.Signed{file.Leaving})
		require.NoError(t, err)
		require.Len(t, l.Leavings(), 1)
	}
	l, err := remote.ReadList(file.Account, file.Entries, nil)
	require.NoError(t, err)
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			r := remote.Recipient{
				Account: file.Account, Self: tc.To, List: l,
				Key: func(number, suite int64) *ecdh.PrivateKey {
					return file.private(t, tc.To, number, suite)
				},
				Numbers: func(remote.Hash) *remote.Numbers { return nil },
			}
			taken, err := r.Open(tc.Envelope, tc.Now)
			require.NoError(t, err)
			word, err := taken.Word()
			require.NoError(t, err)
			got, err := word.Bytes()
			require.NoError(t, err)
			require.JSONEq(t, tc.Word, string(got))
		})
	}
}
