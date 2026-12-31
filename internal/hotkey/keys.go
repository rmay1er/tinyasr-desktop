package hotkey

import (
	"cmp"
	"slices"
	"strings"

	"tinyasr-desktop/internal/i18n"
)

// CGEventFlags bits that tell the left and the right modifier keys apart.
var modifierFlags = map[uint16]uint64{
	54: 0x10, 55: 0x08, // ⌘ right, left
	56: 0x02, 60: 0x04, // ⇧ left, right
	58: 0x20, 61: 0x40, // ⌥ left, right
	59: 0x01, 62: 0x2000, // ⌃ left, right
	63: 0x800000, // fn
}

// Key is how to show a key.
type Key struct {
	Symbol string
	Side   string // "L" or "R" for paired modifiers
	order  int    // the order in a shortcut, as in macOS menus: fn ⌃ ⌥ ⇧ ⌘, then F1–F20
}

var keys = map[uint16]Key{
	63: {"fn", "", 0},
	59: {"⌃", "L", 1}, 62: {"⌃", "R", 1},
	58: {"⌥", "L", 2}, 61: {"⌥", "R", 2},
	56: {"⇧", "L", 3}, 60: {"⇧", "R", 3},
	55: {"⌘", "L", 4}, 54: {"⌘", "R", 4},
	122: {"F1", "", 5}, 120: {"F2", "", 5}, 99: {"F3", "", 5}, 118: {"F4", "", 5},
	96: {"F5", "", 5}, 97: {"F6", "", 5}, 98: {"F7", "", 5}, 100: {"F8", "", 5},
	101: {"F9", "", 5}, 109: {"F10", "", 5}, 103: {"F11", "", 5}, 111: {"F12", "", 5},
	105: {"F13", "", 5}, 107: {"F14", "", 5}, 113: {"F15", "", 5}, 106: {"F16", "", 5},
	64: {"F17", "", 5}, 79: {"F18", "", 5}, 80: {"F19", "", 5}, 90: {"F20", "", 5},
}

// Info returns how to show a key.
func Info(code uint16) Key {
	if k, ok := keys[code]; ok {
		return k
	}
	return Key{Symbol: "?"}
}

// SideName returns the side as a word. The mark "R" was read as the key R.
func (k Key) SideName() string {
	switch k.Side {
	case "L":
		return i18n.T("левый", "left")
	case "R":
		return i18n.T("правый", "right")
	}
	return ""
}

// Label returns the shortcut as one string, for example "right ⌥ + right ⌘".
func Label(codes []uint16) string {
	parts := make([]string, len(codes))
	for i, c := range codes {
		k := Info(c)
		parts[i] = strings.TrimSpace(k.SideName() + " " + k.Symbol)
	}
	return strings.Join(parts, " + ")
}

func sortCodes(codes []uint16) {
	slices.SortFunc(codes, func(a, b uint16) int {
		return cmp.Or(cmp.Compare(Info(a).order, Info(b).order), cmp.Compare(a, b))
	})
}
