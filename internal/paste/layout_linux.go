package paste

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

// keycodes are the places of the paste keys on the keyboard (evdev codes).
var keycodes = map[int32]int32{keysymControl: 29, keysymShift: 42, keysymV: 47, keysymShiftV: 47}

func isLetter(sym int32) bool { return sym == keysymV || sym == keysymShiftV }

// nonLatin are the XKB layouts without Latin letters.
var nonLatin = []string{
	"af", "am", "ara", "bd", "bg", "bt", "by", "dz", "et", "ge", "gr", "il", "in", "iq", "ir", "kg", "kh", "kz", "la",
	"lk", "mk", "mm", "mn", "mv", "np", "pk", "rs", "ru", "sy", "th", "tj", "ua",
}

var sourceName = regexp.MustCompile(`\('xkb', '([^']+)'\)`)

// systemLatinLayout tells whether the current layout has Latin letters. Only GNOME
// is asked: it drops a letter that the layout does not have.
func systemLatinLayout() bool {
	if !strings.Contains(os.Getenv("XDG_CURRENT_DESKTOP"), "GNOME") {
		return true
	}
	get := func(key string) string {
		out, _ := exec.Command("gsettings", "get", "org.gnome.desktop.input-sources", key).Output()
		return string(out)
	}
	recent := get("mru-sources")
	if !strings.Contains(recent, "'") { // never switched: the first one is in use
		recent = get("sources")
	}
	return isLatin(recent)
}

// isLatin takes a list of input sources, the current one first.
func isLatin(sources string) bool {
	first, _, _ := strings.Cut(sources, "),")
	m := sourceName.FindStringSubmatch(strings.TrimSuffix(strings.TrimSpace(first), "]") + ")")
	if m == nil {
		return true // an input method, or nothing is known
	}
	layout, variant, _ := strings.Cut(m[1], "+")
	return !slices.Contains(nonLatin, layout) || strings.Contains(variant, "latin") || layout == "in" && variant == "eng"
}
