package dictation

import (
	"time"

	"tinyasr-desktop/internal/paste"
)

func prepareInsert() {}

// insert puts the recognized text into the active field.
func (s *Service) insert(text string, _ time.Time) error { return paste.Text(text) }

// liveTyper types right during the recording: the record key does not get in the way.
type liveTyper func(string)

func (t liveTyper) draft(text string) { t(text) }
func (liveTyper) start()              {}

// finish replaces the draft with the final text: it is more accurate.
func (t liveTyper) finish(final string) error { t(final); return nil }
func (liveTyper) pause()                      {}
func (liveTyper) stop()                       {}

// newWordTyper keeps the current draft in the field: erases the tail that differs and types the rest.
func (s *Service) newWordTyper() wordTyper {
	inputs := s.keys.Inputs()
	var typed []rune
	return liveTyper(func(draft string) {
		next := []rune(draft)
		// After a click or typing the cursor may be elsewhere, and erasing would hit other text.
		if s.keys.Inputs() != inputs || len(next) == 0 {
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
