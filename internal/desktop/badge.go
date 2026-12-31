package desktop

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// waveTime is the length of one animation of the wave in the header.
const waveTime = 1200 * time.Millisecond

// restHeights are the heights of the icon bars on an 18×18 grid.
var restHeights = [...]float64{3, 8, 13, 7, 3}

// waveAnim returns the height of bar i at the moment t (0…1). At the start and at
// the end it is the height in the icon, so that the movement does not break off.
type waveAnim func(t float64, i int) float64

var waveAnims = []waveAnim{
	// Singing: the bars jump out of step. Plays when the panel opens.
	func(t float64, i int) float64 {
		env := math.Sin(math.Pi * t)
		jump := 3 + 10*math.Abs(math.Sin(t*11+float64(i)*1.1))
		return restHeights[i]*(1-env) + jump*env
	},
	// A wave runs from left to right.
	func(t float64, i int) float64 {
		d := t*9 - 2.5 - float64(i)
		return min(restHeights[i]+7*math.Exp(-d*d), 15)
	},
	// Two heartbeats.
	func(t float64, i int) float64 {
		beat := func(at float64) float64 { return math.Exp(-math.Pow((t-at)/0.08, 2)) }
		return min(restHeights[i]*(1+0.8*beat(0.25)+0.6*beat(0.55)), 15)
	},
	// The bars shrink to dots one by one and grow back.
	func(t float64, i int) float64 {
		local := min(max(t*1.4-float64(i)*0.1, 0), 1)
		return restHeights[i] * (1 - math.Sin(math.Pi*local))
	},
	// The shape scrolls around and returns to its place.
	func(t float64, i int) float64 {
		n := len(restHeights)
		pos := float64(i) + float64(n)*t*t*(3-2*t)
		a := int(pos)
		f := pos - float64(a)
		return restHeights[a%n]*(1-f) + restHeights[(a+1)%n]*f
	},
}

// badgeWave is the wave in the header: it "sings" when the panel opens and then
// plays a random animation from time to time while the panel is open.
func (p *panel) badgeWave() {
	var elapsed time.Duration
	var canvas ui.Element
	var timer *time.Timer
	current := 0
	play := ui.NewSignal(0) // changes when it is time to play the next one
	opened := p.opened

	loop := ui.OnFrame(func(f ui.Frame) bool {
		elapsed += f.Delta
		canvas.Repaint()
		return elapsed < waveTime
	})
	var schedule func()
	schedule = func() {
		pause := 4*time.Second + rand.N(5*time.Second)
		timer = time.AfterFunc(pause, func() {
			mygo.RunOnMain(func() {
				// The panel was closed or opened again: this timer is no longer needed.
				if p.win == nil || p.opened != opened {
					return
				}
				// Any other one, not the same twice in a row.
				current = (current + 1 + rand.IntN(len(waveAnims)-1)) % len(waveAnims)
				elapsed = 0
				play.Set(play.Peek() + 1)
				schedule()
			})
		})
	}
	ui.Effect(func() {
		play.Get()
		loop.Start()
	})
	schedule()
	ui.OnCleanup(func() { timer.Stop() })

	canvas = ui.Box().Style(s.Width(20), s.Height(20)).Draw(func(dc *ui.Painter, r ui.Rect) {
		k := r.W / 18
		t := min(elapsed.Seconds()/waveTime.Seconds(), 1)
		for i := range restHeights {
			h := float32(waveAnims[current](t, i)+1.8) * k // 1.8 is for the rounded ends
			bar := ui.Rect{X: r.X + (1.1+3.5*float32(i))*k, Y: r.Y + (r.H-h)/2, W: 1.8 * k, H: h}
			dc.Fill(bar, s.Palette.Accent, 0.9*k)
		}
	})
}
