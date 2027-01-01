//go:build cgo

package linuxsetup

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=14.0
#cgo LDFLAGS: -framework ServiceManagement -framework Foundation -mmacosx-version-min=14.0
#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>
#include <stdlib.h>

static SMAppService *garamItem(const char *id) {
	return [SMAppService loginItemServiceWithIdentifier:[NSString stringWithUTF8String:id]];
}

static int garamItemStatus(const char *id) {
	@autoreleasepool {
		return (int)garamItem(id).status;
	}
}

// garamItemSet answers NULL, or why it was not done, which the caller
// frees.
static char *garamItemSet(const char *id, int on) {
	@autoreleasepool {
		NSError *error = nil;
		BOOL done = on ? [garamItem(id) registerAndReturnError:&error]
		               : [garamItem(id) unregisterAndReturnError:&error];
		if (done) {
			return NULL;
		}
		return strdup(error.localizedDescription.UTF8String ?: "it was refused");
	}
}
static void garamOpenLoginItems(void) {
	@autoreleasepool {
		[SMAppService openSystemSettingsLoginItems];
	}
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"unsafe"

	"github.com/garamsh/garam/garam-desktop/internal/holder"
)

// loginItem is the Item of SMAppService.
type loginItem struct{ id string }

// LoginItem is the login item of the program of the bundle ID id, which
// lies in this app.
func LoginItem(id string) Item { return loginItem{id} }

// What SMAppServiceStatus says.
const (
	itemEnabled          = 1
	itemRequiresApproval = 2
)

func (i loginItem) status() int {
	id := C.CString(i.id)
	defer C.free(unsafe.Pointer(id))
	return int(C.garamItemStatus(id))
}

func (i loginItem) set(on C.int) error {
	id := C.CString(i.id)
	defer C.free(unsafe.Pointer(id))
	if why := C.garamItemSet(id, on); why != nil {
		defer C.free(unsafe.Pointer(why))
		return errors.New(C.GoString(why))
	}
	return nil
}

// Register implements Item. One that the person is to allow is
// registered.
func (i loginItem) Register() error {
	if i.status() == itemEnabled {
		return nil
	}
	if err := i.set(1); err != nil && i.status() != itemRequiresApproval {
		return fmt.Errorf("have garam's Linux start at sign-in: %w", err)
	}
	return nil
}

// Unregister implements Item.
func (i loginItem) Unregister() error {
	if s := i.status(); s != itemEnabled && s != itemRequiresApproval {
		return nil
	}
	if err := i.set(0); err != nil {
		return fmt.Errorf("have garam's Linux start at sign-in no more: %w", err)
	}
	return nil
}

// Registered implements Item.
func (i loginItem) Registered() bool {
	s := i.status()
	return s == itemEnabled || s == itemRequiresApproval
}

// Blocked implements Item.
func (i loginItem) Blocked() bool { return i.status() == itemRequiresApproval }

// OpenLoginSettings opens the system's settings at the login items.
func OpenLoginSettings() error {
	C.garamOpenLoginItems()
	return nil
}

// OpenHolder has macOS run the holder's program that lies in this app.
func OpenHolder(ctx context.Context) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find the holder of garam's Linux: %w", err)
	}
	// The program is Contents/MacOS/garam-desktop of the app.
	path := filepath.Join(filepath.Dir(filepath.Dir(self)), "Library", "LoginItems", "garam-linux-holder.app")
	out, err := exec.CommandContext(ctx, "/usr/bin/open", "-g", path, "--args", holder.ByApp).CombinedOutput() //nolint:gosec // a program of this app
	if err != nil {
		return fmt.Errorf("run the holder of garam's Linux: %w: %s", err, out)
	}
	return nil
}
