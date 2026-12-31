package hotkey

import "testing"

func TestTriggerLabel(t *testing.T) {
	for in, want := range map[string]string{
		"Press <Control><Alt>space": "Ctrl+Alt+Space",
		"Press <Alt><Super>space":   "Super+Alt+Space",
		"Нажмите <Super>d":          "Super+D",
		"Press F9":                  "F9",
		"Ctrl+Alt+Space":            "Ctrl+Alt+Space", // KDE
		"":                          "not set",
	} {
		if got := TriggerLabel(in); got != want {
			t.Errorf("TriggerLabel(%q) = %q, ждали %q", in, got, want)
		}
	}
}
