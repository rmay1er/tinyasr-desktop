// Package asr распознаёт речь дочерним процессом tasr-bin.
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

// Session — одно распознавание: Push во время записи, затем Finish или Abort.
type Session struct {
	cmd    *exec.Cmd
	chunks chan []byte
	errOut bytes.Buffer
	fed    chan struct{}
	read   chan struct{}

	// Заполняются читающей горутиной, доступны после закрытия read.
	words   []Word
	readErr error
}

// Start запускает движок из папки dir. Модель грузится, пока идёт запись.
// Если live не nil, включается потоковый режим: live получает из другой горутины
// весь черновой текст, конец которого ещё может меняться.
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
			// Процесс умер: дочитываем канал, ошибку вернёт Finish.
			for range s.chunks {
			}
			return
		}
	}
}

// Word — слово с временем начала и конца в секундах от начала записи.
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Join  bool    `json:"join,omitempty"`
}

// event — событие потокового режима.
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
				continue // черновик не стоит того, чтобы ронять распознавание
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
			continue // дочитываем, чтобы процесс не повис на записи
		}
		s.words = append(s.words, line...)
	}
	if err := sc.Err(); err != nil {
		s.readErr = err
		_, _ = io.Copy(io.Discard, r)
	}
}

// Push добавляет кусок 16 кГц моно. Срез копируется.
func (s *Session) Push(samples []float32) {
	b := make([]byte, 4*len(samples))
	for i, v := range samples {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	s.chunks <- b
}

// Finish дожидается распознавания и возвращает чистовой текст.
// Все вызовы live к этому моменту уже сделаны.
func (s *Session) Finish() (string, error) {
	close(s.chunks)
	<-s.fed
	<-s.read // весь stdout читается до Wait
	if err := s.cmd.Wait(); err != nil {
		return "", fmt.Errorf("tasr-bin: %w: %s", err, strings.TrimSpace(s.errOut.String()))
	}
	return transcript(s.words), s.readErr
}

// Words — слова чистового прохода; вызывать после Finish.
func (s *Session) Words() []Word { return s.words }

// Kill ends a stuck engine: Push and Finish stop waiting for it, Finish returns an error.
func (s *Session) Kill() { _ = s.cmd.Process.Kill() }

// Abort бросает запись без результата.
func (s *Session) Abort() {
	s.Kill()
	close(s.chunks)
	<-s.fed
	<-s.read
	_ = s.cmd.Wait()
}
