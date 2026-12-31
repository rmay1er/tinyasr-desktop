// tinyasr-desktop: держишь клавишу — идёт запись, отпустил — текст вставлен.
package main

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
	"tinyasr-desktop/internal/hotkey"
	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/models"
)

type app struct {
	engine string // папка с движком внутри приложения
	dir    string
	cfg    config.Config
	keys   *hotkey.Listener
	langs  chan string
	modes  chan string
	pastes chan string
	tray   *mygo.Tray
	over   *overlay

	// updates — новое положение переключателя, autoUpdates — текущее.
	updates     chan bool
	autoUpdates atomic.Bool

	soundStart, soundStop string

	shell shellLink

	panel *panel
}

func main() {
	// С аргументами это CLI, без них — приложение в трее. -psn_… добавляет сам macOS.
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-psn") {
		os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	// «tinyasr» без аргументов — это справка, а не запуск трея: иначе агент зависнет.
	if filepath.Base(os.Args[0]) == cli.Command {
		os.Exit(cli.Run([]string{"help"}, os.Stdin, os.Stdout, os.Stderr))
	}
	dir, err := config.Dir()
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		log.Print("config.json не прочитан, беру настройки по умолчанию: ", err)
	}
	if !slices.Contains(modeCodes, cfg.Mode) {
		cfg.Mode = config.ModeNormal
	}
	cfg.Lang = models.AvailableOrEnglish(dir, cfg.Lang)
	engine, err := asr.EngineDir()
	if err != nil {
		log.Fatal(err)
	}
	a := &app{engine: engine, dir: dir, cfg: cfg, keys: hotkey.New(cfg.Keys), langs: make(chan string, 1), modes: make(chan string, 1), pastes: make(chan string, 1), updates: make(chan bool, 1), panel: newPanel(cfg)}
	a.autoUpdates.Store(!cfg.NoUpdates)
	if !a.prepare() {
		return
	}

	// Звуки записываются при каждом запуске: нет файла, значит запуск первый.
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
		// Окон у приложения нет: без этого обновлённую версию сочтут неудачной.
		mygo.Updater.ConfirmStart()
		if mygo.Updater.Enabled() {
			go autoUpdate(&a.autoUpdates, func(v string) {
				mygo.RunOnMain(func() { a.panel.update.Set(v) })
			})
		}
		go a.listen(firstRun)
		// Клик по приложению, которое уже запущено: без этого ничего не видно.
		mygo.App.OnActivate(func(bool) { a.showPanel() })
		if firstRun && !panelAfterPermissions {
			// Значку в строке меню нужно мгновение, чтобы встать на место.
			time.AfterFunc(time.Second, func() { mygo.RunOnMain(a.showPanel) })
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// listen ждёт разрешений и начинает следить за клавишами.
func (a *app) listen(firstRun bool) {
	a.allow()
	if err := a.keys.Start(); err != nil {
		a.fail(err)
		return
	}
	a.status(stateIdle, "")
	if firstRun && panelAfterPermissions {
		mygo.RunOnMain(a.showPanel)
	}
	a.run()
}

func (a *app) buildTray() error {
	icon, template := iconPNG(stateIdle)
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "tinyasr-desktop", Icon: icon, IconIsTemplate: template})
	if err != nil {
		return err
	}
	a.tray = tray
	tray.SetAccessibilityLabel("TinyASR Desktop")
	a.setupTray()
	return nil
}

// menuItems — общие пункты меню значка. Автообновления здесь, а не в панели:
// их меняют один раз.
func (a *app) menuItems() []*mygo.MenuItem {
	var items []*mygo.MenuItem
	// Пакеты .deb и .rpm сами не обновляются.
	if mygo.Updater.Enabled() {
		items = append(items,
			a.autoUpdatesItem(i18n.T("Автообновление", "Automatic updates")),
			&mygo.MenuItem{Label: i18n.T("Проверить обновления", "Check for updates"), Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.RunOnMain(func() {
					a.showPanel() // ответ виден в панели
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
	go func() { a.updates <- on }()
	if on {
		mygo.RunOnMain(a.panel.checkNow)
	}
}

// status красит значок и пишет в панели, что не так.
func (a *app) status(state trayState, message string) {
	icon, template := iconPNG(state)
	mygo.RunOnMain(func() {
		if err := a.tray.SetIcon(icon, template); err != nil {
			log.Print(err)
		}
		a.panel.message.Set(message)
		a.shellState(state)
	})
}
