// Package secretservice is the app's one way into the Secret Service
// keyring. go-keyring unlocks on every read and write, which puts the
// system's password prompt on the screen, so a locked keyring is told
// from its Locked property and refused here, and Unlock alone asks the
// person (ADR-0385).
package secretservice

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
	gokeyring "github.com/zalando/go-keyring"
	ss "github.com/zalando/go-keyring/secret_service"

	"github.com/garamsh/garam/lib/errorx"
)

// service is the Secret Service attribute every entry the app keeps
// carries, beside the reference as its user.
const service = "garam-desktop"

const (
	busName             = "org.freedesktop.secrets"
	servicePath         = "/org/freedesktop/secrets"
	unlockMethod        = "org.freedesktop.Secret.Service.Unlock"
	lockedProperty      = "org.freedesktop.Secret.Collection.Locked"
	promptInterface     = "org.freedesktop.Secret.Prompt"
	lockedError         = "org.freedesktop.Secret.Error.IsLocked"
	unknownServiceError = "org.freedesktop.DBus.Error.ServiceUnknown"
	busInterface        = "org.freedesktop.DBus"
	ownerChanged        = "NameOwnerChanged"
)

// notUnlocked starts go-keyring's error for an unlock prompt the owner
// dismissed, which it answers with no type of its own.
const notUnlocked = "failed to unlock correct collection"

var (
	// ErrNoKeyring is a computer where no Secret Service answers.
	ErrNoKeyring = errorx.New(errorx.KindUnavailable, "no Secret Service keyring answers")
	// ErrLocked is a keyring that is locked.
	ErrLocked = errorx.New(errorx.KindUnavailable, "the Secret Service keyring is locked")
	// ErrNotFound is a reference the keyring holds no value under.
	ErrNotFound = errorx.New(errorx.KindNotFound, "the keyring holds no value under the reference")
)

// Available answers ErrNoKeyring where no Secret Service answers: it
// opens a session and closes it, which asks for no unlocking.
func Available() error {
	svc, err := ss.NewSecretService()
	if err != nil {
		return errorx.Wrap(ErrNoKeyring, err.Error())
	}
	session, err := svc.OpenSession()
	if err != nil {
		return errorx.Wrap(ErrNoKeyring, err.Error())
	}
	if err := svc.Close(session); err != nil {
		return errorx.Wrap(ErrNoKeyring, err.Error())
	}
	return nil
}

// Locked reads whether the keyring is locked, which shows no prompt.
func Locked() (bool, error) {
	svc, err := ss.NewSecretService()
	if err != nil {
		return false, errorx.Wrap(ErrNoKeyring, err.Error())
	}
	value, err := svc.Object(busName, svc.GetLoginCollection().Path()).GetProperty(lockedProperty)
	var dbusErr dbus.Error
	if errors.As(err, &dbusErr) && dbusErr.Name == unknownServiceError {
		return false, errorx.Wrap(ErrNoKeyring, err.Error())
	}
	if err != nil {
		return false, errorx.Wrap(err, "read whether the keyring is locked")
	}
	locked, ok := value.Value().(bool)
	if !ok {
		return false, errorx.New(errorx.KindInternal, "the keyring's Locked property is not a boolean")
	}
	return locked, nil
}

// Reader returns read for one that reads again and again. Where no
// Secret Service has answered yet, its first ErrNoKeyring is final and
// read is not called again, as each call on a computer with no session
// bus starts dbus-launch. Once one has answered, its going away is an
// error of another kind.
func Reader(read func() (bool, error)) func() (bool, error) {
	var mu sync.Mutex
	var answered, none bool
	return func() (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		if none {
			return false, ErrNoKeyring
		}
		locked, err := read()
		switch {
		case err == nil:
			answered = true
		case errors.Is(err, ErrNoKeyring) && answered:
			return false, errorx.New(errorx.KindUnavailable, "the Secret Service keyring stopped answering")
		case errors.Is(err, ErrNoKeyring):
			none = true
		}
		return locked, err
	}
}

// asking is the prompt on the screen, shared by everyone who asks while
// it is there.
var asking struct {
	sync.Mutex
	prompt *prompt
}

type prompt struct {
	done chan struct{}
	err  error
}

// Unlock has the person unlock a locked keyring, with one prompt
// however many ask at once. It is for a step of the person's own, and
// the app's start. It answers ErrLocked where the keyring stays locked,
// and nil where it is open or where there is none to unlock.
func Unlock(ctx context.Context) error {
	asking.Lock()
	p := asking.prompt
	if p == nil {
		if locked, err := Locked(); err != nil || !locked {
			asking.Unlock()
			return nil
		}
		p = &prompt{done: make(chan struct{})}
		asking.prompt = p
		// The prompt is everyone's: one asker leaving does not end it.
		go func() {
			p.err = show()
			asking.Lock()
			asking.prompt = nil
			asking.Unlock()
			close(p.done)
		}()
	}
	asking.Unlock()
	select {
	case <-p.done:
		return p.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// show puts the unlock prompt on the screen and waits for it to end. It
// takes a connection of its own, so that no other signal is read as the
// prompt's answer.
func show() error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return errorx.Wrap(ErrLocked, err.Error())
	}
	defer func() { _ = conn.Close() }()
	svc, err := ss.NewSecretService()
	if err != nil {
		return errorx.Wrap(ErrLocked, err.Error())
	}
	// Watched from before the unlock, so that a keyring that goes away
	// with its prompt is not waited on for ever.
	err = conn.AddMatchSignal(dbus.WithMatchInterface(busInterface), dbus.WithMatchMember(ownerChanged),
		dbus.WithMatchArg(0, busName))
	if err != nil {
		return errorx.Wrap(ErrLocked, err.Error())
	}
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	var unlocked []dbus.ObjectPath
	var path dbus.ObjectPath
	err = conn.Object(busName, servicePath).
		Call(unlockMethod, 0, []dbus.ObjectPath{svc.GetLoginCollection().Path()}).
		Store(&unlocked, &path)
	if err != nil {
		return errorx.Wrap(ErrLocked, err.Error())
	}
	if path != "/" {
		if err := answered(conn, signals, path); err != nil {
			return errorx.Wrap(ErrLocked, err.Error())
		}
	}
	if locked, err := Locked(); err != nil || locked {
		return ErrLocked
	}
	return nil
}

// answered shows the prompt at path and returns once it completes, or
// with an error once the keyring's owner leaves the bus. It waits on the
// person for as long as they take.
func answered(conn *dbus.Conn, signals <-chan *dbus.Signal, path dbus.ObjectPath) error {
	err := conn.AddMatchSignal(dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(promptInterface))
	if err != nil {
		return err
	}
	if err := conn.Object(busName, path).Call(promptInterface+".Prompt", 0, "").Err; err != nil {
		return err
	}
	for signal := range signals {
		if signal.Path == path && signal.Name == promptInterface+".Completed" {
			return nil
		}
		if lostOwner(signal) {
			return errors.New("the keyring went away while its prompt was shown")
		}
	}
	return errors.New("the session bus closed while the prompt was shown")
}

// lostOwner reports whether signal says the keyring's name left the one
// that owned it.
func lostOwner(signal *dbus.Signal) bool {
	if signal.Name != busInterface+"."+ownerChanged || len(signal.Body) != 3 {
		return false
	}
	name, _ := signal.Body[0].(string)
	old, _ := signal.Body[1].(string)
	return name == busName && old != ""
}

// refuseLocked answers ErrLocked for a locked keyring, before go-keyring
// could prompt for it. Where the property cannot be read, the call goes
// on and answers for itself.
func refuseLocked() error {
	if locked, err := Locked(); err == nil && locked {
		return ErrLocked
	}
	return nil
}

// Get reads the value under ref.
func Get(ref string) (string, error) {
	if err := refuseLocked(); err != nil {
		return "", err
	}
	value, err := gokeyring.Get(service, ref)
	return value, translate(err, "")
}

// Set keeps value under ref. An error holds no part of value.
func Set(ref, value string) error {
	if err := refuseLocked(); err != nil {
		return err
	}
	return translate(gokeyring.Set(service, ref, value), value)
}

// Delete forgets what ref holds, and answers ErrNotFound where it held
// nothing.
func Delete(ref string) error {
	if err := refuseLocked(); err != nil {
		return err
	}
	return translate(gokeyring.Delete(service, ref), "")
}

// translate names what go-keyring's error says of the keyring, with
// value, where it is given, cut out of the text of one it cannot name.
func translate(err error, value string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gokeyring.ErrNotFound) {
		return ErrNotFound
	}
	var dbusErr dbus.Error
	if (errors.As(err, &dbusErr) && dbusErr.Name == lockedError) || strings.HasPrefix(err.Error(), notUnlocked) {
		return ErrLocked
	}
	if errors.As(err, &dbusErr) && dbusErr.Name == unknownServiceError {
		return ErrNoKeyring
	}
	text := err.Error()
	if value != "" {
		text = strings.ReplaceAll(text, value, "[secret]")
	}
	return errorx.New(errorx.KindUnavailable, text)
}
