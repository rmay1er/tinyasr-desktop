package dictation

import (
	"sync/atomic"
	"time"

	"tinyasr-desktop/internal/paste"
)

// insert вставляет распознанный текст в активное поле.
func (s *Service) insert(text string, _ time.Time) error { return paste.Text(text) }

// liveTyper печатает прямо во время записи: клавиша записи набору не мешает.
type liveTyper func(string)

func (t liveTyper) draft(text string) { t(text) }
func (liveTyper) start()              {}
func (liveTyper) finish(string) error { return nil }
func (liveTyper) pause()              {}
func (liveTyper) stop()               {}

// newWordTyper держит в поле текущий черновик: стирает разошедшийся хвост и допечатывает.
func (s *Service) newWordTyper(stop *atomic.Bool) wordTyper {
	var typed []rune
	return liveTyper(func(draft string) {
		next := []rune(draft)
		// После щелчка курсор мог уехать, и стирание задело бы чужой текст.
		if stop.Load() || len(next) == 0 {
			return
		}
		same := 0
		for same < len(typed) && same < len(next) && typed[same] == next[same] {
			same++
		}
		if err := paste.Erase(len(typed) - same); err != nil {
			s.fail(err)
			return
		}
		if err := paste.Type(string(next[same:])); err != nil {
			s.fail(err)
			return
		}
		typed = next
	})
}
