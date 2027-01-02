package holder

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A process without a console is told of a sign-out and a shutdown by
// its window alone (ADR-0477 decision 29). Windows ends one whose
// window is not seen where it has not answered in 5 seconds, which is
// the time the Linux has to end in order before the runs that hold it
// go.
const (
	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	// toldFirst is the highest of the levels that Windows leaves to a
	// program: those above are ended first, so this one hears of the end
	// before the runs of wsl.exe that it holds the Linux by are ended.
	toldFirst = 0x3ff

	sessionClass = "garam-linux-holder-session"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	registerClass    = user32.NewProc("RegisterClassExW")
	createWindow     = user32.NewProc("CreateWindowExW")
	defWindowProc    = user32.NewProc("DefWindowProcW")
	getMessage       = user32.NewProc("GetMessageW")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	postMessage      = user32.NewProc("PostMessageW")
	postQuitMessage  = user32.NewProc("PostQuitMessage")
	shutdownPriority = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessShutdownParameters")
)

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background windows.Handle
	menu, name                         *uint16
	smallIcon                          windows.Handle
}

type windowMessage struct {
	window         uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	point          [2]int32
	private        uint32
}

// session is the window of the process and whom it tells.
var session struct {
	once sync.Once
	err  error

	mu    sync.Mutex
	ends  func()
	inUse bool
}

func sessionProc(window, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmQueryEndSession:
		return 1
	case wmEndSession:
		session.mu.Lock()
		ends := session.ends
		session.mu.Unlock()
		// Windows may end the process once this returns.
		if wParam != 0 && ends != nil {
			ends()
		}
		return 0
	case wmDestroy:
		_, _, _ = postQuitMessage.Call(0)
		return 0
	}
	r, _, _ := defWindowProc.Call(window, message, wParam, lParam)
	return r
}

func registerSession() {
	name, err := windows.UTF16PtrFromString(sessionClass)
	if err != nil {
		session.err = err
		return
	}
	class := windowClass{proc: windows.NewCallback(sessionProc), name: name}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		session.err = err
	}
}

// SessionEnds calls ends where the person signs out or the PC shuts
// down, and has Windows wait until it returns, until stop is called.
// One asks at a time.
func SessionEnds(ends func()) (stop func(), err error) {
	session.once.Do(registerSession)
	if session.err != nil {
		return nil, fmt.Errorf("follow the end of the session: %w", session.err)
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if session.inUse {
		return nil, errors.New("follow the end of the session: another does")
	}
	if ok, _, err := shutdownPriority.Call(toldFirst, 0); ok == 0 {
		return nil, fmt.Errorf("be told first of the end of the session: %w", err)
	}
	name, err := windows.UTF16PtrFromString(sessionClass)
	if err != nil {
		return nil, err
	}
	made, over := make(chan uintptr, 1), make(chan struct{})
	var failed error
	go func() {
		defer close(over)
		// A window and its messages are of one thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		window, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
		if window == 0 {
			failed = err
		}
		made <- window
		if window == 0 {
			return
		}
		var m windowMessage
		for {
			if r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 { //nolint:gosec // a BOOL
				return
			}
			_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	window := <-made
	if window == 0 {
		return nil, fmt.Errorf("follow the end of the session: %w", failed)
	}
	session.ends, session.inUse = ends, true
	return func() {
		_, _, _ = postMessage.Call(window, wmClose, 0, 0)
		<-over
		session.mu.Lock()
		defer session.mu.Unlock()
		session.ends, session.inUse = nil, false
	}, nil
}
