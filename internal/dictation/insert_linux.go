package dictation

import (
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/paste"
)

// How long to wait after the release until all keys of the shortcut are up:
// with Alt held, pasting would become a different shortcut.
const releaseDelay = 350 * time.Millisecond

// prepareInsert is called when the recording starts.
func prepareInsert() { paste.Look() }

// insert puts the recognized text into the active field.
func (s *Service) insert(text string, released time.Time) error {
	time.Sleep(time.Until(released.Add(releaseDelay)))
	return paste.Text(text, s.cfg.Paste)
}

// pasteTyper corrects the text in the field to follow the draft. Wayland combines
// what is typed with the modifiers held, so it waits until they are released.
type pasteTyper struct {
	keys  string
	fail  func(error)
	ready chan struct{} // closed when typing is allowed
	next  chan string   // the latest draft, older ones do not matter
	quit  chan struct{}
	done  chan error

	once, quitOnce sync.Once
	paused         atomic.Bool
}

func (s *Service) newWordTyper() wordTyper {
	t := &pasteTyper{
		keys: s.cfg.Paste, fail: s.fail, ready: make(chan struct{}),
		next: make(chan string, 1), quit: make(chan struct{}), done: make(chan error, 1),
	}
	// A single key without modifiers may be held: it does not get in the way of typing.
	if s.keys.Single() {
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
		select { // push out the outdated one
		case <-t.next:
		default:
		}
	}
}

func (t *pasteTyper) start() { t.once.Do(func() { close(t.ready) }) }

// finish replaces the draft with the final text: it is more accurate.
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
				continue // the final text will replace what was skipped
			}
			if err != nil {
				continue // typing has stopped, wait for the end of the recording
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
