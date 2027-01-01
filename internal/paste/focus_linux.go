package paste

import (
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// Terminals paste with Ctrl+Shift+V: Ctrl+V is a control character there.
var terminals = []string{
	"alacritty", "blackbox", "console", "cosmic-term", "foot", "ghostty", "gnome-terminal", "gnome-terminal-server",
	"guake", "kgx", "kitty", "konsole", "lxterminal", "mate-terminal", "ptyxis", "qterminal", "rio", "terminator",
	"tilix", "terminology", "warp", "wezterm", "wezterm-gui", "xfce4-terminal", "yakuake",
}

// Those built on VTE also paste with Ctrl+Shift+Insert, which every layout has. With an
// Arabic one the place of V gives "{" when Shift is held, and they would get Esc.
var vte = []string{
	"blackbox", "console", "gnome-terminal", "gnome-terminal-server", "guake", "kgx", "lxterminal", "mate-terminal",
	"ptyxis", "terminator", "tilix", "xfce4-terminal",
}

func isTerminal(app string) bool { return isOneOf(terminals, app) }

func isVTE(app string) bool { return isOneOf(vte, app) }

func isOneOf(names []string, app string) bool {
	// The name can also be an identifier: org.gnome.Ptyxis.
	app = strings.ToLower(path.Base(app))
	short := app[strings.LastIndexByte(app, '.')+1:]
	return slices.Contains(names, app) || slices.Contains(names, short)
}

const (
	a11yRoot    = dbus.ObjectPath("/org/a11y/atspi/accessible/root")
	accessible  = "org.a11y.atspi.Accessible"
	stateActive = 1 // ATSPI_STATE_ACTIVE
)

type ref struct {
	Bus  string
	Path dbus.ObjectPath
}

// activeApp returns the name of the app with the active window if AT-SPI reports it.
func activeApp() string {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	session, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return ""
	}
	defer session.Close()
	var addr string
	if session.Object("org.a11y.Bus", "/org/a11y/bus").CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&addr) != nil {
		return ""
	}
	bus, err := dbus.Connect(addr, dbus.WithContext(ctx))
	if err != nil {
		return ""
	}
	defer bus.Close()

	children := func(r ref) (list []ref) {
		_ = bus.Object(r.Bus, r.Path).CallWithContext(ctx, accessible+".GetChildren", 0).Store(&list)
		return list
	}
	apps := children(ref{"org.a11y.atspi.Registry", a11yRoot})
	found := make(chan string, len(apps))
	// In parallel: an app that hangs must not delay the others.
	for _, app := range apps {
		go func() {
			for _, win := range children(app) {
				var state []uint32
				_ = bus.Object(win.Bus, win.Path).CallWithContext(ctx, accessible+".GetState", 0).Store(&state)
				if len(state) == 0 || state[0]&(1<<stateActive) == 0 {
					continue
				}
				if v, err := bus.Object(app.Bus, app.Path).GetProperty(accessible + ".Name"); err == nil {
					// GNOME Shell itself always considers itself active.
					if name, _ := v.Value().(string); name != "" && name != "gnome-shell" {
						found <- name
						return
					}
				}
			}
			found <- ""
		}()
	}
	for range apps {
		select {
		case name := <-found:
			if name != "" {
				return name
			}
		case <-ctx.Done():
			return ""
		}
	}
	return ""
}
