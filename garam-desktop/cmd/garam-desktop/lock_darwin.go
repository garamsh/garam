package main

import (
	"context"
	"sync"

	"github.com/ebitengine/purego"
)

// The functions of Core Graphics and Core Foundation that read the login
// session, called without cgo.
var coreSession struct {
	session      func() uintptr
	text         func(allocator uintptr, text string, encoding uint32) uintptr
	member       func(dictionary, key uintptr) uintptr
	kind         func(value uintptr) uintptr
	booleanKind  func() uintptr
	numberKind   func() uintptr
	booleanValue func(value uintptr) bool
	numberValue  func(value uintptr, numberType int, into *int32) bool
	release      func(value uintptr)
}

const (
	textUTF8  = 0x08000100
	numberInt = 9
)

// loadMac opens the two frameworks once, and says whether both opened.
var loadMac = sync.OnceValue(func() bool {
	graphics, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return false
	}
	foundation, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return false
	}
	purego.RegisterLibFunc(&coreSession.session, graphics, "CGSessionCopyCurrentDictionary")
	purego.RegisterLibFunc(&coreSession.text, foundation, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&coreSession.member, foundation, "CFDictionaryGetValue")
	purego.RegisterLibFunc(&coreSession.kind, foundation, "CFGetTypeID")
	purego.RegisterLibFunc(&coreSession.booleanKind, foundation, "CFBooleanGetTypeID")
	purego.RegisterLibFunc(&coreSession.numberKind, foundation, "CFNumberGetTypeID")
	purego.RegisterLibFunc(&coreSession.booleanValue, foundation, "CFBooleanGetValue")
	purego.RegisterLibFunc(&coreSession.numberValue, foundation, "CFNumberGetValue")
	purego.RegisterLibFunc(&coreSession.release, foundation, "CFRelease")
	return true
})

// screenLocked says whether the screen is locked: a phone's request opens no
// window then (ADR-0514).
func screenLocked(context.Context) bool { return readSessionLock().locked() }

func readSessionLock() sessionLock {
	if !loadMac() {
		return sessionLock{}
	}
	session := coreSession.session()
	if session == 0 {
		return sessionLock{}
	}
	defer coreSession.release(session)
	key := coreSession.text(0, "CGSSessionScreenIsLocked", textUTF8)
	if key == 0 {
		return sessionLock{}
	}
	defer coreSession.release(key)
	said := sessionLock{read: true}
	value := coreSession.member(session, key)
	if value == 0 {
		return said
	}
	said.named = true
	switch coreSession.kind(value) {
	case coreSession.booleanKind():
		said.known, said.set = true, coreSession.booleanValue(value)
	case coreSession.numberKind():
		var number int32
		said.known = coreSession.numberValue(value, numberInt, &number)
		said.set = number != 0
	}
	return said
}
