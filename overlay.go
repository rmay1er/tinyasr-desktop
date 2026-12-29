package main

import (
	_ "embed"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tinyasr-desktop/internal/caret"
	"tinyasr-desktop/internal/i18n"
)

// «Поп»: пузырёк вверх на старте, вниз на стопе.
var (
	//go:embed sounds/start.wav
	startWAV []byte
	//go:embed sounds/stop.wav
	stopWAV []byte
)

// writeSound кладёт звук в папку данных: afplay играет только файлы.
func writeSound(dir, name string, data []byte) (string, error) {
	path := filepath.Join(dir, name)
	// При первом запуске папки ещё нет.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return path, err
	}
	return path, os.WriteFile(path, data, 0o600)
}

func play(path string) {
	cmd := exec.Command("afplay", path)
	if err := cmd.Start(); err != nil {
		log.Print(err)
		return
	}
	go func() { _ = cmd.Wait() }()
}

const (
	// Окно больше капсулы: запас под тень и пружину.
	// Окно больше капсулы на margin с каждой стороны: запас под пружину.
	margin     = 10
	overlayH   = 44
	pillH      = 24
	pillW      = 80  // только волна
	livePillW  = 320 // волна и текст
	waveW      = pillW - 22
	liveRunes  = 32 // сколько последних букв текста помещается рядом с волной
	overlayGap = 2

	bars       = 14
	barStep    = 80 * time.Millisecond
	exitLength = 180 * time.Millisecond
)

// overlay — поп-овер с волной. Не берёт фокус и не ловит клики.
// Поля ниже win меняются только на главном потоке.
type overlay struct {
	win  *mygo.Window
	view *waveView
	gen  int // отменяет отложенное скрытие после нового show
}

// newOverlay вызывается на главном потоке после запуска приложения.
func newOverlay() *overlay {
	o := &overlay{view: newWaveView()}
	o.win = mygo.NewWindow(mygo.WindowOptions{
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableFocus:  true,
		DisableShadow: true,
		Width:         pillW + 2*margin,
		Height:        overlayH,
		Content:       ui.View(o.view.build),
	})
	o.win.SetIgnoreMouseEvents(true)
	return o
}

// show ставит поп-овер над текстовым курсором, а если его не видно — у мыши.
// level возвращает громкость микрофона от 0 до 1; live оставляет место под текст.
func (o *overlay) show(level func() float32, live bool) {
	width := pillW + 2*margin
	if live {
		width = livePillW + 2*margin
	}
	var x, top, bottom int
	if r, ok := caret.Find(); ok {
		x, top, bottom = int(r.X), int(r.Y), int(r.Y+r.H)
	} else {
		p := mygo.Screen.CursorScreenPoint()
		x, top, bottom = p.X, p.Y, p.Y+16
	}
	area := mygo.Screen.DisplayNearestPoint(mygo.Point{X: x, Y: top}).WorkArea
	y := top - overlayH - overlayGap
	if y < area.Y {
		y = bottom + overlayGap
	}
	x = max(area.X, min(x-margin, area.X+area.Width-width))
	mygo.RunOnMain(func() {
		o.gen++
		gen := o.gen
		o.view.reset(level, live)
		o.win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: width, Height: overlayH})
		o.win.ShowInactive()
		// Капсула появляется кадром позже окна, иначе анимации входа не будет.
		time.AfterFunc(20*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				if o.gen == gen {
					o.view.visible.Set(true)
				}
			})
		})
	})
}

// text показывает конец чернового текста.
func (o *overlay) text(text string) {
	if r := []rune(text); len(r) > liveRunes {
		text = "…" + string(r[len(r)-liveRunes:])
	}
	mygo.RunOnMain(func() {
		if text != "" {
			o.view.words.Set(text)
		}
	})
}

// busy меняет волну на бегущие точки: идёт распознавание.
func (o *overlay) busy() {
	mygo.RunOnMain(func() { o.view.busy = true })
}

func (o *overlay) hide() {
	mygo.RunOnMain(func() {
		o.gen++
		gen := o.gen
		o.view.visible.Set(false)
		time.AfterFunc(exitLength, func() {
			mygo.RunOnMain(func() {
				if o.gen == gen {
					o.win.Hide()
				}
			})
		})
	})
}

// waveView — содержимое окна: капсула и то, что в ней нарисовано.
type waveView struct {
	visible *ui.Signal[bool]
	live    *ui.Signal[bool]
	words   *ui.Signal[string]
	busy    bool
	level   func() float32
	history [bars]float32
	current float32
	since   time.Duration // с последнего сдвига волны
	phase   float64       // секунды, для точек
}

func newWaveView() *waveView {
	return &waveView{visible: ui.NewSignal(false), live: ui.NewSignal(false), words: ui.NewSignal("")}
}

func (v *waveView) reset(level func() float32, live bool) {
	v.live.Set(live)
	v.words.Set(i18n.T("Говори…", "Speak…"))
	v.level, v.busy, v.current, v.since = level, false, 0, 0
	v.history = [bars]float32{}
}

func (v *waveView) build() {
	// Без этого окно заливается фоном темы, и под капсулой видна подложка.
	ui.Current().Root().Style(s.Background(s.Transparent))

	var canvas ui.Element
	loop := ui.OnFrame(func(f ui.Frame) bool {
		v.tick(f.Delta)
		canvas.Repaint()
		return v.visible.Peek()
	})
	ui.Effect(func() {
		if v.visible.Get() {
			loop.Start()
		}
	})

	pill := s.Of(
		s.Height(pillH),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
		s.Radius(pillH/2), s.Background(s.RGBA(28, 28, 30, 0.94)),
		ui.Animate(&ui.Transition{Animation: ui.Bouncy, ExitDuration: exitLength}),
		s.Enter(s.Opacity(0), s.Y(10), s.Scale(0.6)),
		s.Exit(s.Opacity(0), s.Y(6), s.Scale(0.8)),
	)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Show(v.visible, func() {
			ui.Row().Style(s.Dynamic(func() s.Attr {
				if v.live.Get() {
					return s.Of(pill, s.Width(livePillW))
				}
				return s.Of(pill, s.Width(pillW))
			})).Children(func() {
				canvas = ui.Box().Style(s.Width(waveW), s.Height(pillH-8)).Draw(v.draw)
				ui.Show(v.live, func() {
					ui.Text(v.words).Style(
						s.Width(livePillW-waveW-30), s.FontSize(12),
						s.TextColor(s.RGB(255, 255, 255)),
					)
				})
			})
		})
	})
}

func (v *waveView) tick(delta time.Duration) {
	v.phase += delta.Seconds()
	if v.busy || v.level == nil {
		return
	}
	// Сглаживание: быстро вверх, медленнее вниз.
	target, k := v.level(), float32(0.15)
	if target > v.current {
		k = 0.5
	}
	v.current += (target - v.current) * k
	for v.since += delta; v.since >= barStep; v.since -= barStep {
		copy(v.history[:], v.history[1:])
		v.history[bars-1] = v.current
	}
}

func (v *waveView) draw(p *ui.Painter, r ui.Rect) {
	midX, midY := r.X+r.W/2, r.Y+r.H/2
	if v.busy {
		for i := range 3 {
			wave := math.Max(0, math.Sin(v.phase*7-float64(i)*0.9))
			dot := ui.Rect{X: midX + float32(i-1)*8 - 2, Y: midY - 2 - float32(wave)*2, W: 4, H: 4}
			p.Fill(dot, s.RGBA(255, 255, 255, 0.4+0.6*float32(wave)), 2)
		}
		return
	}
	const barW = 2.5
	step := (r.W - barW) / (bars - 1)
	for i, level := range v.history {
		h := barW + level*(r.H-barW)
		bar := ui.Rect{X: r.X + float32(i)*step, Y: midY - h/2, W: barW, H: h}
		// Старые столбики бледнее.
		p.Fill(bar, s.RGBA(100, 210, 255, 0.3+0.7*float32(i)/(bars-1)), barW/2)
	}
}
