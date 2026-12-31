package cli

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/godbus/dbus/v5"

	gnomeextension "tinyasr-desktop/linux/gnome-extension"
)

const extensionID = "tinyasr-desktop@rmay1er.github.io"

const extensionHelp = `Add the TinyASR Desktop button to the GNOME top bar: one click opens the panel,
on blurred glass.

Usage:
  %[1]s gnome-extension install | remove

Log out and back in after installing: GNOME loads new extensions at login.
`

// extensionCommand installs the extension into the user's folder or turns it off.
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
	files := gnomeextension.Files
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

// enableExtension changes the list of enabled extensions. gnome-extensions does not
// fit: the shell learns about a new extension only at the next login.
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
