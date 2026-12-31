package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// At the first start the data folder does not exist yet.
func TestWriteSoundCreatesDir(t *testing.T) {
	path, err := writeSound(filepath.Join(t.TempDir(), "tinyasr-desktop"), "start.wav", startWAV)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, startWAV) {
		t.Fatalf("wrote %d bytes, error %v", len(got), err)
	}
}
