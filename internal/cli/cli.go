// Package cli is the tinyasr command: transcribes files without starting the app.
package cli

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"tinyasr-desktop/internal/asr"
	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/models"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2

	sampleRate = 16000
)

// usageError is an error in the arguments: exit code 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// cliName returns how to call this program from a terminal.
func cliName() string {
	if filepath.Base(os.Args[0]) == Command {
		return Command
	}
	exe, err := os.Executable()
	if err != nil {
		return "tinyasr-desktop"
	}
	return `"` + exe + `"`
}

func rootHelp() string {
	return fmt.Sprintf(`TinyASR Desktop: offline speech-to-text on this %[2]s.

Usage:
  %[1]s <command>

Commands:
  transcribe   Turn an audio file into text
%[3]s
Examples:
  %[1]s transcribe --help
  %[1]s transcribe meeting.m4a --lang en
`, cliName(), computer, platformHelp)
}

func transcribeHelp() string {
	return fmt.Sprintf(`Turn an audio file into text. Runs locally, needs no network and no running app.

Usage:
  %[1]s transcribe <file | -> [--lang code] [--json]

Arguments:
  <file>    Audio or video: %[2]s
  -         Read the audio file from stdin.

Options:
  --lang    Installed speech language code (default: the app setting)
  --json    Print JSON with the text, words with timestamps and duration

Output:
  stdout    The text, or one JSON object with --json
  stderr    Errors
  exit      0 success (the text is empty if there is no speech), 1 failure, 2 wrong usage

Examples:
  %[1]s transcribe voice.m4a
  %[1]s transcribe interview.mp3 --lang en --json
  cat note.wav | %[1]s transcribe - --lang uk
`, cliName(), audioInputs)
}

// Run executes the command and returns the exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var err error
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, rootHelp())
	case "transcribe":
		err = transcribeCommand(args[1:], stdin, stdout)
	default:
		if run, ok := platformCommands[args[0]]; ok {
			err = run(args[1:], stdout)
			break
		}
		err = usageError{fmt.Sprintf("unknown command %q.\n  %s transcribe <file> --lang ru", args[0], cliName())}
	}
	if err == nil {
		return exitOK
	}
	fmt.Fprintln(stderr, "Error:", err)
	if errors.As(err, new(usageError)) {
		return exitUsage
	}
	return exitFail
}

func transcribeCommand(args []string, stdin io.Reader, stdout io.Writer) error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	cfg, err := config.Load(dir)
	if err != nil {
		cfg.Lang = config.DefaultLang()
	}

	cfg.Lang = models.AvailableOrEnglish(dir, cfg.Lang)
	fs := flag.NewFlagSet("transcribe", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	lang := fs.String("lang", cfg.Lang, "")
	asJSON := fs.Bool("json", false, "")
	// flag stops at the first non-flag, but flags are often written after the file.
	var files []string
	for {
		if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, transcribeHelp())
			return nil
		} else if err != nil {
			return usageError{fmt.Sprintf("%v.\n  %s transcribe --help", err, cliName())}
		}
		if fs.NArg() == 0 {
			break
		}
		files, args = append(files, fs.Arg(0)), fs.Args()[1:]
	}
	if len(files) != 1 {
		return usageError{fmt.Sprintf("expected one audio file, got %d.\n  %s transcribe recording.m4a --lang ru", len(files), cliName())}
	}
	if !slices.Contains(models.Codes(), *lang) {
		return usageError{fmt.Sprintf("unknown language %q, use one of: %s.\n  %s transcribe recording.m4a --lang en", *lang, strings.Join(models.Codes(), ", "), cliName())}
	}
	if !models.Installed(dir, *lang) {
		return usageError{fmt.Sprintf("language %q is not installed. Open Language in TinyASR Desktop", *lang)}
	}
	engine, err := asr.EngineDir()
	if err != nil {
		return err
	}

	samples, err := decode(files[0], stdin)
	if err != nil {
		return err
	}
	session, err := asr.Start(engine, *lang, nil)
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(samples, sampleRate) {
		session.Push(chunk)
	}
	text, err := session.Finish()
	if err != nil {
		return err
	}
	if !*asJSON {
		fmt.Fprintln(stdout, text)
		return nil
	}
	words := session.Words()
	if words == nil {
		words = []asr.Word{}
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(struct {
		Text     string     `json:"text"`
		Lang     string     `json:"lang"`
		Duration float64    `json:"duration"`
		Words    []asr.Word `json:"words"`
	}{text, *lang, math.Round(float64(len(samples))/sampleRate*100) / 100, words})
}

// decode reads a file (or stdin for "-") as 16 kHz mono.
func decode(path string, stdin io.Reader) ([]float32, error) {
	tmp, err := os.MkdirTemp("", "tinyasr-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	if path == "-" {
		path = filepath.Join(tmp, "stdin")
		f, err := os.Create(path)
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(f, stdin)
		if err := errors.Join(err, f.Close()); err != nil {
			return nil, fmt.Errorf("reading stdin: %w", err)
		}
	} else if info, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("cannot read the file: %w", err)
	} else if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory, pass an audio file", path)
	} else if path, err = filepath.Abs(path); err != nil {
		// The converter would take a name starting with "-" for a flag.
		return nil, err
	}

	out := filepath.Join(tmp, "out.wav")
	if err := convert(path, out); err != nil {
		return nil, err
	}
	wav, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	return wavSamples(wav)
}

func ffmpegConvert(ffmpeg, path, out string) error {
	msg, err := exec.Command(ffmpeg, "-v", "error", "-nostdin", "-i", path, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_f32le", "-y", out).CombinedOutput()
	if err != nil {
		return fmt.Errorf("cannot decode the audio: %s", strings.TrimSpace(string(msg)))
	}
	return nil
}

// findFFmpeg also looks in the Homebrew folders: GUI apps have a short PATH.
func findFFmpeg() string {
	for _, name := range []string{"ffmpeg", "/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// wavSamples takes float32 samples from the data chunk.
func wavSamples(wav []byte) ([]float32, error) {
	for off := 12; off+8 <= len(wav); {
		size := int(binary.LittleEndian.Uint32(wav[off+4:]))
		body := wav[off+8:]
		if string(wav[off:off+4]) == "data" {
			body = body[:min(size, len(body))]
			samples := make([]float32, len(body)/4)
			for i := range samples {
				samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(body[4*i:]))
			}
			return samples, nil
		}
		off += 8 + size + size%2
	}
	return nil, errors.New("converter produced no audio")
}
