package cli

import (
	"errors"
	"io"
	"os/exec"
	"strings"
)

const (
	computer    = "Mac"
	audioInputs = `wav, m4a, mp3, aiff, caf, flac, mp4.
            Other formats (for example ogg) need ffmpeg installed.`
)

// platformCommands — команды, которые есть только в этой системе.
var platformCommands map[string]func(args []string, stdout io.Writer) error

const platformHelp = ""

// convert превращает path в WAV: сначала системным конвертером, потом ffmpeg.
func convert(path, out string) error {
	msg, err := exec.Command("/usr/bin/afconvert", "-f", "WAVE", "-d", "LEF32@16000", "-c", "1", "--mix", path, out).CombinedOutput()
	if err == nil {
		return nil
	}
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		return errors.New("cannot decode the audio: " + strings.TrimSpace(string(msg)) + "\n  For ogg and other formats install ffmpeg: brew install ffmpeg")
	}
	return ffmpegConvert(ffmpeg, path, out)
}
