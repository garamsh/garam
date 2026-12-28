//go:build !darwin && !windows

package secretservice_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice/secretservicetest"
)

func TestKeyring_AnOpenOneKeepsReadsAndForgetsWithNoPrompt(t *testing.T) {
	fake := secretservicetest.Start(t)

	require.NoError(t, secretservice.Available())
	require.NoError(t, secretservice.Unlock(t.Context()))
	_, err := secretservice.Get("a")
	require.ErrorIs(t, err, secretservice.ErrNotFound)
	require.NoError(t, secretservice.Set("a", "one"))
	require.NoError(t, secretservice.Set("a", "two"))
	value, err := secretservice.Get("a")
	require.NoError(t, err)
	assert.Equal(t, "two", value)
	require.NoError(t, secretservice.Delete("a"))
	assert.ErrorIs(t, secretservice.Delete("a"), secretservice.ErrNotFound)

	assert.Zero(t, fake.Unlocks())
}

func TestKeyring_TheSharedSuiteHoldsOfASecretService(t *testing.T) {
	secretservicetest.Start(t)

	keyringSuite(t)
}

// What an earlier release kept is found by these two attributes, and a
// computer's keyring is the one place it lies: nothing is written to
// disk.
func TestKeyring_KeepsAnItemOfTheSameShapeAndNoFile(t *testing.T) {
	fake := secretservicetest.Start(t)
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, filepath.Join(home, name))
	}

	require.NoError(t, secretservice.Set("desktop-session/credentials", "value"))

	assert.Equal(t, []map[string]string{{"service": "garam-desktop", "username": "desktop-session/credentials"}},
		fake.Attributes())
	entries, err := os.ReadDir(home)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestKeyring_NoneIsNoKeyringAndNothingToUnlock(t *testing.T) {
	secretservicetest.Bus(t)

	assert.ErrorIs(t, secretservice.Available(), secretservice.ErrNoKeyring)
	assert.NoError(t, secretservice.Unlock(t.Context()))
	_, err := secretservice.Get("a")
	assert.ErrorIs(t, err, secretservice.ErrNoKeyring)
}

func TestKeyring_NoSessionBusIsNoKeyring(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "no-bus"))

	assert.ErrorIs(t, secretservice.Available(), secretservice.ErrNoKeyring)
}

func TestUnlock_DismissedNothingAsksAgainUntilThePersonDoes(t *testing.T) {
	fake := secretservicetest.Start(t)
	require.NoError(t, secretservice.Set("a", "kept"))
	fake.Lock()

	fake.Answer(false)
	require.ErrorIs(t, secretservice.Unlock(t.Context()), secretservice.ErrLocked)
	require.Equal(t, 1, fake.Unlocks())

	for range 3 {
		_, err := secretservice.Get("a")
		assert.ErrorIs(t, err, secretservice.ErrLocked)
		assert.ErrorIs(t, secretservice.Set("a", "other"), secretservice.ErrLocked)
		assert.ErrorIs(t, secretservice.Delete("a"), secretservice.ErrLocked)
		require.NoError(t, secretservice.Available())
	}
	assert.Equal(t, 1, fake.Unlocks(), "no call but Unlock asks")
	assert.Equal(t, map[string]string{"a": "kept"}, fake.Values())

	fake.Answer(true)
	require.NoError(t, secretservice.Unlock(t.Context()))
	assert.Equal(t, 2, fake.Unlocks())
	value, err := secretservice.Get("a")
	require.NoError(t, err)
	assert.Equal(t, "kept", value)
}

func TestUnlock_EveryoneAskingAtOnceSharesOnePrompt(t *testing.T) {
	fake := secretservicetest.Start(t)
	fake.Lock()
	var wg sync.WaitGroup
	answers := make([]error, 8)
	ask := func(i int) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			answers[i] = secretservice.Unlock(t.Context())
		}()
	}
	ask(0)
	<-fake.Prompts()
	for i := 1; i < len(answers); i++ {
		ask(i)
	}
	// One that gives up does not end the prompt the others wait on.
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, secretservice.Unlock(gone), context.Canceled)
	// The later asks have to be waiting when the prompt is answered.
	time.Sleep(200 * time.Millisecond)

	fake.Answer(true)
	wg.Wait()

	for _, err := range answers {
		assert.NoError(t, err)
	}
	assert.Equal(t, 1, fake.Unlocks())
}

func TestGet_UnlockedOutsideTheAppTheNextReadAnswers(t *testing.T) {
	fake := secretservicetest.Start(t)
	require.NoError(t, secretservice.Set("a", "kept"))
	fake.Lock()
	_, err := secretservice.Get("a")
	require.ErrorIs(t, err, secretservice.ErrLocked)

	fake.Open()

	value, err := secretservice.Get("a")
	require.NoError(t, err)
	assert.Equal(t, "kept", value)
	assert.Zero(t, fake.Unlocks())
}

func TestUnlock_AKeyringThatGoesAwayEndsItsPromptAndTheNextAskPromptsAgain(t *testing.T) {
	fake := secretservicetest.Start(t)
	fake.Lock()
	first := make(chan error, 1)
	go func() { first <- secretservice.Unlock(t.Context()) }()
	<-fake.Prompts()

	require.NoError(t, fake.Quit())

	select {
	case err := <-first:
		require.ErrorIs(t, err, secretservice.ErrLocked)
	case <-time.After(5 * time.Second):
		t.Fatal("the prompt of a keyring that went away is still waited on")
	}
	// The dead keyring's prompt takes an answer of its own, so that the
	// next one is the next prompt's.
	fake.Answer(false)
	fake.Return(t)
	fake.Answer(true)
	require.NoError(t, secretservice.Unlock(t.Context()))
	assert.Equal(t, 2, fake.Unlocks())
}

func TestReader_WithNoKeyringReadsOnceAndNoMore(t *testing.T) {
	reads := 0
	read := secretservice.Reader(func() (bool, error) {
		reads++
		return false, secretservice.ErrNoKeyring
	})

	for range 3 {
		_, err := read()
		assert.ErrorIs(t, err, secretservice.ErrNoKeyring)
	}

	assert.Equal(t, 1, reads)
}

func TestReader_AKeyringThatAnsweredAndWentAwayIsReadAgain(t *testing.T) {
	answers := []error{nil, secretservice.ErrNoKeyring, nil}
	read := secretservice.Reader(func() (bool, error) {
		err := answers[0]
		answers = answers[1:]
		return err == nil, err
	})

	_, err := read()
	require.NoError(t, err)
	_, err = read()
	require.Error(t, err)
	assert.NotErrorIs(t, err, secretservice.ErrNoKeyring)
	locked, err := read()
	require.NoError(t, err)
	assert.True(t, locked)
}

func TestLocked_ABusWithNoSecretServiceIsNoKeyring(t *testing.T) {
	secretservicetest.Bus(t)

	_, err := secretservice.Locked()

	assert.ErrorIs(t, err, secretservice.ErrNoKeyring)
}
