// Package caret finds the text cursor in the active app through Accessibility.
package caret

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	encodingUTF8 = 0x08000100
	valueCGRect  = 3
)

// Rect is in screen coordinates, the origin is at the top left.
type Rect struct{ X, Y, W, H float64 }

var (
	systemWide func() uintptr
	setTimeout func(element uintptr, seconds float32) int32
	copyAttr   func(element, attr uintptr, value *uintptr) int32
	copyParam  func(element, attr, param uintptr, value *uintptr) int32
	getValue   func(value uintptr, kind uint32, out unsafe.Pointer) bool
	newString  func(alloc uintptr, s string, encoding uint32) uintptr
	release    func(ref uintptr)

	loadOnce                              sync.Once
	loadErr                               error
	system                                uintptr
	attrFocused, attrRange, attrBoundsFor uintptr
)

func load() {
	ax, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_GLOBAL)
	if err != nil {
		loadErr = err
		return
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL)
	if err != nil {
		loadErr = err
		return
	}
	purego.RegisterLibFunc(&systemWide, ax, "AXUIElementCreateSystemWide")
	purego.RegisterLibFunc(&setTimeout, ax, "AXUIElementSetMessagingTimeout")
	purego.RegisterLibFunc(&copyAttr, ax, "AXUIElementCopyAttributeValue")
	purego.RegisterLibFunc(&copyParam, ax, "AXUIElementCopyParameterizedAttributeValue")
	purego.RegisterLibFunc(&getValue, ax, "AXValueGetValue")
	purego.RegisterLibFunc(&newString, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&release, cf, "CFRelease")

	system = systemWide()
	// Another app that hangs must not delay the recording.
	setTimeout(system, 0.2)
	attrFocused = newString(0, "AXFocusedUIElement", encodingUTF8)
	attrRange = newString(0, "AXSelectedTextRange", encodingUTF8)
	attrBoundsFor = newString(0, "AXBoundsForRange", encodingUTF8)
}

// Find returns the position of the text cursor. ok=false if the app does not report it.
func Find() (r Rect, ok bool) {
	loadOnce.Do(load)
	if loadErr != nil {
		return r, false
	}
	var element, textRange, bounds uintptr
	if copyAttr(system, attrFocused, &element) != 0 {
		return r, false
	}
	defer release(element)
	if copyAttr(element, attrRange, &textRange) != 0 {
		return r, false
	}
	defer release(textRange)
	if copyParam(element, attrBoundsFor, textRange, &bounds) != 0 {
		return r, false
	}
	defer release(bounds)
	// Some apps answer with an empty rectangle.
	if !getValue(bounds, valueCGRect, unsafe.Pointer(&r)) || r.H <= 0 {
		return r, false
	}
	return r, true
}
