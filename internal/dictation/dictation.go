// Package dictation runs a recording: the keys, the microphone, the engine, inserting the text.
// It knows about the interface only through View.
package dictation

import (
	"errors"
	"log"
	"time"

	"tinyasr-desktop/internal/asr"
	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/hotkey"
	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/recorder"
)

const (
	// Shorter presses are accidental.
	minHold = 300 * time.Millisecond
	// The sound and the popover are delayed, so that shortcuts with the same key do not trigger them.
	feedbackDelay = 150 * time.Millisecond
	// The engine works while the user speaks, so after the recording it needs at
	// most about as long again. This is added on top; later it counts as stuck.
	engineLimit = 20 * time.Second
)

// State is what the app is doing.
type State int

const (
	Idle State = iota
	Recording
	Warning
)

func (s State) String() string {
	return [...]string{Idle: "idle", Recording: "recording", Warning: "warning"}[s]
}

// View shows the progress of a recording. The methods are not called on the main thread.
type View interface {
	// Status changes the state; message is empty when everything is fine.
	Status(state State, message string)
	// Started: the recording is on. level is the volume from 0 to 1, live means that drafts will come.
	Started(level func() float32, live bool)
	Draft(text string)
	// Recognizing: the microphone is closed, recognition is in progress.
	Recognizing()
	// Hide removes everything that Started and Recognizing have shown.
	Hide()
	// Recognized gets the finished text before it is inserted.
	Recognized(text string)
	KeysCaptured(codes []uint16)
}

// Service owns the recording and the settings.
type Service struct {
	engine  string // the folder with the engine inside the app
	dir     string
	cfg     config.Config
	keys    *hotkey.Listener
	view    View
	changes chan func(*config.Config)
}

func New(engine, dir string, cfg config.Config, keys *hotkey.Listener, view View) *Service {
	return &Service{engine: engine, dir: dir, cfg: cfg, keys: keys, view: view, changes: make(chan func(*config.Config), 1)}
}

// Change changes the settings and saves them. It does not wait and may be called from any thread.
func (s *Service) Change(change func(*config.Config)) {
	go func() { s.changes <- change }()
}

// wordTyper keeps the current draft in the active field.
type wordTyper interface {
	draft(text string)         // a new draft, from another goroutine
	start()                    // the keys are released: typing is allowed
	pause()                    // the keys are held again: no typing
	finish(final string) error // the recording is over, final is the final text
	stop()                     // abandons typing
}

type take struct {
	session *asr.Session
	rec     *recorder.Recording
	started time.Time
	shown   bool      // the sound and the popover have been shown
	mode    string    // the mode when the recording started
	typer   wordTyper // the "By word" mode, otherwise nil
	tapped  bool      // started by a tap, not by holding
	free    bool      // the keys are released, but the recording goes on until the next press
}

// Run is the only goroutine that owns the state of the recording and the settings.
func (s *Service) Run() {
	var cur *take
	var feedback <-chan time.Time
	for {
		var failed <-chan struct{}
		if cur != nil {
			failed = cur.rec.Failed()
		}
		select {
		case <-failed:
			// Now, not on release: the user would go on speaking into nothing.
			s.finish(cur)
			cur = nil
		case <-feedback:
			if cur != nil {
				cur.shown = true
				s.view.Started(cur.rec.Level, cur.mode == config.ModePreview)
			}
		case change := <-s.changes:
			change(&s.cfg)
			s.save()
		case e := <-s.keys.Events:
			switch {
			case e.Kind == hotkey.Down && cur == nil:
				if cur = s.begin(); cur != nil {
					feedback = time.After(feedbackDelay)
				}
			case e.Kind == hotkey.Down && cur.free:
				// Stop on release: the rest cannot be typed while the keys are held.
				cur.free = false
				if cur.typer != nil {
					cur.typer.pause()
				}
			case e.Kind == hotkey.Up && cur != nil && e.Tap && !cur.tapped:
				cur.free, cur.tapped = true, true
				if cur.typer != nil {
					cur.typer.start()
				}
			case e.Kind == hotkey.Up && cur != nil:
				s.finish(cur)
				cur = nil
			case e.Kind == hotkey.Cancel && cur != nil:
				s.abort(cur)
				cur = nil
			case e.Kind == hotkey.Captured:
				s.cfg.Keys = e.Codes
				s.save()
				s.view.KeysCaptured(e.Codes)
			}
		}
	}
}

func (s *Service) begin() *take {
	mode := s.cfg.Mode
	var live func(string)
	var typer wordTyper
	switch mode {
	case config.ModePreview:
		live = s.view.Draft
	case config.ModeWords:
		typer = s.newWordTyper()
		live = typer.draft
	}
	session, err := asr.Start(s.engine, s.cfg.Lang, live)
	if err != nil {
		s.fail(err)
		return nil
	}
	rec, err := recorder.Start(session.Push)
	if err != nil {
		session.Abort()
		if typer != nil {
			typer.stop()
		}
		s.fail(err)
		return nil
	}
	prepareInsert()
	s.view.Status(Recording, "")
	return &take{session: session, rec: rec, started: time.Now(), mode: mode, typer: typer}
}

func (s *Service) abort(t *take) {
	t.session.Kill() // first: a stuck engine would also block the microphone
	_ = t.rec.Stop()
	t.session.Abort()
	if t.typer != nil {
		t.typer.stop()
	}
	s.view.Hide()
	s.view.Status(Idle, "")
}

func (s *Service) finish(t *take) {
	released := time.Now()
	held := released.Sub(t.started)
	// Before stopping the microphone: a stuck engine would block that too.
	limit := time.AfterFunc(engineLimit+held, t.session.Kill)
	micErr := t.rec.Stop()
	if held < minHold && micErr == nil {
		limit.Stop()
		s.abort(t)
		return
	}
	s.view.Status(Idle, "")
	// After the microphone has stopped, so that the sound does not get into the recording.
	if t.shown {
		s.view.Recognizing()
	}
	text, err := t.session.Finish()
	if !limit.Stop() && err != nil {
		log.Print(err)
		err = errors.New(i18n.T("распознавание зависло и остановлено, попробуй ещё раз", "recognition got stuck and was stopped, try again"))
	}
	// Before inserting: if that fails, the text can still be copied from the panel.
	if err == nil && text != "" {
		s.view.Recognized(text)
	}
	if err == nil && micErr != nil {
		// The beginning stays in the panel, but half a phrase is not inserted.
		log.Print(micErr)
		err = errors.New(i18n.T("микрофон отключился, запись оборвалась", "the microphone disconnected, the recording was cut short"))
	}
	if t.typer != nil && err == nil {
		err = t.typer.finish(text)
	} else if t.typer != nil {
		t.typer.stop()
	}
	// Hide before inserting: that takes another half a second to restore the clipboard.
	s.view.Hide()
	if err != nil {
		s.fail(err)
		return
	}
	// In the "By word" mode the text is already in the field.
	if t.mode != config.ModeWords && text != "" {
		if err := s.insert(text, released); err != nil {
			s.fail(err)
			return
		}
	}
	s.view.Status(Idle, "")
}

func (s *Service) save() {
	if err := config.Save(s.dir, s.cfg); err != nil {
		s.fail(err)
	}
}

func (s *Service) fail(err error) {
	log.Print(err)
	s.view.Status(Warning, err.Error())
}
