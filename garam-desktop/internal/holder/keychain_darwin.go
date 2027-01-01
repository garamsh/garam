//go:build cgo

package holder

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

// The query names no access group, so the item is in the first that the
// program's signature entitles it to, and one it is not entitled to is
// not found.
static CFMutableDictionaryRef garamKeyQuery(void) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, CFSTR("sh.garam.desktop.linux"));
	CFDictionarySetValue(q, kSecAttrAccount, CFSTR("logins"));
	CFDictionarySetValue(q, kSecUseDataProtectionKeychain, kCFBooleanTrue);
	return q;
}

// garamKeyRead copies at most size bytes of the key into out, and says
// in has how many the item holds.
static OSStatus garamKeyRead(void *out, size_t size, size_t *has) {
	CFMutableDictionaryRef q = garamKeyQuery();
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
static OSStatus garamKeyAdd(const void *key, size_t size) {
	CFMutableDictionaryRef q = garamKeyQuery();
	CFDataRef data = CFDataCreate(NULL, key, (CFIndex)size);
	CFDictionarySetValue(q, kSecValueData, data);
	CFDictionarySetValue(q, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly);
	CFDictionarySetValue(q, kSecAttrLabel, CFSTR("garam: key of the engines' logins"));
	OSStatus status = SecItemAdd(q, NULL);
	CFRelease(data);
	CFRelease(q);
	return status;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// Keychain keeps the key in the data protection keychain, which gives
// it to garam's signed programs and to no other (ADR-0477 decision 38).
// A program without that signature gets an error, and no key.
type Keychain struct{}

// Read implements Keys.
func (Keychain) Read() ([]byte, error) {
	var has C.size_t
	// One byte more than a key shows an item that is longer.
	b := make([]byte, keySize+1)
	switch status := C.garamKeyRead(unsafe.Pointer(&b[0]), C.size_t(len(b)), &has); status {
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
	switch status := C.garamKeyAdd(unsafe.Pointer(&key[0]), C.size_t(len(key))); status {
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
