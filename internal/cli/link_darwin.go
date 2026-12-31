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
	// Command — имя команды.
	Command = "tinyasr"
	// Так кончается путь бинарника внутри приложения, где бы оно ни лежало.
	bundleBinary = ".app/Contents/MacOS/TinyASR Desktop"
)

// Link создаёт или обновляет команду tinyasr — ссылку на бинарник приложения.
func Link() {
	exe, err := os.Executable()
	if err != nil || !strings.HasSuffix(exe, bundleBinary) {
		return // запуск не из .app: go run и тесты команду не трогают
	}
	dirs := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home, err := os.UserHomeDir(); err == nil {
		local := filepath.Join(home, ".local", "bin")
		if err := os.MkdirAll(local, 0o755); err == nil {
			dirs = append(dirs, local)
		}
	}
	if err := installLink(exe, dirs); err != nil {
		log.Print("команда tinyasr не создана: ", err)
	}
}

// installLink ставит ссылку в первую папку, куда можно писать. Чужой tinyasr не трогает.
func installLink(exe string, dirs []string) error {
	var last error
	for _, dir := range dirs {
		path := filepath.Join(dir, Command)
		target, err := os.Readlink(path)
		switch {
		case err == nil && target == exe:
			return nil
		case err == nil && strings.HasSuffix(target, bundleBinary):
			// Наша ссылка, но приложение переехало.
			if err := os.Remove(path); err != nil {
				return err
			}
		case !errors.Is(err, fs.ErrNotExist):
			return errors.New(path + " уже занят другой программой")
		}
		if last = os.Symlink(exe, path); last == nil {
			return nil
		}
	}
	return last
}
