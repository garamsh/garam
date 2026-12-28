//go:build darwin && cgo

package secretservice

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework CoreFoundation -framework Security
#define __STDC_WANT_LIB_EXT1__ 1
#include <stdlib.h>
#include <string.h>
#include <CoreFoundation/CoreFoundation.h>
#include <Security/Security.h>

// garamFree overwrites a value's bytes and frees them.
static void garamFree(void *data, size_t length) {
	if (data == NULL) return;
	memset_s(data, length, 0, length);
	free(data);
}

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
	if (*data == NULL) {
		CFRelease(found);
		return errSecAllocate;
	}
	memcpy(*data, CFDataGetBytePtr((CFDataRef)found), *length);
	CFRelease(found);
	return errSecSuccess;
}

// garamOwn says whether every list of who may read the item holds this
// app and no other: 1 where so, 0 where another app or any app may, as
// an item another program made first can be.
static int garamOwn(SecKeychainItemRef item) {
	SecAccessRef access = NULL;
	SecTrustedApplicationRef self = NULL;
	CFDataRef mine = NULL;
	CFArrayRef lists = NULL;
	int own = 0;
	if (SecKeychainItemCopyAccess(item, &access) != errSecSuccess) goto done;
	if (SecTrustedApplicationCreateFromPath(NULL, &self) != errSecSuccess) goto done;
	if (SecTrustedApplicationCopyData(self, &mine) != errSecSuccess) goto done;
	lists = SecAccessCopyMatchingACLList(access, kSecACLAuthorizationDecrypt);
	if (lists == NULL || CFArrayGetCount(lists) == 0) goto done;
	own = 1;
	for (CFIndex i = 0; own && i < CFArrayGetCount(lists); i++) {
		CFArrayRef apps = NULL;
		CFStringRef description = NULL;
		SecKeychainPromptSelector selector = 0;
		SecACLRef acl = (SecACLRef)CFArrayGetValueAtIndex(lists, i);
		if (SecACLCopyContents(acl, &apps, &description, &selector) != errSecSuccess) {
			own = 0;
		} else if (apps == NULL) {
			own = 0;
		} else {
			for (CFIndex j = 0; own && j < CFArrayGetCount(apps); j++) {
				CFDataRef other = NULL;
				SecTrustedApplicationRef app = (SecTrustedApplicationRef)CFArrayGetValueAtIndex(apps, j);
				own = SecTrustedApplicationCopyData(app, &other) == errSecSuccess && CFEqual(mine, other);
				if (other != NULL) CFRelease(other);
			}
		}
		if (apps != NULL) CFRelease(apps);
		if (description != NULL) CFRelease(description);
	}
done:
	if (lists != NULL) CFRelease(lists);
	if (mine != NULL) CFRelease(mine);
	if (self != NULL) CFRelease(self);
	if (access != NULL) CFRelease(access);
	return own;
}

// garamLoose says whether there is an item under the query that others
// than this app may read.
static int garamLoose(CFDictionaryRef query) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutableCopy(NULL, 0, query);
	CFDictionarySetValue(q, kSecReturnRef, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef item = NULL;
	OSStatus status = SecItemCopyMatching(q, &item);
	CFRelease(q);
	if (status != errSecSuccess) return 0;
	int loose = !garamOwn((SecKeychainItemRef)item);
	CFRelease(item);
	return loose;
}

static int garamIsLoose(const char *service, const char *account) {
	CFMutableDictionaryRef q = garamQuery(service, account);
	if (q == NULL) return 0;
	int loose = garamLoose(q);
	CFRelease(q);
	return loose;
}

// garamSet writes over the item where there is one, which keeps what the
// person has allowed it, and adds it where there is none. An item others
// may read is removed first, so no value is written where they can.
static OSStatus garamSet(const char *service, const char *account, const void *value, size_t length) {
	CFMutableDictionaryRef q = garamQuery(service, account);
	if (q == NULL) return errSecParam;
	CFDataRef data = CFDataCreate(NULL, (const UInt8 *)value, (CFIndex)length);
	CFMutableDictionaryRef change = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(change, kSecValueData, data);
	OSStatus status = errSecItemNotFound;
	if (garamLoose(q)) {
		status = SecItemDelete(q);
		if (status == errSecSuccess) status = errSecItemNotFound;
	} else {
		status = SecItemUpdate(q, change);
	}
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

// asked holds back the Keychain after the person refused its prompt.
var asked gate

// Locked answers true once the person refused the Keychain's prompt. A
// locked Keychain is otherwise one macOS itself asks the person to open,
// at the read or write that needs it.
func Locked() (bool, error) { return asked.refused(), nil }

// Unlock is the person's step: the next read or write asks them again.
func Unlock(context.Context) error {
	asked.open()
	return nil
}

// Get reads the value under ref.
func Get(ref string) (string, error) {
	s, a := C.CString(service), C.CString(ref)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	var data unsafe.Pointer
	var length C.size_t
	if err := asked.pass(ErrLocked, func() error { return translate(C.garamGet(s, a, &data, &length)) }); err != nil {
		return "", err
	}
	defer C.garamFree(data, length)
	return string(C.GoBytes(data, C.int(length))), nil
}

// Set keeps value under ref. An error holds no part of value.
func Set(ref, value string) error {
	s, a, v := C.CString(service), C.CString(ref), C.CBytes([]byte(value))
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	defer C.garamFree(v, C.size_t(len(value)))
	return asked.pass(ErrLocked, func() error { return translate(C.garamSet(s, a, v, C.size_t(len(value)))) })
}

// Delete forgets what ref holds, and answers ErrNotFound where it held
// nothing.
func Delete(ref string) error {
	s, a := C.CString(service), C.CString(ref)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	return asked.pass(ErrLocked, func() error { return translate(C.garamDelete(s, a)) })
}

// loose says whether others than this app may read the item of ref.
func loose(ref string) bool {
	s, a := C.CString(service), C.CString(ref)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	return C.garamIsLoose(s, a) != 0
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
