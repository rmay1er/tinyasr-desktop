// Package desktop is the tray app: the icon, the panel, the wave and the menu.
package desktop

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"tinyasr-desktop/internal/asr"
	"tinyasr-desktop/internal/cli"
	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/dictation"
	"tinyasr-desktop/internal/hotkey"
	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/models"
)

type app struct {
	dir     string
	keys    *hotkey.Listener
	dictate *dictation.Service
	tray    *mygo.Tray
	over    *overlay

	autoUpdates atomic.Bool

	soundStart, soundStop string

	shell shellLink

	panel *panel
}

// Run starts the app and waits until it quits.
func Run() {
	dir, err := config.Dir()
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		log.Print("config.json was not read, using the default settings: ", err)
	}
	if !slices.Contains(modeCodes, cfg.Mode) {
		cfg.Mode = config.ModeNormal
	}
	cfg.Lang = models.AvailableOrEnglish(dir, cfg.Lang)
	engine, err := asr.EngineDir()
	if err != nil {
		log.Fatal(err)
	}
	a := &app{dir: dir, keys: hotkey.New(cfg.Keys), panel: newPanel(cfg)}
	a.dictate = dictation.New(engine, dir, cfg, a.keys, a)
	a.autoUpdates.Store(!cfg.NoUpdates)
	if !a.prepare() {
		return
	}

	// The sounds are written at every start: no file means that this is the first one.
	_, err = os.Stat(filepath.Join(dir, "start.wav"))
	firstRun := errors.Is(err, fs.ErrNotExist)

	if a.soundStart, err = writeSound(dir, "start.wav", startWAV); err != nil {
		log.Print(err)
	}
	if a.soundStop, err = writeSound(dir, "stop.wav", stopWAV); err != nil {
		log.Print(err)
	}

	mygo.App.OnReady(func() {
		mygo.App.Dock.Hide()
		if langs := mygo.App.PreferredLanguages(); len(langs) > 0 {
			i18n.Russian = strings.HasPrefix(langs[0], "ru")
		}
		a.panel.message.Set(i18n.T("Запуск…", "Starting…"))
		if err := a.buildTray(); err != nil {
			log.Fatal(err)
		}
		a.over = newOverlay()
		cli.Link()
		// The app has no windows: without this an updated version would count as failed.
		mygo.Updater.ConfirmStart()
		if mygo.Updater.Enabled() {
			go autoUpdate(&a.autoUpdates, func(v string) {
				mygo.RunOnMain(func() { a.panel.update.Set(v) })
			})
		}
		go a.listen(firstRun)
		// A click on the app that is already running: without this nothing would show up.
		mygo.App.OnActivate(func(bool) { a.showPanel() })
		if firstRun && !panelAfterPermissions {
			// The menu bar icon needs a moment to get into place.
			time.AfterFunc(time.Second, func() { mygo.RunOnMain(a.showPanel) })
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// listen waits for the permissions and starts watching the keys.
func (a *app) listen(firstRun bool) {
	// Before the permissions: settings changed while waiting must be saved too.
	go a.dictate.Run()
	a.allow()
	if err := a.keys.Start(); err != nil {
		a.fail(err)
		return
	}
	a.Status(dictation.Idle, "")
	if firstRun && panelAfterPermissions {
		mygo.RunOnMain(a.showPanel)
	}
}

func (a *app) buildTray() error {
	icon, template := iconPNG(dictation.Idle)
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "tinyasr-desktop", Icon: icon, IconIsTemplate: template})
	if err != nil {
		return err
	}
	a.tray = tray
	tray.SetAccessibilityLabel("TinyASR Desktop")
	a.setupTray()
	return nil
}

// menuItems returns the common items of the icon menu. Automatic updates are here
// and not in the panel, because they are changed once.
func (a *app) menuItems() []*mygo.MenuItem {
	var items []*mygo.MenuItem
	// The .deb and .rpm packages do not update themselves.
	if mygo.Updater.Enabled() {
		items = append(items,
			a.autoUpdatesItem(i18n.T("Автообновление", "Automatic updates")),
			&mygo.MenuItem{Label: i18n.T("Проверить обновления", "Check for updates"), Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.RunOnMain(func() {
					a.showPanel() // the answer shows up in the panel
					a.panel.checkNow()
				})
			}},
			&mygo.MenuItem{Type: mygo.MenuItemSeparator})
	}
	return append(items,
		&mygo.MenuItem{Label: i18n.T("Выход", "Quit"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }})
}

func (a *app) setAutoUpdates(on bool) {
	a.autoUpdates.Store(on)
	a.dictate.Change(func(c *config.Config) { c.NoUpdates = !on })
	if on {
		mygo.RunOnMain(a.panel.checkNow)
	}
}
