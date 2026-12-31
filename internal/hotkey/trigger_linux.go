package hotkey

import (
	"strings"

	"tinyasr-desktop/internal/i18n"
)

// TriggerLabel cleans up an answer of GNOME such as "Press <Control><Alt>space".
func TriggerLabel(trigger string) string {
	if i := strings.IndexByte(trigger, '<'); i >= 0 {
		trigger = trigger[i:]
		var mods string
		for _, m := range [][2]string{{"<Super>", "Super+"}, {"<Control>", "Ctrl+"}, {"<Alt>", "Alt+"}, {"<Shift>", "Shift+"}} {
			if rest := strings.Replace(trigger, m[0], "", 1); rest != trigger {
				trigger, mods = rest, mods+m[1]
			}
		}
		trigger = mods + strings.NewReplacer("<", "", ">", "+").Replace(trigger)
	} else {
		trigger = strings.TrimPrefix(trigger, "Press ")
	}
	if i := strings.LastIndexByte(trigger, '+') + 1; i < len(trigger) {
		trigger = trigger[:i] + strings.ToUpper(trigger[i:i+1]) + trigger[i+1:]
	}
	if trigger == "" {
		return i18n.T("не назначены", "not set")
	}
	return trigger
}
