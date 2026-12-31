package desktop

import (
	"context"
	"errors"
	"log"
	"math"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/dictation"
	"tinyasr-desktop/internal/hotkey"
	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/paste"
)

const (
	monospace = "monospace"

	// Otherwise the panel would cover the system dialog at the first start.
	panelAfterPermissions = true

	// The distance of the popover from the bottom of the screen.
	overlayBottom = 48
	// The distance of the panel from the edge of the screen and the top bar.
	panelGap = 8
)

var modeCodes = []string{config.ModeNormal, config.ModePreview, config.ModeWords}

func modeNames() []string {
	return []string{i18n.T("Обычный", "Standard"), i18n.T("Живой", "Live"), i18n.T("По словам", "By word")}
}

var pasteCodes = []string{paste.KeysAuto, paste.KeysPlain, paste.KeysShift}

func pasteNames() map[string]string {
	return map[string]string{
		paste.KeysAuto:  i18n.T("Авто", "Automatic"),
		paste.KeysPlain: "Ctrl+V",
		paste.KeysShift: "Ctrl+Shift+V",
	}
}

// prepare is called before the interface starts. false means that the app must not start.
func (a *app) prepare() bool {
	if useXWayland(os.Getenv, layerShell) {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}
	// The windows are small: the GPU would take another 50 MB, and at the first start
	// 300 MB and a few seconds to build shaders.
	if os.Getenv("MYGO_GPU") == "" {
		_ = os.Setenv("MYGO_GPU", "0")
	}
	paste.Init(a.dir)
	// Starting the app again from the app menu opens the panel of the running one.
	if !mygo.App.RequestSingleInstanceLock() {
		return false
	}
	mygo.App.OnSecondInstance(func([]string, string) { mygo.RunOnMain(a.showPanel) })
	a.keys.OnTrigger = func(trigger string) {
		mygo.RunOnMain(func() { a.panel.trigger.Set(trigger) })
	}
	return true
}

// useXWayland: a Wayland window can neither choose its place nor refuse the focus,
// and the popover would catch the pasted text. Layers (layer shell) can do that, and
// where they are missing, as in GNOME, XWayland windows can.
func useXWayland(getenv func(string) string, layers func() bool) bool {
	if getenv("GDK_BACKEND") != "" || getenv("WAYLAND_DISPLAY") == "" || getenv("DISPLAY") == "" {
		return false
	}
	return strings.Contains(getenv("XDG_CURRENT_DESKTOP"), "GNOME") || !layers()
}

func layerShell() bool {
	lib, err := purego.Dlopen("libgtk4-layer-shell.so.0", purego.RTLD_LAZY)
	if err != nil {
		return false
	}
	_ = purego.Dlclose(lib)
	return true
}

// allow asks for the paste permission in advance, so that the dialog does not pop up while dictating.
func (a *app) allow() {
	a.Status(dictation.Warning, i18n.T("Разреши ввод текста в окне системы", "Allow pasting in the system dialog"))
	if err := paste.Prepare(context.Background()); err != nil {
		// Dictation still works: the text stays in the clipboard, and pasting will ask again.
		log.Print("paste permission: ", err)
	}
	a.Status(dictation.Warning, i18n.T("Подтверди клавиши записи в окне системы", "Confirm the record keys in the system dialog"))
}

// setupTray: in GNOME a click only opens the menu, in KDE and others the panel.
func (a *app) setupTray() {
	a.tray.OnClick(a.togglePanel)
	a.tray.SetMenu(mygo.NewMenu(append([]*mygo.MenuItem{
		{Label: i18n.T("Настройки", "Settings"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.RunOnMain(a.showPanel) }},
		{Type: mygo.MenuItemSeparator},
	}, a.menuItems()...)))
	if err := a.serveShell(); err != nil {
		log.Print("connection to GNOME Shell: ", err)
	}
}

func (a *app) autoUpdatesItem(name string) *mygo.MenuItem {
	return &mygo.MenuItem{
		Label:   name,
		Type:    mygo.MenuItemCheckbox,
		Checked: a.autoUpdates.Load(),
		Click:   func(it *mygo.MenuItem, _ *mygo.Window) { a.setAutoUpdates(it.Checked) },
	}
}

func playCommand(path string) (*exec.Cmd, error) {
	for _, name := range []string{"pw-play", "paplay", "aplay"} {
		if bin, err := exec.LookPath(name); err == nil {
			return exec.Command(bin, path), nil
		}
	}
	return nil, errors.New("no sound player found: pw-play, paplay or aplay")
}

// waveFrame is how often the wave is redrawn. It shifts once per barStep, and every
// GTK frame is expensive: on a 165 Hz screen the wave took a third of a core.
const waveFrame = time.Second / 30

// waveLoop calls step every waveFrame while it returns true.
// The volume smoothing is made for 60 frames, so there are two steps per frame.
func waveLoop(step func(delta time.Duration) bool) (start func()) {
	c := ui.Current()
	running := false
	var next func()
	next = func() {
		time.AfterFunc(waveFrame, func() {
			c.Post(func() {
				step(waveFrame / 2)
				if running = step(waveFrame / 2); running {
					next()
				}
			})
		})
	}
	return func() {
		if !running {
			running = true
			next()
		}
	}
}

// overlayWidth is always the largest one: until it is first shown the window does not
// resize, and a pill with text would be cut off. The rest is transparent and lets clicks through.
func overlayWidth(bool) int { return livePillW + 2*margin }

// overlayPosition is the bottom center of the screen: Wayland does not tell where the text cursor is.
func overlayPosition(width int) (x, y int) {
	area := mygo.Screen.PrimaryDisplay().WorkArea
	return area.X + (area.Width-width)/2, area.Y + area.Height - overlayH - overlayBottom
}

// newPanelWindow is a window without a frame below the top bar, near the icons: Linux
// does not tell apps where exactly the icon is.
func (a *app) newPanelWindow() *mygo.Window {
	area := mygo.Screen.PrimaryDisplay().WorkArea
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:       "TinyASR Desktop",
		Width:       panelW,
		Height:      panelH,
		Position:    &mygo.Point{X: area.X + area.Width - panelW - panelGap, Y: area.Y + panelGap},
		Panel:       true,
		Frameless:   true,
		Transparent: true,
		Content:     ui.View(a.panelView),
	})
	// A click outside closes the panel, like a menu.
	win.OnBlur(func() {
		if !a.panel.menuOpen {
			win.Close()
		}
	})
	return win
}

// menuClosed closes the panel if the menu was closed by a click on another window:
// when an item is chosen, the focus returns to the panel.
func (a *app) menuClosed() {
	win := a.panel.win
	time.AfterFunc(300*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if win != nil && win == a.panel.win && !a.panel.menuOpen && !win.IsFocused() {
				win.Close()
			}
		})
	})
}

// fitPanel fits the height of the window to its content: only popovers do it by themselves.
func (a *app) fitPanel(content ui.Element) {
	size := content.Size()
	ui.Watch(func() int { return int(math.Ceil(float64(size.Get().Height))) }, func(height, _ int) {
		// Not in the middle of the layout that reported this size.
		go mygo.RunOnMain(func() {
			if a.panel.win != nil && height > 0 {
				a.panel.win.SetSize(panelW, height)
			}
		})
	})
}

// panelTheme: dark glass with a blue accent as on macOS, not the colors of the desktop.
func panelTheme(c *ui.Context) { c.SetTheme(ui.DarkTheme().WithAccent(s.RGB(10, 132, 255))) }

// background is a translucent card. GNOME does not let apps blur what is behind the
// window: without the extension the card is denser, so that the text is readable.
func (p *panel) background() s.Attr {
	color := s.RGBA(18, 30, 52, 0.88)
	if p.glass.Get() {
		color = s.RGBA(18, 30, 52, 0.62)
	}
	return s.Of(s.Background(color), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)))
}

// recordHint tells what to press. With a shortcut the "By word" mode works by tapping.
func (p *panel) recordHint() string {
	keys := p.keysLabel()
	if modeCodes[p.mode.Get()] == config.ModeWords && strings.Contains(keys, "+") {
		return i18n.T("Нажми ", "Tap ") + keys + i18n.T(" и говори", " and speak")
	}
	return i18n.T("Зажми ", "Hold ") + keys + i18n.T(" и говори", " and speak")
}

// keysLabel returns the shortcut as the system calls it.
func (p *panel) keysLabel() string { return hotkey.TriggerLabel(p.trigger.Get()) }

func (a *app) cancelCapture() {}

// platformSettings is how to paste: terminals need Ctrl+Shift+V.
func (a *app) platformSettings() {
	ui.Watch(a.panel.paste.Get, func(v, _ string) {
		a.dictate.Change(func(c *config.Config) { c.Paste = v })
	})
	ui.Divider()
	ui.Row().Style(setting).Children(func() {
		ui.Text(i18n.T("Вставка", "Paste with")).Style(label)
		a.choice(i18n.T("Вставка", "Paste with"), a.panel.paste, pasteCodes, pasteNames())
	})
}

// shortcut is the button with the shortcut; it is changed in the system settings.
func (a *app) shortcut() {
	click := func() {
		go func() {
			if err := a.keys.Configure(); err != nil {
				a.fail(err)
			}
		}()
	}
	ui.ButtonBase().Label(i18n.T("Изменить сочетание", "Change shortcut")).Style(keyRow).OnClick(click).Children(func() {
		ui.Box().Style(keycap).Children(func() { ui.Text(a.panel.keysLabel).Style(s.FontSize(13)) })
	})
}
