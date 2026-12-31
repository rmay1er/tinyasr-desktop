package main

import (
	"context"
	"errors"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/paste"
)

const (
	computer    = "computer"
	audioInputs = "any format ffmpeg can read (ffmpeg must be installed)."
	monospace   = "monospace"

	// Иначе при первом запуске панель закрыла бы собой вопрос системы.
	panelAfterPermissions = true

	// Столько после отпускания сочетания ждём, пока поднимут все его клавиши:
	// с зажатым Alt вставка стала бы другим шорткатом.
	releaseDelay = 350 * time.Millisecond
	// Отступ поп-овера от нижнего края экрана.
	overlayBottom = 48
	// Отступ панели от края экрана и верхней строки.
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

// prepare вызывается до запуска интерфейса. false — запускаться не нужно.
func (a *app) prepare() bool {
	if useXWayland(os.Getenv, layerShell) {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}
	// Окна маленькие: видеокарта заняла бы ещё 50 МБ, а при первом запуске —
	// 300 МБ и несколько секунд на сборку шейдеров.
	if os.Getenv("MYGO_GPU") == "" {
		_ = os.Setenv("MYGO_GPU", "0")
	}
	paste.Init(a.dir)
	// Повторный запуск из меню приложений открывает панель уже работающего.
	if !mygo.App.RequestSingleInstanceLock() {
		return false
	}
	mygo.App.OnSecondInstance(func([]string, string) { mygo.RunOnMain(a.showPanel) })
	a.keys.OnTrigger = func(trigger string) {
		mygo.RunOnMain(func() { a.panel.trigger.Set(trigger) })
	}
	return true
}

// useXWayland: окно Wayland не может ни выбрать себе место, ни отказаться от
// фокуса, и поп-овер перехватил бы вставку. Это умеют слои (layer shell), а где
// их нет, как в GNOME, — окна XWayland.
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

// engineFolder — папка ресурсов по пути к бинарнику.
func engineFolder(exe string) string { return filepath.Dir(exe) }

// allow заранее просит разрешение на вставку, чтобы вопрос не всплыл во время диктовки.
func (a *app) allow() {
	a.status(stateWarning, i18n.T("Разреши ввод текста в окне системы", "Allow pasting in the system dialog"))
	if err := paste.Prepare(context.Background()); err != nil {
		// Не мешает диктовать: текст останется в буфере, а вставка спросит ещё раз.
		log.Print("разрешение на вставку: ", err)
	}
	a.status(stateWarning, i18n.T("Подтверди клавиши записи в окне системы", "Confirm the record keys in the system dialog"))
}

// setupTray: GNOME по щелчку открывает только меню, KDE и другие — панель.
func (a *app) setupTray() {
	a.tray.OnClick(a.togglePanel)
	a.tray.SetMenu(mygo.NewMenu(append([]*mygo.MenuItem{
		{Label: i18n.T("Настройки", "Settings"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.RunOnMain(a.showPanel) }},
		{Type: mygo.MenuItemSeparator},
	}, a.menuItems()...)))
	if err := a.serveShell(); err != nil {
		log.Print("связь с GNOME Shell: ", err)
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

// insert вставляет распознанный текст в активное поле.
func (a *app) insert(text string, released time.Time) error {
	time.Sleep(time.Until(released.Add(releaseDelay)))
	return paste.Text(text, a.cfg.Paste)
}

func playCommand(path string) (*exec.Cmd, error) {
	for _, name := range []string{"pw-play", "paplay", "aplay"} {
		if bin, err := exec.LookPath(name); err == nil {
			return exec.Command(bin, path), nil
		}
	}
	return nil, errors.New("no sound player found: pw-play, paplay or aplay")
}

// waveFrame — как часто перерисовывать волну. Она сдвигается раз в barStep, а
// каждый кадр GTK стоит дорого: на экране 165 Гц волна занимала треть ядра.
const waveFrame = time.Second / 30

// waveLoop вызывает step с шагом waveFrame, пока он возвращает true.
// Сглаживание громкости рассчитано на 60 кадров, поэтому на кадр два шага.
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

// overlayWidth всегда наибольшая: до первого показа окно не меняет размер, и
// капсула с текстом обрезалась бы. Лишнее прозрачно и пропускает щелчки.
func overlayWidth(bool) int { return livePillW + 2*margin }

// overlayPosition — внизу посередине экрана: где текстовый курсор, Wayland не говорит.
func overlayPosition(width int) (x, y int) {
	area := mygo.Screen.PrimaryDisplay().WorkArea
	return area.X + (area.Width-width)/2, area.Y + area.Height - overlayH - overlayBottom
}

// newPanelWindow — окно без рамки под верхней панелью, у значков: где именно
// значок, Linux приложениям не говорит.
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
	// Щелчок мимо закрывает панель, как меню.
	win.OnBlur(func() {
		if !a.panel.menuOpen {
			win.Close()
		}
	})
	return win
}

// menuClosed закрывает панель, если меню закрыли щелчком по другому окну:
// при выборе пункта фокус возвращается к панели.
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

// fitPanel подгоняет высоту окна под содержимое: сами это умеют только поп-оверы.
func (a *app) fitPanel(content ui.Element) {
	size := content.Size()
	ui.Watch(func() int { return int(math.Ceil(float64(size.Get().Height))) }, func(height, _ int) {
		// Не посреди раскладки, которая этот размер и сообщила.
		go mygo.RunOnMain(func() {
			if a.panel.win != nil && height > 0 {
				a.panel.win.SetSize(panelW, height)
			}
		})
	})
}

// panelTheme: тёмное стекло с голубым акцентом, как на macOS, а не цвета рабочего стола.
func panelTheme(c *ui.Context) { c.SetTheme(ui.DarkTheme().WithAccent(s.RGB(10, 132, 255))) }

// background — полупрозрачная карточка. Размыть то, что за окном, GNOME
// приложениям не даёт: без дополнения она плотнее, чтобы текст читался.
func (p *panel) background() s.Attr {
	color := s.RGBA(18, 30, 52, 0.88)
	if p.glass.Get() {
		color = s.RGBA(18, 30, 52, 0.62)
	}
	return s.Of(s.Background(color), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)))
}

// platformCommands — команды, которые есть только в этой системе.
var platformCommands = map[string]func(args []string, stdout io.Writer) error{"gnome-extension": extensionCommand}

const platformHelp = "  gnome-extension   Add a button to the GNOME top bar\n"

// recordHint — что нажимать. С сочетанием режим «по словам» работает касанием.
func (p *panel) recordHint() string {
	keys := p.keysLabel()
	if modeCodes[p.mode.Get()] == config.ModeWords && strings.Contains(keys, "+") {
		return i18n.T("Нажми ", "Tap ") + keys + i18n.T(" и говори", " and speak")
	}
	return i18n.T("Зажми ", "Hold ") + keys + i18n.T(" и говори", " and speak")
}

// keysLabel — сочетание, как его называет система.
func (p *panel) keysLabel() string { return triggerLabel(p.trigger.Get()) }

// triggerLabel убирает лишнее из ответа GNOME вида «Press <Control><Alt>space».
func triggerLabel(trigger string) string {
	if i := strings.IndexByte(trigger, '<'); i >= 0 {
		trigger = trigger[i:]
		var mods string
		for _, m := range [][2]string{{"<Super>", "Super+"}, {"<Control>", "Ctrl+"}, {"<Alt>", "Alt+"}, {"<Shift>", "Shift+"}} {
			if rest := strings.Replace(trigger, m[0], "", 1); rest != trigger {
				trigger, mods = rest, mods+m[1]
			}
		}
		trigger = mods + strings.NewReplacer("<", "", ">", "+").Replace(trigger)
	} else {
		trigger = strings.TrimPrefix(trigger, "Press ")
	}
	if i := strings.LastIndexByte(trigger, '+') + 1; i < len(trigger) {
		trigger = trigger[:i] + strings.ToUpper(trigger[i:i+1]) + trigger[i+1:]
	}
	if trigger == "" {
		return i18n.T("не назначены", "not set")
	}
	return trigger
}

func (a *app) cancelCapture() {}

// platformSettings — чем вставлять: терминалам нужен Ctrl+Shift+V.
func (a *app) platformSettings() {
	ui.Watch(a.panel.paste.Get, func(v, _ string) {
		go func() { a.pastes <- v }()
	})
	ui.Divider()
	ui.Row().Style(setting).Children(func() {
		ui.Text(i18n.T("Вставка", "Paste with")).Style(label)
		a.choice(i18n.T("Вставка", "Paste with"), a.panel.paste, pasteCodes, pasteNames())
	})
}

// shortcut — кнопка с сочетанием; меняют его в настройках системы.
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

// convert превращает path в WAV.
func convert(path, out string) error {
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		return errors.New("ffmpeg is needed to read audio files, install the ffmpeg package")
	}
	return ffmpegConvert(ffmpeg, path, out)
}

// pasteTyper правит текст в поле вслед за черновиком. Wayland складывает
// набираемое с зажатыми модификаторами, поэтому ждёт, пока их отпустят.
type pasteTyper struct {
	keys  string
	fail  func(error)
	ready chan struct{} // закрыт, когда печатать можно
	next  chan string   // последний черновик, старые неважны
	quit  chan struct{}
	done  chan error

	once, quitOnce sync.Once
	paused         atomic.Bool
}

func (a *app) newWordTyper(*atomic.Bool) wordTyper {
	t := &pasteTyper{
		keys: a.cfg.Paste, fail: a.fail, ready: make(chan struct{}),
		next: make(chan string, 1), quit: make(chan struct{}), done: make(chan error, 1),
	}
	// Одну клавишу без модификаторов можно держать: набору она не мешает.
	single := make(chan bool, 1)
	mygo.RunOnMain(func() { single <- !strings.Contains(triggerLabel(a.panel.trigger.Peek()), "+") })
	if <-single {
		t.start()
	}
	go func() { t.done <- t.run() }()
	return t
}

func (t *pasteTyper) draft(text string) {
	if text == "" {
		return
	}
	for {
		select {
		case t.next <- text:
			return
		default:
		}
		select { // вытесняем устаревший
		case <-t.next:
		default:
		}
	}
}

func (t *pasteTyper) start() { t.once.Do(func() { close(t.ready) }) }

// finish заменяет черновик чистовым текстом: он точнее.
func (t *pasteTyper) finish(final string) error {
	if t.paused.Load() {
		time.Sleep(releaseDelay)
		t.paused.Store(false)
	}
	t.draft(final)
	t.start()
	close(t.next)
	return <-t.done
}

func (t *pasteTyper) pause() { t.paused.Store(true) }

func (t *pasteTyper) stop() { t.quitOnce.Do(func() { close(t.quit) }) }

func (t *pasteTyper) run() error {
	select {
	case <-t.ready:
	case <-t.quit:
		return nil
	}
	time.Sleep(releaseDelay)
	var editor *paste.Editor
	var err error
	defer func() {
		if editor != nil {
			if err := editor.Close(); err != nil {
				log.Print(err)
			}
		}
	}()
	for {
		select {
		case <-t.quit:
			return err
		case text, ok := <-t.next:
			if !ok {
				return err
			}
			if t.paused.Load() {
				continue // чистовой текст заменит пропущенное
			}
			if err != nil {
				continue // набор остановлен, ждём конца записи
			}
			if editor == nil {
				editor, err = paste.Edit(t.keys)
			}
			if err == nil {
				err = editor.Set(text)
			}
			if errors.Is(err, paste.ErrMoved) {
				err = errors.New(i18n.T("набор остановлен: открыто другое приложение", "typing stopped: another app became active"))
			}
			if err != nil {
				t.fail(err)
			}
		}
	}
}
