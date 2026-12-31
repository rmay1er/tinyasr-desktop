package desktop

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/godbus/dbus/v5"

	"tinyasr-desktop/internal/dictation"
)

// The GNOME Shell extension: a click on the top bar opens the panel, and the background
// behind it is blurred. Without it everything works, but through the icon menu and without blur.

const (
	shellName = "io.github.rmay1er.TinyASRDesktop"
	shellPath = dbus.ObjectPath("/io/github/rmay1er/TinyASRDesktop")
)

// shellLink is the object on the bus that the extension connects to.
type shellLink struct {
	bus *dbus.Conn
	// The fields below are only for the main thread.
	state dictation.State
	owner string // the connected shell
}

func (a *app) serveShell() error {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	a.shell.bus = bus
	err = bus.ExportMethodTable(map[string]any{
		"Attach": func(sender dbus.Sender) (string, *dbus.Error) {
			state := make(chan string, 1)
			mygo.RunOnMain(func() {
				a.attachShell(string(sender))
				state <- a.shell.state.String()
			})
			return <-state, nil
		},
		"Detach": func() *dbus.Error {
			mygo.RunOnMain(func() { a.attachShell("") })
			return nil
		},
		"Toggle": func() *dbus.Error {
			mygo.RunOnMain(a.togglePanel)
			return nil
		},
	}, shellPath, shellName)
	if err != nil {
		return err
	}
	// The shell restarted: without the extension the normal icon is needed.
	if err := bus.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged")); err != nil {
		return err
	}
	signals := make(chan *dbus.Signal, 64)
	bus.Signal(signals)
	go func() {
		for s := range signals {
			if s.Name != "org.freedesktop.DBus.NameOwnerChanged" || len(s.Body) != 3 || s.Body[2] != "" {
				continue
			}
			gone, _ := s.Body[0].(string)
			mygo.RunOnMain(func() {
				if gone == a.shell.owner {
					a.attachShell("")
				}
			})
		}
	}()
	_, err = bus.RequestName(shellName, dbus.NameFlagDoNotQueue)
	return err
}

// attachShell hides our icon while the extension replaces it.
func (a *app) attachShell(owner string) {
	a.shell.owner = owner
	a.tray.SetVisible(owner == "")
	a.panel.glass.Set(owner != "")
}

// shellState passes the state of the icon to the extension. On the main thread.
func (a *app) shellState(state dictation.State) {
	a.shell.state = state
	if a.shell.bus != nil {
		if err := a.shell.bus.Emit(shellPath, shellName+".StateChanged", state.String()); err != nil {
			log.Print(err)
		}
	}
}
