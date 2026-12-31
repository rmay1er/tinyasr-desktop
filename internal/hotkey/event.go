// Package hotkey watches the key or the shortcut that is held during a recording.
package hotkey

type Kind int

const (
	Down     Kind = iota // the whole shortcut is held
	Up                   // at least one of its keys was released
	Cancel               // another key was pressed meanwhile: it was a different shortcut
	Captured             // choosing keys: the caught shortcut is in Codes
)

type Event struct {
	Kind  Kind
	Codes []uint16
	Tap   bool // Up: the shortcut was tapped, not held (only Linux)
}
