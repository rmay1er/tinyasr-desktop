package hotkey

import "unsafe"

// deref reads the pointer at the address of a C symbol.
func deref(sym uintptr) uintptr {
	return **(**uintptr)(unsafe.Pointer(&sym))
}
