// tinyasr-desktop: держишь клавишу — идёт запись, отпустил — текст вставлен.
package main

import (
	"os"
	"path/filepath"
	"strings"

	"tinyasr-desktop/internal/cli"
	"tinyasr-desktop/internal/desktop"
)

func main() {
	// С аргументами это CLI, без них — приложение в трее. -psn_… добавляет сам macOS.
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-psn") {
		os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	// «tinyasr» без аргументов — это справка, а не запуск трея: иначе агент зависнет.
	if filepath.Base(os.Args[0]) == cli.Command {
		os.Exit(cli.Run([]string{"help"}, os.Stdin, os.Stdout, os.Stderr))
	}
	desktop.Run()
}
