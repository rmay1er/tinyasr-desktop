package main

import (
	"log"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"tinyasr-desktop/internal/asr"
	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/hotkey"
	"tinyasr-desktop/internal/recorder"
)

const (
	// Нажатия короче — случайные.
	minHold = 300 * time.Millisecond
	// Звук и поп-овер с задержкой, чтобы не срабатывать на шорткатах с той же клавишей.
	feedbackDelay = 150 * time.Millisecond
)

// wordTyper держит в активном поле текущий черновик.
type wordTyper interface {
	draft(text string)         // новый черновик, из другой горутины
	start()                    // клавиши отпущены: можно печатать
	pause()                    // клавиши снова зажаты: печатать нельзя
	finish(final string) error // запись кончилась, final — чистовой текст
	stop()                     // бросает набор
}

type take struct {
	session *asr.Session
	rec     *recorder.Recording
	started time.Time
	shown   bool         // звук и поп-овер уже показаны
	mode    string       // режим на момент начала записи
	clicked *atomic.Bool // щёлкнули мышью: по словам больше не правим
	typer   wordTyper    // режим «по словам», иначе nil
	tapped  bool         // начато касанием, а не удержанием
	free    bool         // клавиши уже отпущены, а запись идёт до следующего нажатия
}

// run — единственная горутина, владеющая состоянием записи и настройками.
func (a *app) run() {
	var cur *take
	var feedback <-chan time.Time
	for {
		select {
		case <-feedback:
			if cur != nil {
				cur.shown = true
				play(a.soundStart)
				a.over.show(cur.rec.Level, cur.mode == config.ModePreview)
			}
		case lang := <-a.langs:
			a.cfg.Lang = lang
			a.save()
		case mode := <-a.modes:
			a.cfg.Mode = mode
			a.save()
		case keys := <-a.pastes:
			a.cfg.Paste = keys
			a.save()
		case on := <-a.updates:
			a.cfg.NoUpdates = !on
			a.save()
		case e := <-a.keys.Events:
			switch {
			case e.Kind == hotkey.Down && cur == nil:
				if cur = a.begin(); cur != nil {
					feedback = time.After(feedbackDelay)
				}
			case e.Kind == hotkey.Down && cur.free:
				// Останавливаем, когда отпустят: с зажатыми клавишами не допечатать.
				cur.free = false
				cur.typer.pause()
			case e.Kind == hotkey.Up && cur != nil && e.Tap && cur.typer != nil && !cur.tapped:
				cur.free, cur.tapped = true, true
				cur.typer.start()
			case e.Kind == hotkey.Up && cur != nil:
				a.finish(cur)
				cur = nil
			case e.Kind == hotkey.Click && cur != nil:
				cur.clicked.Store(true)
			case e.Kind == hotkey.Cancel && cur != nil:
				a.abort(cur)
				cur = nil
			case e.Kind == hotkey.Captured:
				a.cfg.Keys = e.Codes
				a.save()
				mygo.RunOnMain(func() { a.panel.keyCaptured(e.Codes) })
			}
		}
	}
}

func (a *app) begin() *take {
	mode := a.cfg.Mode
	var live func(string)
	var typer wordTyper
	clicked := new(atomic.Bool)
	switch mode {
	case config.ModePreview:
		live = a.over.text
	case config.ModeWords:
		typer = a.newWordTyper(clicked)
		live = typer.draft
	}
	s, err := asr.Start(a.engine, a.cfg.Lang, live)
	if err != nil {
		a.fail(err)
		return nil
	}
	rec, err := recorder.Start(s.Push)
	if err != nil {
		s.Abort()
		if typer != nil {
			typer.stop()
		}
		a.fail(err)
		return nil
	}
	a.status(stateRecording, "")
	return &take{session: s, rec: rec, started: time.Now(), mode: mode, clicked: clicked, typer: typer}
}

func (a *app) abort(t *take) {
	_ = t.rec.Stop()
	t.session.Abort()
	if t.typer != nil {
		t.typer.stop()
	}
	a.over.hide()
	a.status(stateIdle, "")
}

func (a *app) finish(t *take) {
	if time.Since(t.started) < minHold {
		a.abort(t)
		return
	}
	released := time.Now()
	a.status(stateIdle, "")
	if err := t.rec.Stop(); err != nil {
		log.Print(err)
	}
	// После остановки микрофона, чтобы звук не попал в запись.
	if t.shown {
		play(a.soundStop)
		a.over.busy()
	}
	text, err := t.session.Finish()
	if t.typer != nil && err == nil {
		err = t.typer.finish(text)
	} else if t.typer != nil {
		t.typer.stop()
	}
	// Прячем до вставки: она ещё полсекунды ждёт, чтобы вернуть буфер.
	a.over.hide()
	if err != nil {
		a.fail(err)
		return
	}
	if text != "" {
		mygo.RunOnMain(func() { a.panel.last.Set(text) })
	}
	// В режиме «по словам» текст уже в поле.
	if t.mode != config.ModeWords && text != "" {
		if err := a.insert(text, released); err != nil {
			a.fail(err)
			return
		}
	}
	a.status(stateIdle, "")
}

func (a *app) save() {
	if err := config.Save(a.dir, a.cfg); err != nil {
		a.fail(err)
	}
}

func (a *app) fail(err error) {
	log.Print(err)
	a.status(stateWarning, err.Error())
}
