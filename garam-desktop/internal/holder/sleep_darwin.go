package holder

import (
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// What macOS says of the PC's sleep (IOKit/IOMessage.h). It waits for
// IOAllowPowerChange after the first two.
const (
	canSleep  = 0xe0000270
	willSleep = 0xe0000280
	hasWoken  = 0xe0000300
)

// power is IOKit's part in it, which outlives every caller: a callback of
// purego's is never given back.
var power struct {
	once     sync.Once
	err      error
	callback uintptr

	register func(refcon uintptr, port *uintptr, callback uintptr, notifier *uint32) uint32
	allow    func(root uint32, id uintptr) int32
	leave    func(notifier *uint32) int32
	close    func(root uint32) int32
	deliver  func(port, queue uintptr)
	forget   func(port uintptr)
	queue    func(label string, attributes uintptr) uintptr

	mu   sync.Mutex
	root uint32
	// will and woke are whom it tells. Neither is set while nobody asked.
	will, woke func()
}

func loadPower() {
	iokit, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		power.err = err
		return
	}
	purego.RegisterLibFunc(&power.register, iokit, "IORegisterForSystemPower")
	purego.RegisterLibFunc(&power.allow, iokit, "IOAllowPowerChange")
	purego.RegisterLibFunc(&power.leave, iokit, "IODeregisterForSystemPower")
	purego.RegisterLibFunc(&power.close, iokit, "IOServiceClose")
	purego.RegisterLibFunc(&power.deliver, iokit, "IONotificationPortSetDispatchQueue")
	purego.RegisterLibFunc(&power.forget, iokit, "IONotificationPortDestroy")
	purego.RegisterLibFunc(&power.queue, purego.RTLD_DEFAULT, "dispatch_queue_create")
	power.callback = purego.NewCallback(func(_ uintptr, _, message uint32, id uintptr) {
		power.mu.Lock()
		root, will, woke := power.root, power.will, power.woke
		power.mu.Unlock()
		said(message, will, woke, func() { power.allow(root, id) })
	})
}

// said hands on one word of macOS's. The PC waits for allow.
func said(message uint32, will, woke, allow func()) {
	switch message {
	case canSleep:
		allow()
	case willSleep:
		if will != nil {
			will()
		}
		allow()
	case hasWoken:
		if woke != nil {
			woke()
		}
	}
}

// Sleeps calls will before the PC sleeps, which waits for it, and woke once
// it woke, until stop is called. One asks at a time.
func Sleeps(will, woke func()) (stop func(), err error) {
	power.once.Do(loadPower)
	if power.err != nil {
		return nil, fmt.Errorf("follow the PC's sleep: %w", power.err)
	}
	power.mu.Lock()
	defer power.mu.Unlock()
	if power.root != 0 {
		return nil, errors.New("follow the PC's sleep: another does")
	}
	var port uintptr
	var notifier uint32
	if power.root = power.register(0, &port, power.callback, &notifier); power.root == 0 {
		return nil, errors.New("follow the PC's sleep: macOS does not tell this program")
	}
	power.will, power.woke = will, woke
	power.deliver(port, power.queue("sh.garam.holder.sleep", 0))
	return func() {
		power.mu.Lock()
		defer power.mu.Unlock()
		power.leave(&notifier)
		power.close(power.root)
		power.forget(port)
		power.root, power.will, power.woke = 0, nil, nil
	}, nil
}
