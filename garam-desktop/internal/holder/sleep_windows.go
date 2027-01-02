package holder

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What Windows says of the PC's sleep (WinUser.h). It says that it woke by
// itself after every sleep, and once more where the person is there.
const (
	apmSuspend         = 0x4
	apmResumeAutomatic = 0x12
	deviceCallback     = 2
)

var (
	powrprof   = windows.NewLazySystemDLL("powrprof.dll")
	register   = powrprof.NewProc("PowerRegisterSuspendResumeNotification")
	unregister = powrprof.NewProc("PowerUnregisterSuspendResumeNotification")
)

// power is whom the one callback tells, which Windows never gives back.
var power struct {
	once     sync.Once
	callback uintptr

	mu         sync.Mutex
	will, woke func()
	parameters struct{ callback, context uintptr }
}

// said hands on one word of Windows's.
func said(message uint32, will, woke func()) {
	switch {
	case message == apmSuspend && will != nil:
		will()
	case message == apmResumeAutomatic && woke != nil:
		woke()
	}
}

// Sleeps calls will before the PC sleeps, which waits for it a moment, and
// woke once it woke, until stop is called. One asks at a time.
func Sleeps(will, woke func()) (stop func(), err error) {
	power.once.Do(func() {
		power.callback = windows.NewCallback(func(_, message, _ uintptr) uintptr {
			power.mu.Lock()
			will, woke := power.will, power.woke
			power.mu.Unlock()
			said(uint32(message), will, woke) //nolint:gosec // a ULONG
			return 0
		})
	})
	power.mu.Lock()
	defer power.mu.Unlock()
	if power.will != nil {
		return nil, fmt.Errorf("follow the PC's sleep: another does")
	}
	if err := register.Find(); err != nil {
		return nil, fmt.Errorf("follow the PC's sleep: %w", err)
	}
	power.parameters.callback = power.callback
	var handle uintptr
	if code, _, _ := register.Call(deviceCallback, uintptr(unsafe.Pointer(&power.parameters)), uintptr(unsafe.Pointer(&handle))); code != 0 {
		return nil, fmt.Errorf("follow the PC's sleep: %w", windows.Errno(code))
	}
	power.will, power.woke = will, woke
	return func() {
		_, _, _ = unregister.Call(handle)
		power.mu.Lock()
		defer power.mu.Unlock()
		power.will, power.woke = nil, nil
	}, nil
}
