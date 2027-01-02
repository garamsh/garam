//go:build cgo

package holder

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"

	"github.com/Code-Hex/vz/v4"
)

// VM is a Machine of Virtualization.framework. The program that makes one
// carries com.apple.security.virtualization.
type VM struct {
	vm      *vz.VirtualMachine
	changed chan vz.VirtualMachineState
	forget  func()
	done    chan struct{}
	started sync.Once
}

// NewVM returns the machine of s, which nothing has started.
func NewVM(s Spec) (*VM, error) {
	c, err := configure(s)
	if err != nil {
		return nil, fmt.Errorf("make the machine of garam's Linux: %w", err)
	}
	if ok, err := c.Validate(); !ok || err != nil {
		return nil, fmt.Errorf("make the machine of garam's Linux: macOS does not take it: %w", err)
	}
	vm, err := vz.NewVirtualMachine(c)
	if err != nil {
		return nil, fmt.Errorf("make the machine of garam's Linux: %w", err)
	}
	m := &VM{vm: vm, changed: make(chan vz.VirtualMachineState, 1), done: make(chan struct{})}
	if m.forget, err = vm.StateChangedNotify(m.changed); err != nil {
		return nil, fmt.Errorf("follow the machine of garam's Linux: %w", err)
	}
	return m, nil
}

func configure(s Spec) (*vz.VirtualMachineConfiguration, error) {
	loader, err := vz.NewLinuxBootLoader(s.Kernel, vz.WithInitrd(s.Initrd), vz.WithCommandLine(s.CommandLine))
	if err != nil {
		return nil, fmt.Errorf("read the kernel: %w", err)
	}
	c, err := vz.NewVirtualMachineConfiguration(loader, uint(max(s.CPUs, 1)), s.Memory) //nolint:gosec // at least 1
	if err != nil {
		return nil, err
	}
	var disks []vz.StorageDeviceConfiguration
	for _, d := range []struct {
		path, name string
		only       bool
	}{{s.System, "", true}, {s.Programs, programsDisk, true}, {s.Work, workDisk, false}, {s.Logins, loginsDisk, false}} {
		disk, err := diskOf(d.path, d.name, d.only)
		if err != nil {
			return nil, fmt.Errorf("open the disk %s: %w", d.path, err)
		}
		disks = append(disks, disk)
	}
	c.SetStorageDevicesVirtualMachineConfiguration(disks)

	// The system's own address translation: nothing comes in by it from
	// the network the PC is on. The PC itself, and its other machines on
	// that translation, may reach the Linux, where nothing listens.
	nat, err := vz.NewNATNetworkDeviceAttachment()
	if err != nil {
		return nil, err
	}
	network, err := vz.NewVirtioNetworkDeviceConfiguration(nat)
	if err != nil {
		return nil, err
	}
	c.SetNetworkDevicesVirtualMachineConfiguration([]*vz.VirtioNetworkDeviceConfiguration{network})
	socket, err := vz.NewVirtioSocketDeviceConfiguration()
	if err != nil {
		return nil, err
	}
	c.SetSocketDevicesVirtualMachineConfiguration([]vz.SocketDeviceConfiguration{socket})
	entropy, err := vz.NewVirtioEntropyDeviceConfiguration()
	if err != nil {
		return nil, err
	}
	c.SetEntropyDevicesVirtualMachineConfiguration([]*vz.VirtioEntropyDeviceConfiguration{entropy})
	balloon, err := vz.NewVirtioTraditionalMemoryBalloonDeviceConfiguration()
	if err != nil {
		return nil, err
	}
	c.SetMemoryBalloonDevicesVirtualMachineConfiguration([]vz.MemoryBalloonDeviceConfiguration{balloon})
	var said *os.File
	if s.Console != nil {
		said = s.Console.in
	}
	console, err := vz.NewFileHandleSerialPortAttachment(nil, said)
	if err != nil {
		return nil, err
	}
	serial, err := vz.NewVirtioConsoleDeviceSerialPortConfiguration(console)
	if err != nil {
		return nil, err
	}
	c.SetSerialPortsVirtualMachineConfiguration([]*vz.VirtioConsoleDeviceSerialPortConfiguration{serial})
	return c, nil
}

// diskOf is the disk image at path. What the Linux was told is on the disk
// is there after a power cut too. The PC caches it, whatever macOS would
// choose: uncached reads have given a Linux wrong bytes while memory was
// short, and broke its file system (lima-vm/lima#1957, utmapp/UTM#4840).
func diskOf(path, name string, readOnly bool) (*vz.VirtioBlockDeviceConfiguration, error) {
	image, err := vz.NewDiskImageStorageDeviceAttachmentWithCacheAndSync(path, readOnly,
		vz.DiskImageCachingModeCached, vz.DiskImageSynchronizationModeFull)
	if err != nil {
		return nil, err
	}
	disk, err := vz.NewVirtioBlockDeviceConfiguration(image)
	if err != nil || name == "" {
		return disk, err
	}
	return disk, disk.SetBlockDeviceIdentifier(name)
}

// Start implements Machine.
func (m *VM) Start(context.Context) error {
	err := m.vm.Start()
	m.started.Do(func() { go m.follow() })
	return err
}

// follow closes done once the machine runs no more.
func (m *VM) follow() {
	defer close(m.done)
	defer m.forget()
	for {
		// The state and not the word of a change, which may be of one before.
		if m.over() {
			return
		}
		<-m.changed
	}
}

// Connect implements Machine.
func (m *VM) Connect(ctx context.Context, port uint32) (net.Conn, error) {
	sockets := m.vm.SocketDevices()
	if len(sockets) == 0 {
		return nil, errors.New("garam's Linux has no socket to the PC")
	}
	c, err := sockets[0].ConnectContext(ctx, port)
	if err != nil {
		return nil, fmt.Errorf("reach garam's Linux: %w", err)
	}
	return c, nil
}

// TurnOff implements Machine: it presses the machine's power button.
func (m *VM) TurnOff() error {
	asked, err := m.vm.RequestStop()
	if err == nil && !asked {
		err = errors.New("the machine takes no word to turn off now")
	}
	return err
}

// Stop implements Machine. macOS refuses to stop one that runs no more.
func (m *VM) Stop() error {
	if m.over() {
		return nil
	}
	return m.vm.Stop()
}

func (m *VM) over() bool {
	s := m.vm.State()
	return s == vz.VirtualMachineStateStopped || s == vz.VirtualMachineStateError
}

// Done implements Machine.
func (m *VM) Done() <-chan struct{} { return m.done }
