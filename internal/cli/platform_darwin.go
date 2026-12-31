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

// platformCommands are the commands that only this system has.
var platformCommands map[string]func(args []string, stdout io.Writer) error

const platformHelp = ""

// convert turns path into WAV: with the system converter first, then with ffmpeg.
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
