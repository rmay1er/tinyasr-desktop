package cli

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const (
	// Command is the name of the command.
	Command = "tinyasr"
	// The path of the binary inside the app ends like this wherever the app is.
	bundleBinary = ".app/Contents/MacOS/TinyASR Desktop"
)

// Link creates or updates the tinyasr command, a link to the binary of the app.
func Link() {
	exe, err := os.Executable()
	if err != nil || !strings.HasSuffix(exe, bundleBinary) {
		return // not started from a .app: go run and tests leave the command alone
	}
	dirs := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home, err := os.UserHomeDir(); err == nil {
		local := filepath.Join(home, ".local", "bin")
		if err := os.MkdirAll(local, 0o755); err == nil {
			dirs = append(dirs, local)
		}
	}
	if err := installLink(exe, dirs); err != nil {
		log.Print("the tinyasr command was not created: ", err)
	}
}

// installLink puts the link into the first writable folder. It leaves a foreign tinyasr alone.
func installLink(exe string, dirs []string) error {
	var last error
	for _, dir := range dirs {
		path := filepath.Join(dir, Command)
		target, err := os.Readlink(path)
		switch {
		case err == nil && target == exe:
			return nil
		case err == nil && strings.HasSuffix(target, bundleBinary):
			// Our link, but the app has moved.
			if err := os.Remove(path); err != nil {
				return err
			}
		case !errors.Is(err, fs.ErrNotExist):
			return errors.New(path + " is already taken by another program")
		}
		if last = os.Symlink(exe, path); last == nil {
			return nil
		}
	}
	return last
}
