// Package paste inserts text into the active field: with ⌘V or by typing.
package paste

import (
	"sync"
	"time"
	"unicode/utf16"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

const (
	keyV         = 9
	keyBackspace = 51
	flagCommand  = 0x100000
)

// A keyboard event carries a limited number of UTF-16 units.
const maxUnits = 20

var (
	setString func(event uintptr, length int, units *uint16)
	createKey func(source uintptr, code uint16, down bool) uintptr
	setFlags  func(event uintptr, flags uint64)
	post      func(tap uint32, event uintptr)
	release   func(ref uintptr)
	loadOnce  sync.Once
	loadErr   error
)

func load() {
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_GLOBAL)
	if err != nil {
		loadErr = err
		return
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL)
	if err != nil {
		loadErr = err
		return
	}
	purego.RegisterLibFunc(&createKey, cg, "CGEventCreateKeyboardEvent")
	purego.RegisterLibFunc(&setString, cg, "CGEventKeyboardSetUnicodeString")
	purego.RegisterLibFunc(&setFlags, cg, "CGEventSetFlags")
	purego.RegisterLibFunc(&post, cg, "CGEventPost")
	purego.RegisterLibFunc(&release, cf, "CFRelease")
}

// Type types text into the active field without touching the clipboard.
func Type(text string) error {
	loadOnce.Do(load)
	if loadErr != nil {
		return loadErr
	}
	units := utf16.Encode([]rune(text))
	for len(units) > 0 {
		n := min(len(units), maxUnits)
		// Do not split a surrogate pair.
		if n < len(units) && utf16.IsSurrogate(rune(units[n-1])) && units[n-1] < 0xDC00 {
			n--
		}
		for _, down := range []bool{true, false} {
			ev := createKey(0, 0, down)
			// No modifiers: the record key is held at this moment.
			setFlags(ev, 0)
			setString(ev, n, &units[0])
			post(0, ev)
			release(ev)
		}
		units = units[n:]
		time.Sleep(3 * time.Millisecond)
	}
	return nil
}

// Erase deletes n characters before the cursor.
func Erase(n int) error {
	loadOnce.Do(load)
	if loadErr != nil {
		return loadErr
	}
	for range n {
		for _, down := range []bool{true, false} {
			ev := createKey(0, keyBackspace, down)
			// No modifiers: with ⌘ held the whole line would be erased.
			setFlags(ev, 0)
			post(0, ev)
			release(ev)
		}
		time.Sleep(time.Millisecond)
	}
	return nil
}

// Text pastes text and restores the previous text of the clipboard.
// Other clipboard content (images, files) is not restored.
func Text(text string) error {
	loadOnce.Do(load)
	if loadErr != nil {
		return loadErr
	}
	old := mygo.Clipboard.ReadText()
	mygo.Clipboard.WriteText(text)
	for _, down := range []bool{true, false} {
		ev := createKey(0, keyV, down)
		setFlags(ev, flagCommand)
		post(0, ev)
		release(ev)
	}
	if old != "" {
		// Give the app time to read the clipboard before it is restored.
		time.Sleep(500 * time.Millisecond)
		mygo.Clipboard.WriteText(old)
	}
	return nil
}
