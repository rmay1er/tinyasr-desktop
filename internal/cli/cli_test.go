package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tinyasr-desktop/internal/asr"
)

// engineForTest returns the engine built by ./engine/build.sh.
func engineForTest(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "resources", runtime.GOOS+"-"+runtime.GOARCH)
	if _, err := os.Stat(filepath.Join(dir, "tasr-bin")); err != nil {
		t.Skip("the engine is not built: ./engine/build.sh")
	}
	return dir
}

func sample(t *testing.T) []float32 {
	t.Helper()
	if runtime.GOOS == "linux" && findFFmpeg() == "" {
		t.Skip("ffmpeg is required")
	}
	f, err := os.Open("../../testdata/jfk.wav")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	samples, err := decode("-", f)
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

func TestDecode(t *testing.T) {
	if n := len(sample(t)); n != 11*sampleRate {
		t.Fatalf("got %d samples", n)
	}
	if _, err := decode("no-such-file.wav", nil); err == nil {
		t.Fatal("want an error")
	}
}

func TestTranscribe(t *testing.T) {
	engine, samples := engineForTest(t), sample(t)
	for _, live := range []bool{false, true} {
		var draft string
		var onDraft func(string)
		if live {
			onDraft = func(s string) { draft = s }
		}
		s, err := asr.Start(engine, "en", onDraft)
		if err != nil {
			t.Fatal(err)
		}
		for chunk := range slices.Chunk(samples, sampleRate/10) {
			s.Push(chunk)
		}
		text, err := s.Finish()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.ToLower(text), "ask not what your country can do for you") {
			t.Errorf("live=%v: %q", live, text)
		}
		if live && draft == "" {
			t.Error("there was no draft")
		}
	}
}

func TestCLIUsage(t *testing.T) {
	for _, args := range [][]string{{"nope"}, {"transcribe"}, {"transcribe", "a", "b"}, {"transcribe", "a", "--lang", "xx"}} {
		var out, errOut strings.Builder
		if code := Run(args, strings.NewReader(""), &out, &errOut); code != exitUsage || errOut.Len() == 0 {
			t.Errorf("%q: code %d, %q", args, code, errOut.String())
		}
	}
	var out strings.Builder
	if code := Run([]string{"transcribe", "--help"}, nil, &out, &out); code != exitOK || strings.Contains(out.String(), "%!") {
		t.Errorf("help: code %d\n%s", code, out.String())
	}
}
