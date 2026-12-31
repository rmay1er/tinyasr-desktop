package desktop

import "testing"

func TestUseXWayland(t *testing.T) {
	for _, c := range []struct {
		name   string
		env    map[string]string
		layers bool
		want   bool
	}{
		{"GNOME", map[string]string{"WAYLAND_DISPLAY": "w", "DISPLAY": ":0", "XDG_CURRENT_DESKTOP": "ubuntu:GNOME"}, true, true},
		{"KDE with layers", map[string]string{"WAYLAND_DISPLAY": "w", "DISPLAY": ":0", "XDG_CURRENT_DESKTOP": "KDE"}, true, false},
		{"KDE without layers", map[string]string{"WAYLAND_DISPLAY": "w", "DISPLAY": ":0", "XDG_CURRENT_DESKTOP": "KDE"}, false, true},
		{"without XWayland", map[string]string{"WAYLAND_DISPLAY": "w", "XDG_CURRENT_DESKTOP": "GNOME"}, false, false},
		{"X11", map[string]string{"DISPLAY": ":0"}, false, false},
		{"the user's choice", map[string]string{"GDK_BACKEND": "wayland", "WAYLAND_DISPLAY": "w", "DISPLAY": ":0"}, false, false},
	} {
		if got := useXWayland(func(k string) string { return c.env[k] }, func() bool { return c.layers }); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
