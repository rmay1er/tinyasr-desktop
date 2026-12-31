package cli

import (
	"errors"
	"io"
)

const (
	computer    = "computer"
	audioInputs = "any format ffmpeg can read (ffmpeg must be installed)."
)

// platformCommands — команды, которые есть только в этой системе.
var platformCommands = map[string]func(args []string, stdout io.Writer) error{"gnome-extension": extensionCommand}

const platformHelp = "  gnome-extension   Add a button to the GNOME top bar\n"

// convert превращает path в WAV.
func convert(path, out string) error {
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		return errors.New("ffmpeg is needed to read audio files, install the ffmpeg package")
	}
	return ffmpegConvert(ffmpeg, path, out)
}
