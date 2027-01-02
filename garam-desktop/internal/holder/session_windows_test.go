package holder

import (
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestOnWindows_TheEndOfASessionIsWaitedFor(t *testing.T) {
	ending, ended := make(chan struct{}, 1), make(chan struct{})
	stop, err := SessionEnds(func() {
		ending <- struct{}{}
		<-ended
	})
	require.NoError(t, err)
	defer stop()
	name, err := windows.UTF16PtrFromString(sessionClass)
	require.NoError(t, err)
	window, _, err := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(name)), 0)
	require.NotZero(t, window, err)
	send := user32.NewProc("SendMessageW")

	answer, _, _ := send.Call(window, wmQueryEndSession, 0, 0)
	assert.NotZero(t, answer, "the sign-out is held back")
	// One that was called off ends nothing.
	_, _, _ = send.Call(window, wmEndSession, 0, 0)
	assert.Empty(t, ending)

	returned := make(chan struct{})
	go func() {
		_, _, _ = send.Call(window, wmEndSession, 1, 0)
		close(returned)
	}()
	<-ending
	select {
	case <-returned:
		t.Fatal("Windows was answered while the Linux had not ended")
	case <-time.After(200 * time.Millisecond):
	}
	close(ended)
	<-returned
}

func TestOnWindows_ThePCsSleepIsAskedAfter(t *testing.T) {
	var heard []string
	will, woke := func() { heard = append(heard, "will") }, func() { heard = append(heard, "woke") }
	for _, message := range []uint32{apmSuspend, apmResumeAutomatic, 0x7, 0xa} {
		said(message, will, woke)
	}
	assert.Equal(t, []string{"will", "woke"}, heard)

	stop, err := Sleeps(will, woke)
	require.NoError(t, err)
	_, err = Sleeps(will, woke)
	require.Error(t, err)
	stop()
}
