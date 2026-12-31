package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/godbus/dbus/v5"
)

// Дополнение для GNOME Shell: щелчок по верхней строке открывает панель, а под
// ней размывается фон. Без него всё работает, но через меню значка и без размытия.

const (
	shellName = "io.github.rmay1er.TinyASRDesktop"
	shellPath = dbus.ObjectPath("/io/github/rmay1er/TinyASRDesktop")
)

// shellLink — объект на шине, к которому подключается дополнение.
type shellLink struct {
	bus *dbus.Conn
	// Ниже — только на главном потоке.
	state trayState
	owner string // подключённая оболочка
}

func (s trayState) String() string {
	return [...]string{stateIdle: "idle", stateRecording: "recording", stateWarning: "warning"}[s]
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
	// Оболочка перезапустилась: без дополнения нужен обычный значок.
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

// attachShell прячет свой значок, пока его заменяет дополнение.
func (a *app) attachShell(owner string) {
	a.shell.owner = owner
	a.tray.SetVisible(owner == "")
	a.panel.glass.Set(owner != "")
}

// shellState передаёт дополнению состояние значка. На главном потоке.
func (a *app) shellState(state trayState) {
	a.shell.state = state
	if a.shell.bus != nil {
		if err := a.shell.bus.Emit(shellPath, shellName+".StateChanged", state.String()); err != nil {
			log.Print(err)
		}
	}
}
