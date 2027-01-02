//go:build darwin && cgo

package localauth

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=14.0
#cgo LDFLAGS: -framework LocalAuthentication -framework Foundation -mmacosx-version-min=14.0
#import <Foundation/Foundation.h>
#import <LocalAuthentication/LocalAuthentication.h>
#include <stdlib.h>

// GaramAsk is one question. The reply block holds it until macOS answers,
// also once the caller let it go.
@interface GaramAsk : NSObject {
@public
	LAContext *context;
	dispatch_semaphore_t answered;
	int code;
}
@end
@implementation GaramAsk
@end

static void *garamAsk(const char *reason) {
	@autoreleasepool {
		GaramAsk *ask = [GaramAsk new];
		ask->context = [LAContext new];
		// An earlier unlock of the Mac answers no question of the app's.
		ask->context.touchIDAuthenticationAllowableReuseDuration = 0;
		ask->answered = dispatch_semaphore_create(0);
		NSError *error = nil;
		if (![ask->context canEvaluatePolicy:LAPolicyDeviceOwnerAuthentication error:&error]) {
			ask->code = error != nil && error.code != 0 ? (int)error.code : (int)LAErrorNotInteractive;
			dispatch_semaphore_signal(ask->answered);
		} else {
			[ask->context evaluatePolicy:LAPolicyDeviceOwnerAuthentication
				localizedReason:[NSString stringWithUTF8String:reason] ?: @"garam"
				reply:^(BOOL confirmed, NSError *refusal) {
					if (confirmed) {
						ask->code = 0;
					} else {
						ask->code = refusal != nil && refusal.code != 0 ? (int)refusal.code : (int)LAErrorAuthenticationFailed;
					}
					dispatch_semaphore_signal(ask->answered);
				}];
		}
		return (__bridge_retained void *)ask;
	}
}

// garamWait answers 1 once the question is answered, its code in code.
static int garamWait(void *asked, int64_t nanoseconds, int *code) {
	@autoreleasepool {
		GaramAsk *ask = (__bridge GaramAsk *)asked;
		if (dispatch_semaphore_wait(ask->answered, dispatch_time(DISPATCH_TIME_NOW, nanoseconds)) != 0) {
			return 0;
		}
		dispatch_semaphore_signal(ask->answered);
		*code = ask->code;
		return 1;
	}
}

static void garamCancel(void *asked) {
	@autoreleasepool {
		[((__bridge GaramAsk *)asked)->context invalidate];
	}
}

static void garamRelease(void *asked) {
	@autoreleasepool {
		GaramAsk *ask = (__bridge_transfer GaramAsk *)asked;
		ask = nil;
	}
}
*/
import "C"

import (
	"context"
	"time"
	"unsafe"
)

// The build stops where a code is not what macOS calls it.
var (
	_ = [1]struct{}{}[C.LAErrorAuthenticationFailed-codeAuthenticationFailed]
	_ = [1]struct{}{}[C.LAErrorUserCancel-codeUserCancel]
	_ = [1]struct{}{}[C.LAErrorUserFallback-codeUserFallback]
	_ = [1]struct{}{}[C.LAErrorSystemCancel-codeSystemCancel]
	_ = [1]struct{}{}[C.LAErrorPasscodeNotSet-codePasscodeNotSet]
	_ = [1]struct{}{}[C.LAErrorAppCancel-codeAppCancel]
	_ = [1]struct{}{}[C.LAErrorNotInteractive-codeNotInteractive]
)

// New returns the Confirmer over this Mac's LocalAuthentication. language
// is "ko" where the question is to be worded in Korean.
func New(language func(context.Context) string) *Confirmer {
	return newConfirmer(ask, language)
}

type asked struct{ at unsafe.Pointer }

func ask(reason string) question {
	words := C.CString(reason)
	defer C.free(unsafe.Pointer(words))
	return asked{C.garamAsk(words)}
}

func (a asked) wait(d time.Duration) (int, bool) {
	var code C.int
	if C.garamWait(a.at, C.int64_t(d.Nanoseconds()), &code) == 0 {
		return 0, false
	}
	return int(code), true
}

func (a asked) cancel() { C.garamCancel(a.at) }

func (a asked) release() { C.garamRelease(a.at) }
