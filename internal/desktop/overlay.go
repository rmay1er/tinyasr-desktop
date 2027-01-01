package desktop

import (
	_ "embed"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tinyasr-desktop/internal/i18n"
)

// A "pop": a bubble going up at the start and down at the stop.
var (
	//go:embed sounds/start.wav
	startWAV []byte
	//go:embed sounds/stop.wav
	stopWAV []byte
)

// writeSound puts a sound into the data folder: players only play files.
func writeSound(dir, name string, data []byte) (string, error) {
	path := filepath.Join(dir, name)
	// At the first start the folder does not exist yet.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return path, err
	}
	return path, os.WriteFile(path, data, 0o600)
}

func play(path string) {
	cmd, err := playCommand(path)
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		log.Print(err)
		return
	}
	go func() { _ = cmd.Wait() }()
}

const (
	// The window is larger than the pill by margin on each side: room for the shadow and the spring.
	margin     = 10
	overlayH   = 44
	pillH      = 24
	pillW      = 80  // only the wave
	livePillW  = 320 // the wave and text
	waveW      = pillW - 22
	liveRunes  = 32 // how many last letters of the text fit next to the wave
	overlayGap = 2

	bars       = 14
	barStep    = 80 * time.Millisecond
	exitLength = 180 * time.Millisecond
)

// overlay is the popover with the wave. It takes no focus and no clicks.
// The fields below win change only on the main thread.
type overlay struct {
	win  *mygo.Window
	view *waveView
	gen  int // cancels a delayed hide after a new show
}

// newOverlay is called on the main thread after the app has started.
func newOverlay() *overlay {
	o := &overlay{view: newWaveView()}
	o.win = mygo.NewWindow(mygo.WindowOptions{
		// Without a title it gets the one of the panel, and the GNOME extension
		// would put it under the icon too.
		Title:         "TinyASR Desktop Recording",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableFocus:  true,
		DisableShadow: true,
		Width:         overlayWidth(false),
		Height:        overlayH,
		Content:       ui.View(o.view.build),
	})
	o.win.SetIgnoreMouseEvents(true)
	return o
}

// show displays the popover.
// level returns the microphone volume from 0 to 1; live leaves room for text.
func (o *overlay) show(level func() float32, live bool) {
	width := overlayWidth(live)
	x, y := overlayPosition(width)
	mygo.RunOnMain(func() {
		o.gen++
		gen := o.gen
		o.view.reset(level, live)
		o.win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: width, Height: overlayH})
		o.win.ShowInactive()
		// The pill appears a frame later than the window, otherwise there is no entrance animation.
		time.AfterFunc(20*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				if o.gen == gen {
					o.view.visible.Set(true)
				}
			})
		})
	})
}

// text shows the end of the draft.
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

// busy turns the wave into running dots: recognition is in progress.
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

// waveView is the content of the window: the pill and what is drawn in it.
type waveView struct {
	visible *ui.Signal[bool]
	live    *ui.Signal[bool]
	words   *ui.Signal[string]
	busy    bool
	level   func() float32
	history [bars]float32
	current float32
	since   time.Duration // since the last shift of the wave
	phase   float64       // seconds, for the dots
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
	// Without this the window is filled with the theme background, which shows under the pill.
	ui.Current().Root().Style(s.Background(s.Transparent))

	var canvas ui.Element
	start := waveLoop(func(delta time.Duration) bool {
		v.tick(delta)
		canvas.Repaint()
		return v.visible.Peek()
	})
	ui.Effect(func() {
		if v.visible.Get() {
			start()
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
	// Smoothing: fast up, slower down.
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
		// Older bars are paler.
		p.Fill(bar, s.RGBA(100, 210, 255, 0.3+0.7*float32(i)/(bars-1)), barW/2)
	}
}
