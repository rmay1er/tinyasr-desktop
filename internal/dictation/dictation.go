// Package dictation ведёт запись: клавиши, микрофон, движок, вставка текста.
// Об интерфейсе знает только через View.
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
	// Нажатия короче — случайные.
	minHold = 300 * time.Millisecond
	// Звук и поп-овер с задержкой, чтобы не срабатывать на шорткатах с той же клавишей.
	feedbackDelay = 150 * time.Millisecond
	// The engine works while the user speaks, so after the recording it needs at
	// most about as long again. This is added on top; later it counts as stuck.
	engineLimit = 20 * time.Second
)

// State — чем занято приложение.
type State int

const (
	Idle State = iota
	Recording
	Warning
)

func (s State) String() string {
	return [...]string{Idle: "idle", Recording: "recording", Warning: "warning"}[s]
}

// View показывает ход записи. Методы вызываются не с главного потока.
type View interface {
	// Status меняет состояние; message пусто, когда всё в порядке.
	Status(state State, message string)
	// Started: запись идёт. level — громкость от 0 до 1, live — будет черновик.
	Started(level func() float32, live bool)
	Draft(text string)
	// Recognizing: микрофон закрыт, идёт распознавание.
	Recognizing()
	// Hide убирает всё, что показали Started и Recognizing.
	Hide()
	// Recognized получает готовый текст до вставки.
	Recognized(text string)
	KeysCaptured(codes []uint16)
}

// Service владеет записью и настройками.
type Service struct {
	engine  string // папка с движком внутри приложения
	dir     string
	cfg     config.Config
	keys    *hotkey.Listener
	view    View
	changes chan func(*config.Config)
}

func New(engine, dir string, cfg config.Config, keys *hotkey.Listener, view View) *Service {
	return &Service{engine: engine, dir: dir, cfg: cfg, keys: keys, view: view, changes: make(chan func(*config.Config), 1)}
}

// Change меняет настройки и сохраняет их. Не ждёт, вызывать можно с любого потока.
func (s *Service) Change(change func(*config.Config)) {
	go func() { s.changes <- change }()
}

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
	shown   bool      // звук и поп-овер уже показаны
	mode    string    // режим на момент начала записи
	typer   wordTyper // режим «по словам», иначе nil
	tapped  bool      // начато касанием, а не удержанием
	free    bool      // клавиши уже отпущены, а запись идёт до следующего нажатия
}

// Run — единственная горутина, владеющая состоянием записи и настройками.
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
				// Останавливаем, когда отпустят: с зажатыми клавишами не допечатать.
				cur.free = false
				cur.typer.pause()
			case e.Kind == hotkey.Up && cur != nil && e.Tap && cur.typer != nil && !cur.tapped:
				cur.free, cur.tapped = true, true
				cur.typer.start()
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
	// После остановки микрофона, чтобы звук не попал в запись.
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
	// Прячем до вставки: она ещё полсекунды ждёт, чтобы вернуть буфер.
	s.view.Hide()
	if err != nil {
		s.fail(err)
		return
	}
	// В режиме «по словам» текст уже в поле.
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
