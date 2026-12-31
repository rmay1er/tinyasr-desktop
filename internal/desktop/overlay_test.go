package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// При первом запуске папки данных ещё нет.
func TestWriteSoundCreatesDir(t *testing.T) {
	path, err := writeSound(filepath.Join(t.TempDir(), "tinyasr-desktop"), "start.wav", startWAV)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, startWAV) {
		t.Fatalf("записано %d байт, ошибка %v", len(got), err)
	}
}
