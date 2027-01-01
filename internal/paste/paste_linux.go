// Package paste inserts text into the active field.
package paste

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/godbus/dbus/v5"

	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/portal"
)

// Ways to paste.
const (
	KeysAuto  = "" // depends on the active app
	KeysPlain = "ctrl-v"
	KeysShift = "ctrl-shift-v"
)

const (
	keysymControl   = 0xffe3
	keysymShift     = 0xffe1
	keysymV         = 0x0076
	keysymBackspace = 0xff08
	keysymShiftV    = 0x0056
	keysymInsert    = 0xff63

	deviceKeyboard = 1
	keepForever    = 2 // persist_mode: the permission is valid until it is revoked

	tokenFile = "remote-desktop-token"
)

var (
	mu  sync.Mutex
	dir string

	// Replaced in tests.
	readClipboard  = systemRead
	writeClipboard = systemWrite
	currentApp     = activeApp
	latinLayout    = systemLatinLayout
)

// Init sets the folder where the granted permission is stored.
func Init(dataDir string) { dir = dataDir }

// keyboard is a session in which keys can be pressed.
type keyboard struct {
	conn    *portal.Conn
	session dbus.ObjectPath
}

// open starts a session. Without a stored permission the system asks the user.
func open(ctx context.Context) (*keyboard, error) {
	c, err := portal.Open()
	if err != nil {
		return nil, err
	}
	k, err := start(ctx, c)
	if err != nil {
		c.Close()
		if errors.Is(err, portal.ErrDenied) {
			return nil, errors.New(i18n.T("нет разрешения на ввод текста", "no permission to paste text"))
		}
		return nil, err
	}
	return k, nil
}

func start(ctx context.Context, c *portal.Conn) (*keyboard, error) {
	if c.Version(portal.RemoteDesktop) == 0 {
		return nil, errors.New(i18n.T("рабочий стол не разрешает ввод в другие окна", "this desktop does not let apps paste into other windows"))
	}
	session, err := c.Session(ctx, portal.RemoteDesktop)
	if err != nil {
		return nil, err
	}
	opts := portal.Options{
		"types":        dbus.MakeVariant(uint32(deviceKeyboard)),
		"persist_mode": dbus.MakeVariant(uint32(keepForever)),
	}
	if token := loadToken(); token != "" {
		opts["restore_token"] = dbus.MakeVariant(token)
	}
	if _, err := c.Request(ctx, portal.RemoteDesktop+".SelectDevices", opts, session); err != nil {
		return nil, err
	}
	res, err := c.Request(ctx, portal.RemoteDesktop+".Start", nil, session, "")
	if err != nil {
		return nil, err
	}
	if devices, _ := res["devices"].Value().(uint32); devices&deviceKeyboard == 0 {
		return nil, portal.ErrDenied
	}
	// The token is for one use: every session issues the next one.
	if token, _ := res["restore_token"].Value().(string); token != "" {
		if err := os.WriteFile(filepath.Join(dir, tokenFile), []byte(token), 0o600); err != nil {
			return nil, err
		}
	}
	return &keyboard{c, session}, nil
}

func loadToken() string {
	b, _ := os.ReadFile(filepath.Join(dir, tokenFile))
	return string(b)
}

func (k *keyboard) close() {
	k.conn.CloseSession(k.session)
	k.conn.Close()
}

// press presses the keys in order and releases them in reverse. Pressed keys are
// released after an error too, otherwise Ctrl would stay held.
func (k *keyboard) press(ctx context.Context, keysyms ...int32) (err error) {
	method, keys := ".NotifyKeyboardKeysym", keysyms
	if slices.ContainsFunc(keysyms, isLetter) && !latinLayout() {
		// The layout has no V, so the press would be lost. Apps look up
		// shortcuts by the place of the key then.
		method, keys = ".NotifyKeyboardKeycode", make([]int32, len(keysyms))
		for i, sym := range keysyms {
			keys[i] = keycodes[sym]
		}
	}
	send := func(key int32, state uint32) error {
		return k.conn.Call(ctx, portal.RemoteDesktop+method, k.session, portal.Options{}, key, state)
	}
	var down []int32
	for _, sym := range keys {
		if err = send(sym, 1); err != nil {
			break
		}
		down = append(down, sym)
	}
	for i := len(down) - 1; i >= 0; i-- {
		err = errors.Join(err, send(down[i], 0))
	}
	return err
}

// Prepare asks for the permission in advance, so that the dialog does not appear while pasting.
func Prepare(ctx context.Context) error {
	mu.Lock()
	defer mu.Unlock()
	if loadToken() != "" {
		return nil
	}
	k, err := open(ctx)
	if err != nil {
		return err
	}
	k.close()
	return nil
}

// startedIn is the app that was active when the recording started.
var startedIn atomic.Value

// Look remembers the active app. It does not wait.
func Look() {
	startedIn.Store("")
	go func() { startedIn.Store(currentApp()) }()
}

// combo returns the paste keys for the active app.
func combo(keys string) []int32 {
	app := currentApp()
	if app == "" { // no answer in time: a terminal would get Ctrl+V and print ^V
		app, _ = startedIn.Load().(string)
	}
	if keys == KeysShift || keys != KeysPlain && isTerminal(app) {
		if isVTE(app) && !latinLayout() {
			return []int32{keysymControl, keysymShift, keysymInsert}
		}
		return []int32{keysymControl, keysymShift, keysymShiftV}
	}
	return []int32{keysymControl, keysymV}
}

// Text pastes text and restores the previous text of the clipboard.
// If pasting fails, text stays in the clipboard, so that it is not lost.
func Text(text, keys string) error {
	mu.Lock()
	defer mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	old := readClipboard()
	if err := writeClipboard(text); err != nil {
		return err
	}
	// The session is short: while it is open, the system shows a remote control icon.
	k, err := open(ctx)
	if err != nil {
		return err
	}
	defer k.close()
	if err := k.press(ctx, combo(keys)...); err != nil {
		return err
	}
	return restore(old)
}

func restore(old string) error {
	// Give the app time to read the clipboard before it is restored.
	time.Sleep(500 * time.Millisecond)
	if old == "" {
		return nil
	}
	return writeClipboard(old)
}

// settle is how long an app needs to take a piece from the clipboard before the next one.
const settle = 120 * time.Millisecond

// ErrMoved means that another app became active while typing.
var ErrMoved = errors.New("the active app changed")

// Editor corrects text that is already inserted: erases the tail and pastes a new one.
// Typing letter by letter is impossible: GNOME knows only the letters of the current layout.
type Editor struct {
	k     *keyboard
	combo []int32
	old   string
	app   string
	typed []rune
}

// Edit starts typing into the active field. It must be ended with Close.
func Edit(keys string) (*Editor, error) {
	mu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	k, err := open(ctx)
	if err != nil {
		mu.Unlock()
		return nil, err
	}
	return &Editor{k: k, combo: combo(keys), old: readClipboard(), app: currentApp()}, nil
}

// Set turns what was inserted into text.
func (e *Editor) Set(text string) error {
	next := []rune(text)
	same := 0
	for same < len(e.typed) && same < len(next) && e.typed[same] == next[same] {
		same++
	}
	if same == len(e.typed) && same == len(next) {
		return nil
	}
	// Otherwise we would erase text that is not ours.
	if currentApp() != e.app {
		return ErrMoved
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for len(e.typed) > same {
		if err := e.k.press(ctx, keysymBackspace); err != nil {
			return err
		}
		e.typed = e.typed[:len(e.typed)-1]
	}
	if same == len(next) {
		return nil
	}
	if err := writeClipboard(string(next[same:])); err != nil {
		return err
	}
	if err := e.k.press(ctx, e.combo...); err != nil {
		return err
	}
	e.typed = next
	time.Sleep(settle)
	return nil
}

// Close ends typing and restores the previous text of the clipboard.
func (e *Editor) Close() error {
	defer mu.Unlock()
	e.k.close()
	if len(e.typed) == 0 {
		return nil
	}
	return restore(e.old)
}

// useWlClipboard: KDE does not give the clipboard to windows without focus, but allows wl-clipboard.
// GNOME is the other way round: wl-copy takes the focus for a moment, while XWayland works.
func useWlClipboard() bool {
	if os.Getenv("WAYLAND_DISPLAY") == "" || strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "GNOME") {
		return false
	}
	// A partial installation must not save and restore through different backends.
	_, copyErr := exec.LookPath("wl-copy")
	_, pasteErr := exec.LookPath("wl-paste")
	return copyErr == nil && pasteErr == nil
}

func systemRead() string {
	return readWithFallback(mygo.Clipboard.ReadText)
}

func readWithFallback(native func() string) string {
	if useWlClipboard() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "wl-paste", "--no-newline", "--type", "text").Output()
		if err == nil {
			return string(out)
		}
	}
	return native()
}

func systemWrite(text string) error {
	return writeWithFallback(text, func(text string) error {
		// A mark for clipboard managers: dictation does not belong in their history.
		return mygo.Clipboard.Write(transfer.TextData(text), mygo.ClipboardOptions{Concealed: true})
	})
}

func writeWithFallback(text string, native func(string) error) error {
	if useWlClipboard() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "wl-copy", "--type", "text/plain;charset=utf-8")
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return native(text)
}
