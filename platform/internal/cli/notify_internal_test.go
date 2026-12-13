package cli

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNotifier_SendsNothingUnsetAndRefusesAHalfConfiguredServer holds
// ADR-0286: no SMTP setting sends no mail, the address and the sender
// come together, and the password comes from a file.
func TestNotifier_SendsNothingUnsetAndRefusesAHalfConfiguredServer(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	set := func(addr, from, user, file, tls string) {
		t.Setenv(string(envSMTPAddr), addr)
		t.Setenv(string(envSMTPFrom), from)
		t.Setenv(string(envSMTPUsername), user)
		t.Setenv(string(envSMTPPasswordFile), file)
		t.Setenv(string(envSMTPTLS), tls)
	}
	password := filepath.Join(t.TempDir(), "pw")
	require.NoError(t, os.WriteFile(password, []byte("secret\n"), 0o600))

	set("", "", "", "", "")
	n, err := notifier(nil, log)
	require.NoError(t, err)
	assert.Nil(t, n, "nothing set sends no mail")

	set("mail.example.com:587", "garam@example.com", "u", password, "")
	n, err = notifier(nil, log)
	require.NoError(t, err)
	assert.NotNil(t, n)

	for name, args := range map[string][5]string{
		"an address without a sender":    {"mail.example.com:587", "", "", "", ""},
		"a sender without an address":    {"", "garam@example.com", "", "", ""},
		"a username without a password":  {"mail.example.com:587", "garam@example.com", "u", "", ""},
		"a password file that is absent": {"mail.example.com:587", "garam@example.com", "u", filepath.Join(t.TempDir(), "none"), ""},
		"a security it does not know":    {"mail.example.com:587", "garam@example.com", "", "", "ssl"},
		"credentials in the clear":       {"mail.example.com:25", "garam@example.com", "u", password, "none"},
	} {
		t.Run(name, func(t *testing.T) {
			set(args[0], args[1], args[2], args[3], args[4])
			_, err := notifier(nil, log)
			assert.Error(t, err)
		})
	}
}
