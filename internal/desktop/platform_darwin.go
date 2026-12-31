package desktop

import (
	"context"
	"log"
	"os/exec"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tinyasr-desktop/internal/caret"
	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/dictation"
	"tinyasr-desktop/internal/hotkey"
	"tinyasr-desktop/internal/i18n"
)

const (
	monospace = "Menlo"

	// At the first start the panel opens at once.
	panelAfterPermissions = false
)

var modeCodes = []string{config.ModeNormal, config.ModePreview, config.ModeWords}

func modeNames() []string {
	return []string{i18n.T("Обычный", "Standard"), i18n.T("Живой", "Live"), i18n.T("По словам", "By word")}
}

// prepare is called before the interface starts. false means that the app must not start.
func (a *app) prepare() bool { return true }

// allow asks for the permissions and waits until the user grants keyboard access.
func (a *app) allow() {
	ctx := context.Background()
	for _, p := range []permissionflow.Permission{permissionflow.Microphone, permissionflow.Accessibility} {
		if permissionflow.Allowed(p) {
			continue
		}
		if _, err := permissionflow.Request(ctx, p); err != nil {
			log.Print(err)
		}
	}
	for !permissionflow.Allowed(permissionflow.Accessibility) {
		a.Status(dictation.Warning, i18n.T("Выдай доступ Accessibility в настройках", "Allow Accessibility access in Settings"))
		time.Sleep(2 * time.Second)
	}
}

// setupTray: a normal click opens the panel, a right click opens the menu.
func (a *app) setupTray() {
	a.tray.OnClick(a.togglePanel)
	a.tray.OnRightClick(func() {
		if a.panel.win != nil {
			a.panel.win.Close()
		}
		// The menu is set only for this time: with a permanent one a click would not open the panel.
		a.tray.SetMenu(mygo.NewMenu(a.menuItems()))
		defer a.tray.SetMenu(nil)
		a.tray.PopUpMenu()
	})
}

// autoUpdatesItem shows the state as a word on the right: a missing check mark is easy to overlook.
func (a *app) autoUpdatesItem(name string) *mygo.MenuItem {
	on := a.autoUpdates.Load()
	state := i18n.T("Выкл.", "Off")
	if on {
		state = i18n.T("Вкл.", "On")
	}
	return &mygo.MenuItem{Label: name, Badge: state, Click: func(*mygo.MenuItem, *mygo.Window) { a.setAutoUpdates(!on) }}
}

func playCommand(path string) (*exec.Cmd, error) { return exec.Command("afplay", path), nil }

// waveLoop calls step on every frame while it returns true.
func waveLoop(step func(delta time.Duration) bool) (start func()) {
	return ui.OnFrame(func(f ui.Frame) bool { return step(f.Delta) }).Start
}

// overlayWidth returns the width of the window for the pill, with text or without.
func overlayWidth(live bool) int {
	if live {
		return livePillW + 2*margin
	}
	return pillW + 2*margin
}

// overlayPosition puts the popover above the text cursor, or at the mouse if the cursor is unknown.
func overlayPosition(width int) (x, y int) {
	var top, bottom int
	if r, ok := caret.Find(); ok {
		x, top, bottom = int(r.X), int(r.Y), int(r.Y+r.H)
	} else {
		p := mygo.Screen.CursorScreenPoint()
		x, top, bottom = p.X, p.Y, p.Y+16
	}
	area := mygo.Screen.DisplayNearestPoint(mygo.Point{X: x, Y: top}).WorkArea
	y = top - overlayH - overlayGap
	if y < area.Y {
		y = bottom + overlayGap
	}
	return max(area.X, min(x-margin, area.X+area.Width-width)), y
}

func (a *app) newPanelWindow() *mygo.Window {
	return mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:       a.tray,
		Placement:  mygo.PlacementBottom,
		Gap:        4,
		Width:      panelW,
		Height:     panelH,
		FitContent: true,
		Focusable:  true,
		Shadow:     true,
		Popover:    true,
		Content:    ui.View(a.panelView),
	})
}

// fitPanel: the popover takes the size of its content by itself.
func (a *app) fitPanel(ui.Element) {}

// menuClosed: the popover watches the focus by itself.
func (a *app) menuClosed() {}

// panelTheme: macOS uses the system theme.
func panelTheme(*ui.Context) {}

// background is used when the system does not draw glass.
func (p *panel) background() s.Attr { return s.Background(s.Palette.Surface) }

// recordHint tells what to press.
func (p *panel) recordHint() string {
	return i18n.T("Зажми ", "Hold ") + p.keysLabel() + i18n.T(" и говори", " and speak")
}

// keysLabel returns the shortcut as one string.
func (p *panel) keysLabel() string { return hotkey.Label(p.keys.Get()) }

// Only GNOME needs shellLink and shellState.
type shellLink struct{}

func (a *app) shellState(dictation.State) {}

func (a *app) cancelCapture() { a.keys.CancelCapture() }

// platformSettings returns the panel rows that only this system has.
func (a *app) platformSettings() {}

// shortcut is the button with the keys; a click starts choosing new ones.
func (a *app) shortcut() {
	p := a.panel
	click := func() {
		p.capturing.Set(true)
		a.keys.Capture()
	}
	ui.ButtonBase().Label(i18n.T("Изменить сочетание", "Change shortcut")).Style(keyRow).OnClick(click).Children(func() {
		ui.Show(p.capturing.Get, func() {
			ui.Box().Style(keycap).Children(func() { ui.Text(i18n.T("Нажми…", "Press keys…")).Style(hint) })
		})
		ui.Show(func() bool { return !p.capturing.Get() }, func() {
			ui.For(p.keys, func(code uint16) uint16 { return code }, func(code uint16) {
				k := hotkey.Info(code)
				ui.Box().Style(keycap).Children(func() {
					if k.Side != "" {
						ui.Text(k.SideName()).Style(side)
					}
					ui.Text(k.Symbol).Style(s.FontSize(13))
				})
			})
		})
	})
}
