// tinyasr-desktop: hold a key to record, release it to insert the text.
package main

import (
	"os"
	"path/filepath"
	"strings"

	"tinyasr-desktop/internal/cli"
	"tinyasr-desktop/internal/desktop"
)

func main() {
	// With arguments this is the CLI, without them the tray app. macOS adds -psn_… itself.
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-psn") {
		os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	// "tinyasr" without arguments shows the help and does not start the tray, or an agent would hang.
	if filepath.Base(os.Args[0]) == cli.Command {
		os.Exit(cli.Run([]string{"help"}, os.Stdin, os.Stdout, os.Stderr))
	}
	desktop.Run()
}
