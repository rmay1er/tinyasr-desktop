// Package asr recognizes speech with the child process tasr-bin.
package asr

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"strings"

	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/models"
)

// Session is one recognition: Push while recording, then Finish or Abort.
type Session struct {
	cmd    *exec.Cmd
	chunks chan []byte
	errOut bytes.Buffer
	fed    chan struct{}
	read   chan struct{}

	// Filled by the reading goroutine, available once read is closed.
	words   []Word
	readErr error
}

// Start runs the engine from dir. The model loads while the recording goes on.
// A non-nil live turns on the streaming mode: live is called from another goroutine
// with the whole draft, the end of which may still change.
func Start(dir, lang string, live func(draft string)) (*Session, error) {
	userDir, err := config.Dir()
	if err != nil && !models.Bundled(lang) {
		return nil, err
	}
	if !models.Installed(userDir, lang) {
		return nil, fmt.Errorf("language %q is not installed. Open Language in TinyASR Desktop", lang)
	}
	s := &Session{
		chunks: make(chan []byte, 8192),
		fed:    make(chan struct{}),
		read:   make(chan struct{}),
	}
	args := []string{
		models.Path(dir, userDir, lang),
		filepath.Join(dir, "models", "silero_vad.onnx"),
		lang,
	}
	if live != nil {
		args = append(args, "live")
	}
	s.cmd = exec.Command(filepath.Join(dir, "tasr-bin"), args...)
	s.cmd.Stderr = &s.errOut
	stdin, err := s.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := s.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := s.cmd.Start(); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("движок не запустился, выполни engine/build.sh", "the engine did not start, run engine/build.sh"), err)
	}
	go s.feed(stdin)
	go s.collect(stdout, live)
	return s, nil
}

func (s *Session) feed(w io.WriteCloser) {
	defer close(s.fed)
	defer w.Close()
	for chunk := range s.chunks {
		if _, err := w.Write(chunk); err != nil {
			// The process died: drain the channel, Finish will return the error.
			for range s.chunks {
			}
			return
		}
	}
}

// Word is a word with its start and end in seconds from the start of the recording.
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Join  bool    `json:"join,omitempty"`
}

// event is an event of the streaming mode.
type event struct {
	Type  string `json:"type"`
	Words []Word `json:"words"` // commit, replace
	Open  []Word `json:"open"`  // partial
	Tail  []Word `json:"tail"`  // partial
}

func transcript(words []Word) string {
	var b strings.Builder
	for i, w := range words {
		if i > 0 && !w.Join {
			b.WriteByte(' ')
		}
		b.WriteString(w.Text)
	}
	return b.String()
}

func (s *Session) collect(r io.Reader, live func(string)) {
	defer close(s.read)
	var committed, pending []Word
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if events, ok := bytes.CutPrefix(sc.Bytes(), []byte("L ")); ok {
			var batch []event
			if err := json.Unmarshal(events, &batch); err != nil || live == nil {
				continue // a draft is not worth failing the recognition
			}
			for _, e := range batch {
				switch e.Type {
				case "commit":
					committed, pending = append(committed, e.Words...), nil
				case "replace":
					committed, pending = e.Words, nil
				case "partial":
					pending = append(e.Open, e.Tail...)
				}
			}
			live(transcript(append(committed, pending...)))
			continue
		}
		var line []Word
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			s.readErr = err
			continue // read on, so that the process does not block on writing
		}
		s.words = append(s.words, line...)
	}
	if err := sc.Err(); err != nil {
		s.readErr = err
		_, _ = io.Copy(io.Discard, r)
	}
}

// Push adds a chunk of 16 kHz mono. The slice is copied.
func (s *Session) Push(samples []float32) {
	b := make([]byte, 4*len(samples))
	for i, v := range samples {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	s.chunks <- b
}

// Finish waits for the recognition and returns the final text.
// All calls of live are over by then.
func (s *Session) Finish() (string, error) {
	close(s.chunks)
	<-s.fed
	<-s.read // all of stdout must be read before Wait
	if err := s.cmd.Wait(); err != nil {
		return "", fmt.Errorf("tasr-bin: %w: %s", err, strings.TrimSpace(s.errOut.String()))
	}
	return transcript(s.words), s.readErr
}

// Words returns the words of the final pass; call it after Finish.
func (s *Session) Words() []Word { return s.words }

// Kill ends a stuck engine: Push and Finish stop waiting for it, Finish returns an error.
func (s *Session) Kill() { _ = s.cmd.Process.Kill() }

// Abort drops the recording without a result.
func (s *Session) Abort() {
	s.Kill()
	close(s.chunks)
	<-s.fed
	<-s.read
	_ = s.cmd.Wait()
}
