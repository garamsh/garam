//go:build cgo

package holder

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

// garamGroups writes the keychain access groups that this program is
// signed for into out, each on a line of its own, and answers how many
// bytes they take, which is 0 where it has none or they do not fit.
static size_t garamGroups(char *out, size_t size) {
	SecTaskRef self = SecTaskCreateFromSelf(NULL);
	if (self == NULL) {
		return 0;
	}
	CFTypeRef groups = SecTaskCopyValueForEntitlement(self, CFSTR("keychain-access-groups"), NULL);
	CFRelease(self);
	if (groups == NULL) {
		return 0;
	}
	size_t at = 0;
	if (CFGetTypeID(groups) == CFArrayGetTypeID()) {
		for (CFIndex i = 0; i < CFArrayGetCount((CFArrayRef)groups); i++) {
			CFTypeRef group = CFArrayGetValueAtIndex((CFArrayRef)groups, i);
			if (CFGetTypeID(group) != CFStringGetTypeID() || !CFStringGetCString((CFStringRef)group, out + at, (CFIndex)(size - at), kCFStringEncodingUTF8)) {
				at = 0;
				break;
			}
			at += strlen(out + at);
			out[at++] = '\n';
			if (at >= size) {
				at = 0;
				break;
			}
		}
	}
	CFRelease(groups);
	return at;
}

static CFMutableDictionaryRef garamKeyQuery(const char *group) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, CFSTR("sh.garam.desktop.linux"));
	CFDictionarySetValue(q, kSecAttrAccount, CFSTR("logins"));
	CFDictionarySetValue(q, kSecUseDataProtectionKeychain, kCFBooleanTrue);
	CFStringRef named = CFStringCreateWithCString(NULL, group, kCFStringEncodingUTF8);
	CFDictionarySetValue(q, kSecAttrAccessGroup, named);
	CFRelease(named);
	return q;
}

// garamKeyRead copies at most size bytes of the key into out, and says
// in has how many the item holds.
static OSStatus garamKeyRead(const char *group, void *out, size_t size, size_t *has) {
	CFMutableDictionaryRef q = garamKeyQuery(group);
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFTypeRef data = NULL;
	OSStatus status = SecItemCopyMatching(q, &data);
	CFRelease(q);
	if (status != errSecSuccess) {
		return status;
	}
	*has = (size_t)CFDataGetLength((CFDataRef)data);
	memcpy(out, CFDataGetBytePtr((CFDataRef)data), *has < size ? *has : size);
	CFRelease(data);
	return errSecSuccess;
}

// The item stays on this Mac, and is there for a holder that starts at
// sign-in while the screen is locked again.
static OSStatus garamKeyAdd(const char *group, const void *key, size_t size) {
	CFMutableDictionaryRef q = garamKeyQuery(group);
	CFDataRef data = CFDataCreate(NULL, key, (CFIndex)size);
	CFDictionarySetValue(q, kSecValueData, data);
	CFDictionarySetValue(q, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly);
	CFDictionarySetValue(q, kSecAttrLabel, CFSTR("garam: key of the engines' logins"));
	OSStatus status = SecItemAdd(q, NULL);
	CFRelease(data);
	CFRelease(q);
	return status;
}
static OSStatus garamKeyRemove(const char *group) {
	CFMutableDictionaryRef q = garamKeyQuery(group);
	OSStatus status = SecItemDelete(q);
	CFRelease(q);
	return status;
}
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"
)

// Keychain keeps the key in the data protection keychain, which gives
// it to garam's signed programs and to no other (ADR-0477 decision 38).
// A program without that signature gets an error, and no key.
type Keychain struct{}

// group is the access group of the key, as the program's signature names
// it.
func group() (*C.char, error) {
	b := make([]byte, 4<<10)
	n := C.garamGroups((*C.char)(unsafe.Pointer(&b[0])), C.size_t(len(b)))
	name, err := loginsGroupOf(strings.Fields(string(b[:n])))
	if err != nil {
		return nil, err
	}
	return C.CString(name), nil
}

// Read implements Keys.
func (Keychain) Read() ([]byte, error) {
	named, err := group()
	if err != nil {
		return nil, err
	}
	defer C.free(unsafe.Pointer(named))
	var has C.size_t
	// One byte more than a key shows an item that is longer.
	b := make([]byte, keySize+1)
	switch status := C.garamKeyRead(named, unsafe.Pointer(&b[0]), C.size_t(len(b)), &has); status {
	case C.errSecSuccess:
		return b[:min(int(has), len(b))], nil
	case C.errSecItemNotFound:
		return nil, ErrNoKey
	default:
		return nil, keychainError(status)
	}
}

// Add implements Keys.
func (Keychain) Add(key []byte) error {
	if len(key) != keySize {
		return fmt.Errorf("a key of the logins has %d bytes and not %d", keySize, len(key))
	}
	named, err := group()
	if err != nil {
		return err
	}
	defer C.free(unsafe.Pointer(named))
	switch status := C.garamKeyAdd(named, unsafe.Pointer(&key[0]), C.size_t(len(key))); status {
	case C.errSecSuccess:
		return nil
	case C.errSecDuplicateItem:
		return ErrKeyThere
	default:
		return keychainError(status)
	}
}

// keychainError names status, as errSecMissingEntitlement, -34018, of a
// program that is not signed for the keychain.
func keychainError(status C.OSStatus) error {
	return fmt.Errorf("the keychain answers %d", int(status))
}

// Remove has no key kept, as where all that is of garam's Linux is
// removed.
func (Keychain) Remove() error {
	named, err := group()
	if err != nil {
		return err
	}
	defer C.free(unsafe.Pointer(named))
	if status := C.garamKeyRemove(named); status != C.errSecSuccess && status != C.errSecItemNotFound {
		return keychainError(status)
	}
	return nil
}
