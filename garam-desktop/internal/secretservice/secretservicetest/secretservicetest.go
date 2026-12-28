// Package secretservicetest is a Secret Service on a session bus of the
// test's own, with one login collection that can be locked and a prompt
// the test answers. It never reaches the person's keyring or bus.
package secretservicetest

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
	ss "github.com/zalando/go-keyring/secret_service"
)

const (
	root       = dbus.ObjectPath("/org/freedesktop/secrets")
	collection = root + "/collection/login"
	session    = root + "/session/1"
	prompt     = root + "/prompt/1"

	serviceIface    = "org.freedesktop.Secret.Service"
	collectionIface = "org.freedesktop.Secret.Collection"
	itemIface       = "org.freedesktop.Secret.Item"
	promptIface     = "org.freedesktop.Secret.Prompt"
	propertiesIface = "org.freedesktop.DBus.Properties"
)

// config is a bus that starts no service of the computer's: it names no
// service folder, so no real keyring is activated on it.
const config = `<busconfig>
  <type>session</type>
  <listen>unix:tmpdir=%s</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>%s
  </policy>
</busconfig>`

// Fake is the Secret Service a test drives.
type Fake struct {
	conn *dbus.Conn

	mu      sync.Mutex
	locked  bool
	items   map[dbus.ObjectPath]item
	next    int
	unlocks int
	// prompts receives one value per prompt shown, and answers takes
	// what the person does with it.
	prompts chan struct{}
	answers chan bool
}

type item struct {
	attributes map[string]string
	value      []byte
}

// Start runs a bus and the Fake on it, and points the process's session
// bus at it for the test.
func Start(t *testing.T) *Fake {
	t.Helper()
	Bus(t)
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	f := &Fake{
		conn: conn, items: map[dbus.ObjectPath]item{},
		prompts: make(chan struct{}, 16), answers: make(chan bool, 16),
	}
	export := func(methods map[string]any, path dbus.ObjectPath, iface string) {
		if err := conn.ExportMethodTable(methods, path, iface); err != nil {
			t.Fatal(err)
		}
	}
	export(map[string]any{"OpenSession": f.openSession, "Unlock": f.unlock}, root, serviceIface)
	export(map[string]any{"Get": f.serviceProperty}, root, propertiesIface)
	export(map[string]any{"Close": func() *dbus.Error { return nil }}, session, "org.freedesktop.Secret.Session")
	export(map[string]any{"SearchItems": f.search, "CreateItem": f.create}, collection, collectionIface)
	export(map[string]any{"Get": f.collectionProperty}, collection, propertiesIface)
	export(map[string]any{"Prompt": f.show}, prompt, promptIface)
	reply, err := conn.RequestName("org.freedesktop.secrets", dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own the Secret Service's name: %v %v", reply, err)
	}
	return f
}

// Bus runs a bus with no Secret Service on it, and points the process's
// session bus at it for the test: a computer with no keyring.
func Bus(t *testing.T) {
	t.Helper()
	bus(t, "")
}

// BusRefusing is [Bus] where nobody may own name, as a session whose
// policy keeps the name from the app.
func BusRefusing(t *testing.T, name string) {
	t.Helper()
	bus(t, fmt.Sprintf("\n    <deny own=%q/>", name))
}

func bus(t *testing.T, policy string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "bus")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	file := filepath.Join(dir, "bus.conf")
	if err := os.WriteFile(file, fmt.Appendf(nil, config, dir, policy), 0o600); err != nil {
		t.Fatal(err)
	}
	daemon := exec.Command("dbus-daemon", "--config-file="+file, "--nofork", "--print-address")
	out, err := daemon.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// go-keyring keeps one connection for the process, which the next
		// test's bus must not find open.
		if conn, err := dbus.SessionBus(); err == nil {
			_ = conn.Close()
		}
		_ = daemon.Process.Kill()
		_ = daemon.Wait()
	})
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
}

// Lock locks the collection, as its owner does outside the app.
func (f *Fake) Lock() { f.set(true) }

// Open unlocks the collection, as its owner does outside the app.
func (f *Fake) Open() { f.set(false) }

func (f *Fake) set(locked bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locked = locked
}

// Unlocks is how many times an unlock was requested of a locked
// collection.
func (f *Fake) Unlocks() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.unlocks
}

// Prompts receives one value each time a prompt is put on the screen.
func (f *Fake) Prompts() <-chan struct{} { return f.prompts }

// Answer has the person unlock, or else dismiss, the prompt on the
// screen or the next one.
func (f *Fake) Answer(unlock bool) { f.answers <- unlock }

// Quit has the keyring leave the bus, as a daemon that dies does.
func (f *Fake) Quit() error {
	_, err := f.conn.ReleaseName("org.freedesktop.secrets")
	return err
}

// Return has a keyring that left the bus own its name again.
func (f *Fake) Return(t *testing.T) {
	t.Helper()
	reply, err := f.conn.RequestName("org.freedesktop.secrets", dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own the Secret Service's name again: %v %v", reply, err)
	}
}

// Values are the values held, by the reference of each.
func (f *Fake) Values() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]string{}
	for _, i := range f.items {
		out[i.attributes["username"]] = string(i.value)
	}
	return out
}

// Attributes are the attributes of every item held, which is how a
// reader finds an item again.
func (f *Fake) Attributes() []map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []map[string]string{}
	for _, i := range f.items {
		out = append(out, maps.Clone(i.attributes))
	}
	return out
}

var errLocked = dbus.NewError("org.freedesktop.Secret.Error.IsLocked", nil)

func (f *Fake) openSession(string, dbus.Variant) (dbus.Variant, dbus.ObjectPath, *dbus.Error) {
	return dbus.MakeVariant(""), session, nil
}

func (f *Fake) unlock(paths []dbus.ObjectPath) ([]dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.locked {
		return paths, "/", nil
	}
	f.unlocks++
	return []dbus.ObjectPath{}, prompt, nil
}

func (f *Fake) show(string) *dbus.Error {
	f.prompts <- struct{}{}
	go func() {
		unlock := <-f.answers
		unlocked := []dbus.ObjectPath{}
		if unlock {
			f.Open()
			unlocked = []dbus.ObjectPath{collection}
		}
		_ = f.conn.Emit(prompt, promptIface+".Completed", !unlock, dbus.MakeVariant(unlocked))
	}()
	return nil
}

func (f *Fake) serviceProperty(string, string) (dbus.Variant, *dbus.Error) {
	return dbus.MakeVariant([]dbus.ObjectPath{collection}), nil
}

func (f *Fake) collectionProperty(string, string) (dbus.Variant, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return dbus.MakeVariant(f.locked), nil
}

func (f *Fake) search(attributes map[string]string) ([]dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []dbus.ObjectPath{}
	for path, i := range f.items {
		if maps.Equal(i.attributes, attributes) {
			out = append(out, path)
		}
	}
	return out, nil
}

func (f *Fake) create(properties map[string]dbus.Variant, secret ss.Secret, _ bool) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	attributes, ok := properties[itemIface+".Attributes"].Value().(map[string]string)
	if !ok {
		return "", "", dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", nil)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.locked {
		return "", "", errLocked
	}
	var path dbus.ObjectPath
	for held, i := range f.items {
		if maps.Equal(i.attributes, attributes) {
			path = held
		}
	}
	if path == "" {
		f.next++
		path = dbus.ObjectPath(fmt.Sprintf("%s/%d", collection, f.next))
		if err := f.export(path); err != nil {
			return "", "", dbus.MakeFailedError(err)
		}
	}
	f.items[path] = item{attributes: attributes, value: secret.Value}
	return path, "/", nil
}

// export serves the item at path.
func (f *Fake) export(path dbus.ObjectPath) error {
	return f.conn.ExportMethodTable(map[string]any{
		"GetSecret": func(at dbus.ObjectPath) (ss.Secret, *dbus.Error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.locked {
				return ss.Secret{}, errLocked
			}
			return ss.NewSecret(at, string(f.items[path].value)), nil
		},
		"Delete": func() (dbus.ObjectPath, *dbus.Error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			delete(f.items, path)
			return "/", nil
		},
	}, path, itemIface)
}
