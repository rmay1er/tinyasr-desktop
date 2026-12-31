package cli

import (
	"errors"
	"io"
)

const (
	computer    = "computer"
	audioInputs = "any format ffmpeg can read (ffmpeg must be installed)."
)

// platformCommands are the commands that only this system has.
var platformCommands = map[string]func(args []string, stdout io.Writer) error{"gnome-extension": extensionCommand}

const platformHelp = "  gnome-extension   Add a button to the GNOME top bar\n"

// convert turns path into WAV.
func convert(path, out string) error {
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		return errors.New("ffmpeg is needed to read audio files, install the ffmpeg package")
	}
	return ffmpegConvert(ffmpeg, path, out)
}
