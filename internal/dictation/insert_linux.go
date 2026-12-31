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

// Столько после отпускания сочетания ждём, пока поднимут все его клавиши:
// с зажатым Alt вставка стала бы другим шорткатом.
const releaseDelay = 350 * time.Millisecond

// insert вставляет распознанный текст в активное поле.
func (s *Service) insert(text string, released time.Time) error {
	time.Sleep(time.Until(released.Add(releaseDelay)))
	return paste.Text(text, s.cfg.Paste)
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

func (s *Service) newWordTyper(*atomic.Bool) wordTyper {
	t := &pasteTyper{
		keys: s.cfg.Paste, fail: s.fail, ready: make(chan struct{}),
		next: make(chan string, 1), quit: make(chan struct{}), done: make(chan error, 1),
	}
	// Одну клавишу без модификаторов можно держать: набору она не мешает.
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
