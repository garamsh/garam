//go:build darwin && cgo

package secretservice

/*
#cgo LDFLAGS: -framework CoreFoundation -framework Security
#include <stdlib.h>
#include <string.h>
#include <CoreFoundation/CoreFoundation.h>
#include <Security/Security.h>

// garamQuery names one generic password of the app's, which iCloud does
// not carry to another Mac. It is NULL where a string is not UTF-8.
static CFMutableDictionaryRef garamQuery(const char *service, const char *account) {
	CFStringRef s = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFStringRef a = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
	CFMutableDictionaryRef q = NULL;
	if (s != NULL && a != NULL) {
		q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
		CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
		CFDictionarySetValue(q, kSecAttrService, s);
		CFDictionarySetValue(q, kSecAttrAccount, a);
		CFDictionarySetValue(q, kSecAttrSynchronizable, kCFBooleanFalse);
	}
	if (s != NULL) CFRelease(s);
	if (a != NULL) CFRelease(a);
	return q;
}

static OSStatus garamGet(const char *service, const char *account, void **data, size_t *length) {
	CFMutableDictionaryRef q = garamQuery(service, account);
	if (q == NULL) return errSecParam;
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef found = NULL;
	OSStatus status = SecItemCopyMatching(q, &found);
	CFRelease(q);
	if (status != errSecSuccess) return status;
	*length = (size_t)CFDataGetLength((CFDataRef)found);
	*data = malloc(*length + 1);
	memcpy(*data, CFDataGetBytePtr((CFDataRef)found), *length);
	CFRelease(found);
	return errSecSuccess;
}

// garamSet writes over the item where there is one, which keeps what the
// person has allowed it, and adds it where there is none.
static OSStatus garamSet(const char *service, const char *account, const void *value, size_t length) {
	CFMutableDictionaryRef q = garamQuery(service, account);
	if (q == NULL) return errSecParam;
	CFDataRef data = CFDataCreate(NULL, (const UInt8 *)value, (CFIndex)length);
	CFMutableDictionaryRef change = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(change, kSecValueData, data);
	OSStatus status = SecItemUpdate(q, change);
	if (status == errSecItemNotFound) {
		CFDictionarySetValue(q, kSecValueData, data);
		status = SecItemAdd(q, NULL);
		if (status == errSecDuplicateItem) {
			CFDictionaryRemoveValue(q, kSecValueData);
			status = SecItemUpdate(q, change);
		}
	}
	CFRelease(change);
	CFRelease(data);
	CFRelease(q);
	return status;
}

static OSStatus garamDelete(const char *service, const char *account) {
	CFMutableDictionaryRef q = garamQuery(service, account);
	if (q == NULL) return errSecParam;
	OSStatus status = SecItemDelete(q);
	CFRelease(q);
	return status;
}
*/
import "C"

import (
	"context"
	"fmt"
	"unsafe"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrLocked is a Keychain the person did not let the app into.
var ErrLocked = errorx.New(errorx.KindUnavailable, "the Keychain is locked")

// Available answers nil: every Mac has a Keychain.
func Available() error { return nil }

// Locked answers false. A locked Keychain is one macOS itself asks the
// person to open, at the read or write that needs it.
func Locked() (bool, error) { return false, nil }

// Unlock does nothing, for the reason [Locked] answers false.
func Unlock(context.Context) error { return nil }

// Get reads the value under ref.
func Get(ref string) (string, error) {
	s, a := C.CString(service), C.CString(ref)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	var data unsafe.Pointer
	var length C.size_t
	if err := translate(C.garamGet(s, a, &data, &length)); err != nil {
		return "", err
	}
	defer C.free(data)
	return string(C.GoBytes(data, C.int(length))), nil
}

// Set keeps value under ref. An error holds no part of value.
func Set(ref, value string) error {
	s, a, v := C.CString(service), C.CString(ref), C.CBytes([]byte(value))
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	defer C.free(v)
	return translate(C.garamSet(s, a, v, C.size_t(len(value))))
}

// Delete forgets what ref holds, and answers ErrNotFound where it held
// nothing.
func Delete(ref string) error {
	s, a := C.CString(service), C.CString(ref)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	return translate(C.garamDelete(s, a))
}

// translate names what a status of the Security framework says of the
// Keychain.
func translate(status C.OSStatus) error {
	switch status {
	case C.errSecSuccess:
		return nil
	case C.errSecItemNotFound:
		return ErrNotFound
	case C.errSecUserCanceled, C.errSecAuthFailed, C.errSecInteractionNotAllowed:
		return ErrLocked
	}
	return errorx.New(errorx.KindUnavailable, fmt.Sprintf("the Keychain answered %d", int(status)))
}
