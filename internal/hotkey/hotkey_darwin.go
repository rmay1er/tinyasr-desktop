package hotkey

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"

	"tinyasr-desktop/internal/i18n"
)

const (
	typeLeftMouse    = 1
	typeRightMouse   = 3
	typeKeyDown      = 10
	typeKeyUp        = 11
	typeFlagsChanged = 12
	typeTimeout      = 0xFFFFFFFE
	typeUserInput    = 0xFFFFFFFF
	fieldAutorepeat  = 8
	fieldKeycode     = 9
	fieldSourcePID   = 41
	keyEscape        = 53
)

var (
	tapCreate   func(tap, place, options uint32, mask uint64, callback, info uintptr) uintptr
	tapEnable   func(tap uintptr, enable bool)
	getField    func(event uintptr, field uint32) int64
	getFlags    func(event uintptr) uint64
	newSource   func(alloc, port uintptr, order int) uintptr
	currentLoop func() uintptr
	addSource   func(loop, source, mode uintptr)
	runLoop     func()
	commonModes uintptr
	loadOnce    sync.Once
	loadErr     error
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
	purego.RegisterLibFunc(&tapCreate, cg, "CGEventTapCreate")
	purego.RegisterLibFunc(&tapEnable, cg, "CGEventTapEnable")
	purego.RegisterLibFunc(&getField, cg, "CGEventGetIntegerValueField")
	purego.RegisterLibFunc(&getFlags, cg, "CGEventGetFlags")
	purego.RegisterLibFunc(&newSource, cf, "CFMachPortCreateRunLoopSource")
	purego.RegisterLibFunc(&currentLoop, cf, "CFRunLoopGetCurrent")
	purego.RegisterLibFunc(&addSource, cf, "CFRunLoopAddSource")
	purego.RegisterLibFunc(&runLoop, cf, "CFRunLoopRun")
	sym, err := purego.Dlsym(cf, "kCFRunLoopCommonModes")
	if err != nil {
		loadErr = err
		return
	}
	commonModes = deref(sym)
}

// Listener uses CGEventTap to report presses of the chosen shortcut to the Events channel.
type Listener struct {
	Events chan Event

	mu      sync.Mutex
	codes   []uint16
	pressed map[uint16]bool // which of the known keys are held now
	held    bool
	capture bool
	caught  []uint16 // what was pressed while choosing keys
	tap     uintptr

	inputs atomic.Uint64
}

func New(codes []uint16) *Listener {
	return &Listener{Events: make(chan Event, 16), codes: codes, pressed: map[uint16]bool{}}
}

// Capture: modifiers and F keys held together arrive as a Captured event
// as soon as the first of them is released. Esc cancels.
func (l *Listener) Capture() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cancelHeld()
	l.capture, l.caught = true, nil
}

// cancelHeld drops the recording when the release of the keys may never arrive. Under l.mu.
func (l *Listener) cancelHeld() {
	clear(l.pressed)
	if l.held {
		l.held = false
		l.send(Event{Kind: Cancel})
	}
}

// CancelCapture stops choosing keys without an event.
func (l *Listener) CancelCapture() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.capture = false
}

// Start creates the event tap. Without the Accessibility permission it returns an error.
func (l *Listener) Start() error {
	loadOnce.Do(load)
	if loadErr != nil {
		return loadErr
	}
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		const mask = 1<<typeLeftMouse | 1<<typeRightMouse | 1<<typeKeyDown | 1<<typeKeyUp | 1<<typeFlagsChanged
		// a session tap, at the head of the queue, listen only
		tap := tapCreate(1, 0, 1, mask, purego.NewCallback(l.handle), 0)
		if tap == 0 {
			ready <- errors.New(i18n.T("нет доступа к клавиатуре (Accessibility)", "no keyboard access (Accessibility)"))
			return
		}
		l.tap = tap
		addSource(currentLoop(), newSource(0, tap, 0), commonModes)
		ready <- nil
		runLoop()
	}()
	return <-ready
}

func (l *Listener) handle(_ uintptr, typ uint32, event, _ uintptr) uintptr {
	if typ == typeTimeout || typ == typeUserInput {
		// The keys may have been released while the tap was off.
		l.mu.Lock()
		l.cancelHeld()
		l.mu.Unlock()
		tapEnable(l.tap, true)
		return event
	}
	// What we type ourselves must not count as a pressed key and cancel the recording.
	if getField(event, fieldSourcePID) == int64(os.Getpid()) {
		return event
	}
	if typ == typeLeftMouse || typ == typeRightMouse {
		l.inputs.Add(1)
		return event
	}
	code := uint16(getField(event, fieldKeycode))
	mask, isModifier := modifierFlags[code]
	var down bool
	switch {
	case typ == typeFlagsChanged && isModifier:
		down = getFlags(event)&mask != 0
	case typ == typeKeyDown:
		down = true
	case typ == typeKeyUp:
	default:
		return event
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if typ == typeKeyDown && !slices.Contains(l.codes, code) {
		l.inputs.Add(1)
	}
	// The flags carry the state of all modifiers: a missed release does not get stuck.
	if typ == typeFlagsChanged {
		flags := getFlags(event)
		for c, m := range modifierFlags {
			l.pressed[c] = flags&m != 0
		}
	} else {
		l.pressed[code] = down
	}

	_, known := keys[code]
	switch {
	case l.capture:
		l.collect(code, down, known)
	case slices.Contains(l.codes, code) && typ == typeKeyDown && getField(event, fieldAutorepeat) != 0:
		// Auto-repeat of a held F key does not start the recording again after a cancel.
	case slices.Contains(l.codes, code):
		all := !slices.ContainsFunc(l.codes, func(c uint16) bool { return !l.pressed[c] })
		if down && all && !l.held && l.hasRoom() {
			l.held = true
			l.send(Event{Kind: Down})
		} else if !down && l.held {
			l.held = false
			l.send(Event{Kind: Up})
		}
	case down && l.held:
		l.held = false
		l.send(Event{Kind: Cancel})
	}
	return event
}

// collect gathers the shortcut while choosing keys.
func (l *Listener) collect(code uint16, down, known bool) {
	switch {
	case down && code == keyEscape:
		l.capture = false
		l.send(Event{Kind: Captured, Codes: l.codes})
	case down && known && !slices.Contains(l.caught, code):
		l.caught = append(l.caught, code)
	case !down && slices.Contains(l.caught, code):
		sortCodes(l.caught)
		l.capture, l.codes = false, l.caught
		l.send(Event{Kind: Captured, Codes: l.codes})
	}
}

// Inputs counts mouse clicks and key presses, except the record keys and what we type ourselves.
func (l *Listener) Inputs() uint64 { return l.inputs.Load() }

// hasRoom reports whether Down may be sent. It keeps two slots free for
// Cancel and Captured: a lost Up or Cancel would leave the recording on. Under l.mu.
func (l *Listener) hasRoom() bool { return cap(l.Events)-len(l.Events) > 2 }

// send does not block: the callback of the event tap must answer quickly.
func (l *Listener) send(e Event) {
	select {
	case l.Events <- e:
	default:
	}
}
