package main

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/godbus/dbus/v5"
)

// Дополнение для GNOME Shell: щелчок по верхней строке открывает панель, а под
// ней размывается фон. Без него всё работает, но через меню значка и без размытия.

//go:embed linux/gnome-extension
var extensionFiles embed.FS

const (
	extensionID = "tinyasr-desktop@rmay1er.github.io"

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

const extensionHelp = `Add the TinyASR Desktop button to the GNOME top bar: one click opens the panel,
on blurred glass.

Usage:
  %[1]s gnome-extension install | remove

Log out and back in after installing: GNOME loads new extensions at login.
`

// extensionCommand ставит дополнение в папку пользователя или выключает его.
func extensionCommand(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return usageError{fmt.Sprintf("expected install or remove.\n  %s gnome-extension --help", cliName())}
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprintf(stdout, extensionHelp, cliName())
		return nil
	case "install":
		dir, err := extensionDir()
		if err != nil {
			return err
		}
		if err := writeExtension(dir); err != nil {
			return err
		}
		if err := enableExtension(true); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Installed. Log out and back in to see the button in the top bar.")
		return nil
	case "remove":
		if err := enableExtension(false); err != nil {
			return err
		}
		dir, err := extensionDir()
		if err != nil {
			return err
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Removed.")
		return nil
	}
	return usageError{fmt.Sprintf("unknown action %q.\n  %s gnome-extension install", args[0], cliName())}
}

func extensionDir() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "gnome-shell", "extensions", extensionID), nil
}

func writeExtension(dir string) error {
	files, err := fs.Sub(extensionFiles, "linux/gnome-extension")
	if err != nil {
		return err
	}
	return fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, path), b, 0o644)
	})
}

// enableExtension меняет список включённых дополнений. gnome-extensions не
// подходит: о новом дополнении оболочка узнаёт только при следующем входе.
func enableExtension(on bool) error {
	const schema, key = "org.gnome.shell", "enabled-extensions"
	out, err := exec.Command("gsettings", "get", schema, key).Output()
	if err != nil {
		return fmt.Errorf("GNOME settings are not available: %w", err)
	}
	list, err := dbus.ParseVariant(string(out), dbus.SignatureOf([]string{}))
	if err != nil {
		return err
	}
	var ids []string
	for _, id := range list.Value().([]string) {
		if id != extensionID {
			ids = append(ids, id)
		}
	}
	if on {
		ids = append(ids, extensionID)
	}
	return exec.Command("gsettings", "set", schema, key, dbus.MakeVariant(ids).String()).Run()
}
