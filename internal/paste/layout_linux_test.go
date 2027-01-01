package paste

import (
	"slices"
	"testing"

	"tinyasr-desktop/internal/portal/portaltest"
)

func TestIsLatin(t *testing.T) {
	for sources, want := range map[string]bool{
		"[('xkb', 'us'), ('xkb', 'ara')]\n":    true,
		"[('xkb', 'ara'), ('xkb', 'us')]\n":    false,
		"[('xkb', 'ara')]\n":                   false,
		"[('xkb', 'ru+phonetic')]\n":           false,
		"[('xkb', 'rs')]\n":                    false,
		"[('xkb', 'rs+latin')]\n":              true,
		"[('xkb', 'us+dvorak')]\n":             true,
		"[('ibus', 'mozc-jp'), ('xkb', 'ru')]": true,
		"@a(ss) []\n":                          true,
		"":                                     true,
	} {
		if got := isLatin(sources); got != want {
			t.Errorf("%q: %v, want %v", sources, got, want)
		}
	}
}

// Arabic has no V: its key is pressed by its place, and terminals get Insert where they can.
func TestKeysWithoutLatinLetters(t *testing.T) {
	press := func(keys ...int32) (want []portaltest.Key) {
		for _, k := range keys {
			want = append(want, portaltest.Key{Sym: k, State: 1})
		}
		for _, k := range slices.Backward(keys) {
			want = append(want, portaltest.Key{Sym: k})
		}
		return want
	}
	for app, want := range map[string][]portaltest.Key{
		"Firefox": press(29, 47),
		"ptyxis":  press(keysymControl, keysymShift, keysymInsert),
		"kitty":   press(29, 42, 47),
	} {
		p, _ := setup(t, "", app)
		latinLayout = func() bool { return false }
		if err := Text("hello", KeysAuto); err != nil {
			t.Fatal(err)
		}
		p.Do(func() {
			if !slices.Equal(p.Keys, want) {
				t.Errorf("%s: keys %v, want %v", app, p.Keys, want)
			}
		})
		p.Stop()
	}
}
