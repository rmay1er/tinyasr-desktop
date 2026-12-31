package main

import (
	"bytes"
	"image/color"
	"image/png"
	"slices"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/models"
)

const (
	panelW    = 320
	panelH    = 250 // начальная, дальше окно подгоняется под содержимое
	lastRunes = 30  // сколько букв последней диктовки показывать
	repoURL   = "https://github.com/rmay1er/tinyasr-desktop"
)

var (
	langCodes = languageCodes()
	langNames = models.Languages

	trayIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M2 7.5v3M5.5 5v8M9 2.5v13M12.5 5.5v7M16 7.5v3"/></svg>`))
	powerIcon   = lineIcon(`<path d="M9 2.5v6M5.3 4.8a6 6 0 1 0 7.4 0"/>`)
	downIcon    = lineIcon(`<path d="M5 7l4 4 4-4"/>`)
	nextIcon    = lineIcon(`<path d="M7 5l4 4-4 4"/>`)
	refreshIcon = lineIcon(`<path d="M14.5 9a5.5 5.5 0 1 1-1.7-4M13 2v3.2H9.8"/>`)
	copyIcon    = lineIcon(`<rect x="6.5" y="6.5" width="8.5" height="8.5" rx="2"/><path d="M11.5 4.5v-.5a1.5 1.5 0 0 0-1.5-1.5H4A1.5 1.5 0 0 0 2.5 4v6A1.5 1.5 0 0 0 4 11.5h.5"/>`)
)

// githubIcon — mark-github из Octicons (MIT).
var githubIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z"/></svg>`))

func lineIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

// menuIcon — значок строки меню: волна и под ней «asr».
var menuIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 22 18" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round"><path stroke-width="1.5" d="M3 4.5v2M7 2.5v6M11 1v9M15 3v5M19 4.5v2"/><path stroke-width="1.1" d="M7.7 13.62C6.3 11.82 4.5 13.18 4.5 14.75S6.3 17.68 7.7 15.88M7.9 12.5v4.5M12.7 13.04C10.7 11.82 9.1 14.07 11.2 14.75S11.7 17.68 9.7 16.46M14.5 12.5v4.5M14.5 14.53C15.1 12.5 16.5 12.28 17.5 12.95"/></svg>`))

// trayState — то, что показывает значок.
type trayState int

const (
	stateIdle trayState = iota
	stateRecording
	stateWarning
)

// iconPNG рисует значок. Обычный — шаблон: macOS сама красит его под строку меню.
func iconPNG(state trayState) (data []byte, template bool) {
	var c color.Color = color.Black
	switch state {
	case stateRecording:
		c = color.NRGBA{R: 255, G: 69, B: 58, A: 255}
	case stateWarning:
		c = color.NRGBA{R: 255, G: 159, B: 10, A: 255}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, menuIcon.Image(44, 36, c)) // в буфер PNG пишется без ошибок
	return b.Bytes(), state == stateIdle
}

// panel — окно под значком. Сигналы меняются только на главном потоке.
type panel struct {
	win *mygo.Window

	message   *ui.Signal[string] // пусто, когда всё в порядке
	keys      *ui.Signal[[]uint16]
	capturing *ui.Signal[bool]
	mode      *ui.Signal[int]
	lang      *ui.Signal[string]
	languages languageManager
	// settingsHeight — высота экрана настроек, такой же делается экран языков.
	settingsHeight float32
	last           *ui.Signal[string]
	trigger        *ui.Signal[string] // Linux: сочетание, назначенное системой
	paste          *ui.Signal[string] // Linux: чем вставлять
	glass          *ui.Signal[bool]   // Linux: фон за окном размыт

	update   *ui.Signal[string] // версия, которая скачана и ждёт перезапуска
	note     *ui.Signal[string] // ответ на проверку обновлений вместо версии
	checking bool
	captured time.Time // когда закончилось назначение клавиши
	opened   int       // сколько раз открывали панель
	menuOpen bool      // открыто меню выбора: фокус у него, а не у панели

	updates   *ui.Signal[bool] // проверять обновления самим
	canUpdate bool             // пакеты .deb и .rpm сами не обновляются
}

func newPanel(cfg config.Config) *panel {
	mode := 0
	for i, code := range modeCodes {
		if code == cfg.Mode {
			mode = i
		}
	}
	return &panel{
		message:   ui.NewSignal(""),
		keys:      ui.NewSignalFunc(cfg.Keys, slices.Equal),
		capturing: ui.NewSignal(false),
		mode:      ui.NewSignal(mode),
		lang:      ui.NewSignal(cfg.Lang),
		languages: newLanguageManager(),
		last:      ui.NewSignal(""),
		trigger:   ui.NewSignal(""),
		paste:     ui.NewSignal(cfg.Paste),
		glass:     ui.NewSignal(false),
		update:    ui.NewSignal(""),
		note:      ui.NewSignal(""),
		updates:   ui.NewSignal(!cfg.NoUpdates),
	}
}

// keyCaptured вызывается на главном потоке, когда клавиша назначена или отменена.
func (p *panel) keyCaptured(codes []uint16) {
	p.keys.Set(codes)
	p.capturing.Set(false)
	p.captured = time.Now()
}

func (a *app) showPanel() {
	if a.panel.win == nil {
		a.togglePanel()
	}
}

func (a *app) togglePanel() {
	p := a.panel
	if p.win != nil {
		p.win.Close()
		return
	}
	p.opened++
	p.win = a.newPanelWindow()
	p.win.OnClosed(func() {
		p.win = nil
		// Иначе следующий нажатый модификатор молча стал бы клавишей записи.
		if p.capturing.Peek() {
			p.capturing.Set(false)
			a.cancelCapture()
		}
	})
}

var (
	box     = s.Of(s.Width(panelW), s.Padding(12), s.Gap(10))
	row     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))
	card    = s.Of(s.Padding(4), s.Radius(10), s.Background(s.RGBA(127, 127, 127, 0.12)))
	setting = s.Of(row, s.Padding(5))
	grow    = s.Grow(1)
	label   = s.Of(s.Grow(1), s.Padding(6))
	heading = s.Of(s.FontSize(14), s.FontWeight(s.Bold))
	hint    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

	badge = s.Of(s.Width(34), s.Height(34), s.Radius(10), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.RGBA(10, 132, 255, 0.18)), s.TextColor(s.Palette.Accent))
	iconButton = s.Of(s.Width(28), s.Height(28), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.RGBA(127, 127, 127, 0.2)), s.TextColor(s.Palette.Text)))
	picker = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(4), s.Radius(8),
		s.Hover(s.Background(s.RGBA(127, 127, 127, 0.2))))
	keyRow = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Padding(2), s.Radius(8),
		s.Hover(s.Background(s.RGBA(127, 127, 127, 0.2))))
	updateLink = s.Of(s.Padding(3), s.Radius(6), s.FontSize(11), s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.RGBA(10, 132, 255, 0.18))))
	keycap = s.Of(s.Direction(s.Horizontal), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
		s.Padding(5), s.Radius(6), s.Background(s.RGBA(127, 127, 127, 0.18)),
		s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong))
	side     = s.Of(s.FontSize(9), s.TextColor(s.Palette.TextMuted))
	version  = s.Of(s.Font(monospace), s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	repoLink = s.Of(s.Width(24), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.RGBA(127, 127, 127, 0.2)), s.TextColor(s.Palette.Text)))
)

// iconBtn — кнопка из одного значка; name читает VoiceOver.
func iconBtn(icon *ui.SVG, name string, click func()) {
	ui.ButtonBase().Label(name).Tooltip(name).Style(iconButton).OnClick(click).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16))
	})
}

// choice — выбор из списка. Открывает системное меню: оно стеклянное, как
// панель, в отличие от выпадающего списка native UI.
func (a *app) choice(name string, value *ui.Signal[string], codes []string, names map[string]string) {
	p := a.panel
	click := func() {
		items := make([]*mygo.MenuItem, 0, len(codes))
		for _, code := range codes {
			items = append(items, &mygo.MenuItem{
				Label:   names[code],
				Type:    mygo.MenuItemRadio,
				Checked: value.Peek() == code,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					mygo.RunOnMain(func() { value.Set(code) })
				},
			})
		}
		menu, win := mygo.NewMenu(items), p.win
		// Popup ждёт закрытия меню, поэтому не из обработчика клика.
		go mygo.RunOnMain(func() {
			p.menuOpen = true
			menu.Popup(win)
			p.menuOpen = false
			a.menuClosed()
		})
	}
	ui.ButtonBase().Label(name).Style(picker).OnClick(click).Children(func() {
		ui.Text(func() string {
			code := value.Get()
			return names[code]
		})
		ui.Icon(downIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	})
}

// langButton показывает выбранный язык и открывает экран языков.
func (a *app) langButton() {
	p := a.panel
	click := func() { p.languages.open.Set(true) }
	ui.ButtonBase().Label(i18n.T("Язык", "Language")).Style(picker).OnClick(click).Children(func() {
		ui.Text(func() string { return langNames[p.lang.Get()] })
		ui.Icon(nextIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	})
}

// header — значок, название, состояние и выход.
func (p *panel) header() {
	ui.Row().Style(row).Children(func() {
		ui.Column().Style(badge).Children(func() {
			p.badgeWave()
		})
		ui.Column().Style(grow, s.Gap(1)).Children(func() {
			ui.Text("TinyASR Desktop").Style(heading)
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					color := s.Palette.Success
					if p.message.Get() != "" {
						color = s.Palette.Warning
					}
					return s.Of(s.Width(6), s.Height(6), s.Radius(3), s.Background(color))
				}))
				ui.Text(func() string {
					if m := p.message.Get(); m != "" {
						return m
					}
					return p.recordHint()
				}).Style(hint, grow)
			})
		})
		iconBtn(powerIcon, i18n.T("Выход", "Quit"), mygo.App.Quit)
	})
}

func (a *app) panelView() {
	p := a.panel
	c := ui.Current()
	panelTheme(c)
	c.Root().Style(s.Background(s.Transparent))
	vibrant := c.Vibrancy()

	ui.Watch(p.mode.Get, func(v, _ int) {
		go func() { a.modes <- modeCodes[v] }()
	})
	ui.Watch(p.lang.Get, func(v, _ string) {
		go func() { a.langs <- v }()
	})
	ui.Watch(p.updates.Get, func(on, _ bool) {
		// Watch срабатывает и при открытии панели, когда ничего не меняли.
		if a.autoUpdates.Swap(on) == on {
			return
		}
		go func() { a.updates <- on }()
		if on {
			p.checkNow()
		}
	})
	// Esc при назначении клавиши отменяет назначение, а не закрывает панель.
	ui.Shortcut(0, ui.KeyEscape, func() {
		if p.languages.open.Peek() {
			p.languages.close()
			return
		}
		if !p.capturing.Peek() && time.Since(p.captured) > 300*time.Millisecond && p.win != nil {
			p.win.Close()
		}
	})

	content := ui.Column().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return box
		}
		return s.Of(box, p.background())
	})).Children(func() {
		// Оба экрана одной высоты: иначе окно меняет размер и дёргается.
		ui.Show(p.languages.open, func() {
			ui.Column().Style(s.Gap(10), s.Height(p.settingsHeight)).Children(a.languageView)
		}, func() {
			main := ui.Column().Style(s.Gap(10))
			main.Children(func() {
				p.header()
				a.settingsView()
			})
			size := main.Size()
			ui.Watch(func() float32 { return size.Get().Height }, func(height, _ float32) {
				if height > 0 {
					p.settingsHeight = height
				}
			})
		})
	})
	a.fitPanel(content)
}

func (a *app) settingsView() {
	p := a.panel
	ui.Segmented(p.mode, modeNames()...).
		FillEqually().Label(i18n.T("Режим", "Mode"))
	ui.Column().Style(card).Children(func() {
		ui.Row().Style(setting).Children(func() {
			ui.Text(i18n.T("Язык", "Language")).Style(label)
			a.langButton()
		})
		ui.Divider()
		ui.Row().Style(setting).Children(func() {
			ui.Text(i18n.T("Клавиши записи", "Record keys")).Style(label)
			a.shortcut()
		})
		a.platformSettings()
		if p.canUpdate {
			name := i18n.T("Автообновление", "Automatic updates")
			ui.Divider()
			ui.Row().Style(setting).Children(func() {
				ui.Text(name).Style(label)
				ui.Switch(p.updates, "").Label(name)
			})
		}
	})
	ui.Show(func() bool { return p.last.Get() != "" }, func() {
		ui.Column().Style(card).Children(func() {
			ui.Row().Style(setting).Children(func() {
				ui.Text(func() string {
					if r := []rune(p.last.Get()); len(r) > lastRunes {
						return string(r[:lastRunes]) + "…"
					}
					return p.last.Get()
				}).Style(label)
				iconBtn(copyIcon, i18n.T("Копировать", "Copy"), func() { mygo.Clipboard.WriteText(p.last.Peek()) })
			})
		})
	})
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		ui.Show(func() bool { return p.update.Get() == "" }, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Text(func() string {
					if n := p.note.Get(); n != "" {
						return n
					}
					return "tinyasr-desktop v" + mygo.App.Version()
				}).Style(version)
				check := i18n.T("Проверить обновления", "Check for updates")
				ui.ButtonBase().Label(check).Tooltip(check).Style(repoLink, s.Width(18), s.Height(18)).OnClick(p.checkNow).Children(func() {
					ui.Icon(refreshIcon).Style(s.Width(10), s.Height(10))
				})
			})
		})
		ui.Show(func() bool { return p.update.Get() != "" }, func() {
			restart := func() { mygo.App.Relaunch() }
			ui.ButtonBase().Style(updateLink).OnClick(restart).Children(func() {
				ui.Text(func() string {
					return i18n.T("↻ Обновить до v", "↻ Update to v") + p.update.Get() +
						i18n.T(" и перезапустить", " and restart")
				})
			})
		})
		ui.Box().Style(grow)
		click := func() { go mygo.Shell.OpenExternal(repoURL) }
		ui.ButtonBase().Label(i18n.T("Репозиторий на GitHub", "GitHub repository")).Tooltip(i18n.T("Открыть на GitHub", "Open on GitHub")).Style(repoLink).OnClick(click).Children(func() {
			ui.Icon(githubIcon).Style(s.Width(14), s.Height(14))
		})
	})
}
